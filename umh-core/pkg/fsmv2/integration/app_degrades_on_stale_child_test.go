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

package integration_test

import (
	"context"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/register"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/application/snapshot"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/application/state"

	_ "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/configworker"
	_ "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/configworker/state"
)

const (
	staleProbeWorkerType = "stale-probe-monitor"
	staleProbeChildName  = "stale-probe"
	staleProbeInterval   = 1 * time.Second
)

type staleProbeStatus struct {
	Answered bool `json:"answered"`
}

// staleProbeCheckGate is held by the test to make every check of the probe
// monitor block, so the monitor stops reporting without its check returning.
var staleProbeCheckGate sync.Mutex

func pollStaleProbe(_ context.Context, _ struct{}, _ struct{}) (staleProbeStatus, error) {
	staleProbeCheckGate.Lock()
	staleProbeCheckGate.Unlock()

	return staleProbeStatus{Answered: true}, nil
}

func init() {
	simple.Register(simple.MonitorSpec[struct{}, staleProbeStatus, struct{}]{
		WorkerType: staleProbeWorkerType,
		Interval:   staleProbeInterval,
		Poll:       pollStaleProbe,
		Health: func(_ struct{}, _ staleProbeStatus) simple.Health {
			return simple.Healthy("answered")
		},
	})
}

var _ = Describe("Application supervisor with a monitor that stops reporting", func() {
	const configWorkerKey = "configworker"

	AfterEach(func() {
		register.ClearGlobalDeps(configWorkerKey)
	})

	It("stays Running until the monitor's maximum observation age has passed, then moves to Degraded", func() {
		ctx := context.Background()

		registry := dynamicchildren.NewWriter()
		register.SetGlobalDeps[*dynamicchildren.Registry](configWorkerKey, registry.Registry())
		probeRef := dynamicchildren.Ref{WorkerType: staleProbeWorkerType, Name: staleProbeChildName}
		Expect(registry.Upsert(probeRef, map[string]any{})).To(Succeed())

		sup, _, _ := newAppSupervisorWithStore(deps.NewNopFSMLogger())
		sup.TestMarkAsStarted()
		DeferCleanup(sup.Shutdown)

		runningStateName := (&state.RunningState{}).String()
		degradedStateName := (&state.DegradedState{}).String()
		staleChildReason := snapshot.ApplicationStatus{ChildrenStale: 1}.InfrastructureReason()

		tickAndReadState := func() string {
			_ = sup.TestTick(ctx)

			return sup.GetCurrentStateName()
		}

		Eventually(func() bool {
			stateName := tickAndReadState()
			probe, spawned := sup.GetChildren()[staleProbeChildName]

			return spawned && !probe.IsObservationStale() && stateName == runningStateName
		}, "10s", "100ms").Should(BeTrue(), "the probe monitor reports and the application runs")

		staleProbeCheckGate.Lock()
		DeferCleanup(staleProbeCheckGate.Unlock)

		// the last reading is at most one interval older than the moment the checks stop
		maxObservationAge := fsmv2.MaxObservationAge(staleProbeInterval)
		Consistently(tickAndReadState, maxObservationAge-2*staleProbeInterval, 100*time.Millisecond).
			Should(Equal(runningStateName), "a reading inside the maximum observation age keeps the application running")

		Eventually(tickAndReadState, 2*staleProbeInterval+time.Second, 100*time.Millisecond).
			Should(Equal(degradedStateName), "a reading past the maximum observation age degrades the application")

		_, reason := sup.GetCurrentStateNameAndReason()
		Expect(reason).To(Equal(staleChildReason))
	})
})
