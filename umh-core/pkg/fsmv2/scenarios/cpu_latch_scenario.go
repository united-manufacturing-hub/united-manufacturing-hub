// Copyright 2025 UMH Systems GmbH
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package scenarios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/scenariorunner"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	fsmv2cpu "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/cpu"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

const (
	// The pressure levels this scenario stages, against the pressure signal's
	// 0.20 fire mark and 0.12 clear mark (pressureMarks in pkg/cpuhealth).
	// cpuLatchNoise is under the fire mark and over the clear mark, so a fired
	// signal holds on it and an unfired one would not fire.
	cpuLatchFiring = 0.25
	cpuLatchNoise  = 0.15
	cpuLatchCalm   = 0.05

	// cpuLatchWindow is the pressure window's span. The latch releases only
	// once the window has collected this long (Latch.Update in fsmv2/diagnosis).
	cpuLatchWindow = 60 * time.Second
)

// CPULatchScenario drives the real CPU monitor over a fake machine whose PSI
// pressure crosses its fire mark, falls into the band between the two marks,
// drops under the clear mark, and rises again.
//
// The story is what the two marks buy and what they cost. A degraded machine
// stays degraded while its pressure wanders below the mark that fired it. It
// is released when the pressure drops under the clear mark. When the pressure
// comes back, it is reported again on the next reading, with no wait after the
// release.
var CPULatchScenario = scenariorunner.Scenario{
	Name:        "cpu-latch",
	Description: "Holds a fake machine's CPU verdict through noise, releases it on recovery, and fires it again at once when pressure returns",

	Dependencies: func() (map[string]any, func(), error) {
		box := newTickingBox(constants.CgroupMountPath, cpuPressureMachine(cpuLatchFiring))
		m := cpuMachineDeps(box)

		box.StartPerRead(cpuMachineReadAdvance)

		return m, box.Stop, nil
	},

	Run: func(ctx context.Context, env scenariorunner.Env) error {
		machine, err := cpuMachineFromDeps(env)
		if err != nil {
			return err
		}

		env.Step("create the cpu monitor on a machine with CPU pressure at 25%, over the 20% at which the monitor degrades")

		if err := env.Client.Upsert(fsmv2cpu.Ref, nil); err != nil {
			return fmt.Errorf("upsert cpu monitor: %w", err)
		}

		// PSI is a level, so the first reading already fires.
		if err := waitCPUFirstReading(ctx, env, "first reading degraded by pressure at 25%", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			return cpuLatchDegradedAt(st, 25)
		}); err != nil {
			return err
		}

		// Before the window covers 60 machine seconds the noise below would hold the
		// verdict whatever the clear mark. Machine time only rises, so this lasts.
		firstAt := machine.box.MachineNow()
		coveredAt := firstAt.Add(cpuLatchWindow)

		if err := env.WaitFor(ctx, "the pressure window covers 60 machine seconds", func(context.Context) (bool, string, error) {
			now := machine.box.MachineNow()

			return !now.Before(coveredAt), fmt.Sprintf("machine time %s of %s", now.Sub(firstAt), cpuLatchWindow), nil
		}); err != nil {
			return err
		}

		env.Step("drop CPU pressure to 15%, under the fire mark but over the 12% clear mark; the verdict must hold")
		machine.box.Set(cpuPressureMachine(cpuLatchNoise))

		if err := waitCPUFresh(ctx, env, "still degraded with pressure at 15%", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			return cpuLatchDegradedAt(st, 15)
		}); err != nil {
			return err
		}

		env.Step("drop CPU pressure to 5%, under the clear mark; the verdict must release")

		calmAt := machine.box.MachineNow()
		machine.box.Set(cpuPressureMachine(cpuLatchCalm))

		// The window is covered, so the first reading at 5% releases.
		if err := waitCPUFresh(ctx, env, "healthy with pressure at 5%", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			healthy := !st.Degraded && st.Result.Verdict.State == resourcehealth.StateHealthy
			done := healthy && strings.Contains(st.Result.Message, "Pressure 5% (degrades above 20%)")

			return done, cpuStatusSeen(st)
		}); err != nil {
			return err
		}

		env.Step("raise CPU pressure back to 25%; the verdict must fire again well before 60 machine seconds after the release")

		fireAt := machine.box.MachineNow()
		machine.box.Set(cpuPressureMachine(cpuLatchFiring))

		// The healthy stretch between this Set and the re-fire is short, so a wait
		// on it could miss it. The check below waits instead for the degraded
		// reading that follows, which lasts.
		//
		// The signal fires on the first reading after fireAt, at most one advance
		// later. A wait of one window span after the release would delay it to
		// 60 machine seconds after calmAt, and the check tells the two apart only
		// if that first reading comes earlier. A slower machine makes this guard
		// trip, never pass wrongly.
		if gap := fireAt.Sub(calmAt); gap+cpuMachineReadAdvance >= cpuLatchWindow {
			return fmt.Errorf("pressure went back to 25%% %s after the 5%% step; one %s reading later is %s or more after it, so the check could not tell an immediate re-fire from one that waited a window span",
				gap, cpuMachineReadAdvance, cpuLatchWindow)
		}

		windowAfterRelease := calmAt.Add(cpuLatchWindow)

		// One observation carries both the verdict and its sample's machine
		// time, so a later observation cannot lend this one a later time.
		return env.WaitFor(ctx, "degraded again at 25%, sooner than 60 machine seconds after the release", func(ctx context.Context) (bool, string, error) {
			obs, err := fsmv2client.Get[simple.Status[fsmv2cpu.CPUStatus]](ctx, env.Client, fsmv2cpu.Ref)
			if err != nil {
				if errors.Is(err, fsmv2client.ErrNotFound) {
					return false, "", fmt.Errorf("the cpu worker has no observation after it was observed: %w", err)
				}

				return false, "", err
			}

			if age := time.Since(obs.CollectedAt); age > fsmv2.MaxObservationAge(fsmv2cpu.PollInterval) {
				return false, "", fmt.Errorf("the CPU reading is %s old, not Fresh, while waiting for the re-fire", age)
			}

			done, seen := cpuLatchDegradedAt(obs.Status, 25)
			if !done {
				return false, seen, nil
			}

			sampledAt := obs.Metrics.Worker.Gauges[string(deps.GaugeCPULastSampleUnix)]
			if sampledAt >= float64(windowAfterRelease.Unix()) {
				return false, "", fmt.Errorf("the verdict fired again only on the reading sampled at machine second %.0f, not before %d, one window span after the release",
					sampledAt, windowAfterRelease.Unix())
			}

			return true, seen, nil
		})
	},
}

// cpuLatchDegradedAt reports whether a reading is degraded by pressure at the
// given percentage.
func cpuLatchDegradedAt(st simple.Status[fsmv2cpu.CPUStatus], percent int) (bool, string) {
	degraded := st.Degraded && st.Result.Verdict.State == resourcehealth.StateDegraded
	done := degraded && strings.Contains(st.Result.Message, fmt.Sprintf("spent %d%% of the last minute", percent))

	return done, cpuStatusSeen(st)
}
