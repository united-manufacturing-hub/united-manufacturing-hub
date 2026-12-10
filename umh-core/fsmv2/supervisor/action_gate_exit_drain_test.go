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

package supervisor_test

import (
	"context"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

const (
	exitGateWorkerType = "container"
	exitGateWorkerID   = "exit-gate-worker"

	productionGracefulShutdownTimeout = 2 * time.Second
)

type stopActionState struct {
	stopActionsEmitted *atomic.Int32
}

func (stopActionState) String() string { return "running" }

func (stopActionState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s stopActionState) Next(snapshot any) fsmv2.NextResult[any, any] {
	snap, _ := snapshot.(fsmv2.Snapshot)
	if snap.Desired != nil && snap.Desired.IsShutdownRequested() {
		if s.stopActionsEmitted.Load() >= 1 {
			return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
		}

		s.stopActionsEmitted.Add(1)

		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNone, State: s, Action: gateNoopAction{}, Reason: "stopping"}
	}

	return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNone, State: s, Action: gateNoopAction{}, Reason: "running"}
}

func startExitGateSupervisor(buf *shutdownTestSyncBuffer, gracefulShutdownTimeout time.Duration, initialState fsmv2.State[any, any], collectedAt func() time.Time) *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState] {
	triangularStore := supervisor.CreateTestTriangularStoreForWorkerType(exitGateWorkerType)

	s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
		WorkerType:              exitGateWorkerType,
		Store:                   triangularStore,
		Logger:                  deps.NewJSONFSMLogger(buf, deps.LevelDebug),
		TickInterval:            20 * time.Millisecond,
		GracefulShutdownTimeout: gracefulShutdownTimeout,
	})

	worker := &supervisor.TestWorker{
		InitialState: initialState,
		CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
			return &supervisor.TestObservedState{
				ID:          exitGateWorkerID,
				CollectedAt: collectedAt(),
				Desired:     &supervisor.TestDesiredState{},
			}, nil
		},
	}
	Expect(s.AddWorker(deps.Identity{ID: exitGateWorkerID, Name: "Exit Gate Worker", WorkerType: exitGateWorkerType}, worker)).To(Succeed())

	desiredDoc := persistence.Document{
		supervisor.FieldID:  exitGateWorkerID,
		"ShutdownRequested": false,
		"state":             "running",
	}
	_, err := triangularStore.SaveDesired(context.Background(), exitGateWorkerType, exitGateWorkerID, desiredDoc)
	Expect(err).ToNot(HaveOccurred())

	runCtx, cancel := context.WithCancel(context.Background())
	DeferCleanup(cancel)

	_ = s.Start(runCtx)
	DeferCleanup(s.Shutdown)

	Eventually(s.TestWorkerCount, 1*time.Second, 10*time.Millisecond).Should(Equal(1))
	Eventually(func() bool {
		return containsLogEvent(buf.String(), "action_gating_pending")
	}, 1*time.Second, 10*time.Millisecond).Should(BeTrue(), "the worker never dispatched an action")

	return s
}

var _ = Describe("The action gate during umh-core's exit", func() {
	var buf *shutdownTestSyncBuffer

	BeforeEach(func() {
		buf = &shutdownTestSyncBuffer{}
	})

	It("removes a mid-action worker with a frozen observation within the production drain budget of a leaf level", func() {
		frozen := time.Now()
		s := startExitGateSupervisor(buf, productionGracefulShutdownTimeout, gatedActionState{}, func() time.Time { return frozen })

		shutdownStart := time.Now()

		s.Shutdown()
		GinkgoWriter.Printf("shutdown took %s\n", time.Since(shutdownStart))

		Expect(containsLogEvent(buf.String(), "graceful_shutdown_timeout")).To(BeFalse(),
			"the level ran out of its 2s drain budget before the worker was removed")
		Expect(containsLogEvent(buf.String(), "graceful_shutdown_workers_removed")).To(BeTrue(),
			"the drain loop did not end through worker removal")
	})

	It("lets a worker that emits one more action while it stops waits for the exit limit only once", func() {
		maxExitLimit := 2 * fsmv2.DefaultObservationTimeout
		frozen := time.Now()
		s := startExitGateSupervisor(buf, 4*maxExitLimit, stopActionState{stopActionsEmitted: &atomic.Int32{}}, func() time.Time { return frozen })

		exitLimit := s.TestActionGateExitLimit()
		shutdownStart := time.Now()

		s.Shutdown()

		shutdownDuration := time.Since(shutdownStart)
		GinkgoWriter.Printf("shutdown took %s, escapes logged: %d\n", shutdownDuration, len(findLogEvents(buf.String(), "action_gate_shutdown_escape")))

		Expect(shutdownDuration).To(BeNumerically("<", exitLimit+1500*time.Millisecond),
			"the exit wait restarted when the stopping worker emitted its next action")
	})
})
