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
	"fmt"
	"strings"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/scenariorunner"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/cpuhealth/fakebox"
	fsmv2cpu "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/cpu"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

const (
	cpuBlindHostStat   = "/proc/stat"
	cpuBlindCgroupStat = constants.CgroupMountPath + "/cpu.stat"

	// The machine this scenario runs on, while it can still be read. It is a
	// quiet four-core box with no CPU limit: nothing here is near any mark, so
	// every verdict in this story comes from what could and could not be read
	// rather than from a number crossing a threshold.
	cpuBlindCores      = 4
	cpuBlindHostBusy   = 0.30
	cpuBlindUsageCores = 0.5
	cpuBlindPressure   = 0.02

	// cpuBlindHold is how much machine time the second outage must last. The
	// box advances one machine second per read, so the wait sees that many
	// readings without cpu.stat, not only the one the Set produced.
	cpuBlindHold = 5 * time.Second

	// cpuBlindNotMeasured starts the reason the worker reports when a file it
	// needs cannot be read.
	cpuBlindNotMeasured = "CPU not measured"
)

// CPUBlindScenario drives the real CPU monitor over a fake machine and then
// takes away, one at a time, the two files it reads its numbers from.
//
// The story is that each outage turns the worker degraded, because a machine
// it cannot measure is not proven healthy. Its reading stays Fresh through
// both outages, and its reason says the CPU was not measured.
//
// The second outage keeps the first, so the story tests the two failures
// rather than a recovery.
var CPUBlindScenario = scenariorunner.Scenario{
	Name:        "cpu-blind",
	Description: "Takes away the two files the CPU monitor reads, one at a time",

	ExpectedWarnings: []string{"cpu::read_failed::error"},

	Dependencies: func() (map[string]any, func(), error) {
		box := newTickingBox(constants.CgroupMountPath, cpuBlindMachine())
		m := cpuMachineDeps(box)

		// The box advances on the sampler's read of cpu.pressure, which this
		// scenario never takes away, so machine time keeps moving through both
		// outages.
		box.StartPerRead(fsmv2cpu.PollInterval)

		return m, box.Stop, nil
	},

	Run: func(ctx context.Context, env scenariorunner.Env) error {
		machine, err := cpuMachineFromDeps(env)
		if err != nil {
			return err
		}

		env.Step("create the cpu monitor on a quiet machine")

		if err := env.Client.Upsert(fsmv2cpu.Ref, nil); err != nil {
			return fmt.Errorf("upsert cpu monitor: %w", err)
		}

		// A headline naming the machine's usage proves the worker described the
		// readable machine, so the degraded reason the later waits look for is
		// a change.
		if err := waitCPUFirstReading(ctx, env, "first reading healthy", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			healthy := !st.Degraded && st.Result.Verdict.State == resourcehealth.StateHealthy
			done := healthy && strings.Contains(st.Result.Message, "The machine is using 1.2 of 4 cores")

			return done, cpuStatusSeen(st)
		}); err != nil {
			return err
		}

		env.Step("take /proc/stat away; the worker turns degraded because the CPU is not measured")
		machine.box.Set(cpuBlindMachine(cpuBlindHostStat))

		if err := waitCPUFresh(ctx, env, "degraded with \"CPU not measured\" without /proc/stat", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			degraded := st.Degraded && strings.Contains(st.Reason, cpuBlindNotMeasured)

			return degraded, cpuStatusSeen(st)
		}); err != nil {
			return err
		}

		env.Step("take cpu.stat away as well; the worker stays degraded")
		setAt := machine.box.MachineNow()
		machine.box.Set(cpuBlindMachine(cpuBlindHostStat, cpuBlindCgroupStat))

		return waitCPUFresh(ctx, env, "degraded without cpu.stat for 5 seconds of machine time", func(st simple.Status[fsmv2cpu.CPUStatus]) (bool, string) {
			degraded := st.Degraded && strings.Contains(st.Reason, cpuBlindNotMeasured)
			held := machine.box.MachineNow().Sub(setAt) >= cpuBlindHold

			seen := fmt.Sprintf("%s held=%s", cpuStatusSeen(st), machine.box.MachineNow().Sub(setAt))

			return degraded && held, seen
		})
	},
}

// cpuBlindMachine is this scenario's machine with the named files unreadable.
func cpuBlindMachine(unreadable ...string) fakebox.Condition {
	return fakebox.Condition{
		Cores:      cpuBlindCores,
		HostBusy:   cpuBlindHostBusy,
		UsageCores: cpuBlindUsageCores,
		Pressure:   cpuBlindPressure,
		PsiPresent: true,
		Unreadable: unreadable,
	}
}
