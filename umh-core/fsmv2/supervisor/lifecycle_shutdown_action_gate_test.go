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

// ENG-4971: a worker whose action is pending at Shutdown() is still reaped.
// ENG-8514: the action gate also holds while the worker stops, so a worker
// whose observation is frozen is reaped once the gate's exit limit has passed.
package supervisor_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type gateNoopAction struct{}

func (gateNoopAction) Name() string { return "gate-noop-action" }

func (gateNoopAction) Execute(_ context.Context, _ any) error { return nil }

type gatedActionState struct{}

func (gatedActionState) String() string { return "running" }

func (gatedActionState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s gatedActionState) Next(snapshot any) fsmv2.NextResult[any, any] {
	if snap, ok := snapshot.(fsmv2.Snapshot); ok {
		if snap.Desired.IsShutdownRequested() {
			return fsmv2.NextResult[any, any]{
				Signal: fsmv2.SignalNeedsRemoval,
				State:  s,
				Reason: "shutdown requested",
			}
		}
	}

	return fsmv2.NextResult[any, any]{
		Signal: fsmv2.SignalNone,
		State:  s,
		Action: gateNoopAction{},
		Reason: "running, dispatching action",
	}
}

var _ = Describe("Shutdown reap past action gating (ENG-4971)", func() {
	const (
		workerType = "container"
		workerID   = "gated-drain-worker"
	)

	var buf *shutdownTestSyncBuffer

	BeforeEach(func() {
		buf = &shutdownTestSyncBuffer{}
	})

	It("reaps a mid-action worker with a frozen observation once the action gate has blocked for its exit limit, and warns Sentry", func() {
		triangularStore := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		logger := deps.NewJSONFSMLogger(buf, deps.LevelDebug)

		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:              workerType,
			Store:                   triangularStore,
			Logger:                  logger,
			TickInterval:            20 * time.Millisecond,
			GracefulShutdownTimeout: supervisor.TestActionGateExitLimit() + 3*time.Second,
		})

		identity := deps.Identity{
			ID:         workerID,
			Name:       "Gated Drain Worker",
			WorkerType: workerType,
		}

		frozen := time.Now()
		worker := &supervisor.TestWorker{
			InitialState: gatedActionState{},
			CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
				return &supervisor.TestObservedState{
					ID:          workerID,
					CollectedAt: frozen,
					Desired:     &supervisor.TestDesiredState{},
				}, nil
			},
		}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		ctx := context.Background()
		desiredDoc := persistence.Document{
			supervisor.FieldID:  workerID,
			"ShutdownRequested": false,
			"state":             "running",
		}
		_, err := triangularStore.SaveDesired(ctx, workerType, workerID, desiredDoc)
		Expect(err).ToNot(HaveOccurred())

		runCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		_ = s.Start(runCtx)
		defer s.Shutdown()

		Eventually(s.TestWorkerCount, 1*time.Second, 10*time.Millisecond).Should(Equal(1))
		Eventually(func() bool {
			return containsLogEvent(buf.String(), "action_gating_pending")
		}, 1*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"worker never dispatched an action, so the action-gating path under test was never armed")

		shutdownStart := time.Now()

		s.Shutdown()

		Expect(time.Since(shutdownStart)).To(BeNumerically(">=", supervisor.TestActionGateExitLimit()),
			"Next ran on the frozen observation before the exit limit")
		Expect(s.TestWorkerCount()).To(Equal(0), "the mid-action worker was not reaped")
		Expect(containsLogEvent(buf.String(), "graceful_shutdown_workers_removed")).To(BeTrue())
		Expect(containsLogEvent(buf.String(), "graceful_shutdown_timeout")).To(BeFalse())

		escapes := findLogEvents(buf.String(), "action_gate_shutdown_escape")
		Expect(escapes).To(HaveLen(1))
		Expect(escapes[0]).To(HaveKeyWithValue("level", "warn"))
		Expect(escapes[0]).To(HaveKeyWithValue("feature", string(deps.FeatureFSMv2)))
	})

	It("holds the action gate when no shutdown is requested so the worker does not progress", func() {
		triangularStore := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		logger := deps.NewJSONFSMLogger(buf, deps.LevelDebug)

		// EnableTraceLogging makes the blocked-gate path observable:
		// action_gating_blocked is logged via logTrace, which only emits when
		// trace logging is on. The first spec does not need it; this one asserts
		// the blocked-path log line directly, so it must enable it.
		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:         workerType,
			Store:              triangularStore,
			Logger:             logger,
			TickInterval:       20 * time.Millisecond,
			EnableTraceLogging: true,
		})

		identity := deps.Identity{
			ID:         workerID,
			Name:       "Gated Drain Worker",
			WorkerType: workerType,
		}

		// Same frozen observation timestamp as the first spec: no observation
		// collected after the action finished ever arrives, so the gate holds.
		frozen := time.Now()
		worker := &supervisor.TestWorker{
			InitialState: gatedActionState{},
			CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
				return &supervisor.TestObservedState{
					ID:          workerID,
					CollectedAt: frozen,
					Desired:     &supervisor.TestDesiredState{},
				}, nil
			},
		}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		ctx := context.Background()
		desiredDoc := persistence.Document{
			supervisor.FieldID:  workerID,
			"ShutdownRequested": false,
			"state":             "running",
		}
		_, err := triangularStore.SaveDesired(ctx, workerType, workerID, desiredDoc)
		Expect(err).ToNot(HaveOccurred())

		runCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		_ = s.Start(runCtx)
		defer s.Shutdown()

		// Worker must be alive first.
		Eventually(s.TestWorkerCount, 1*time.Second, 10*time.Millisecond).Should(Equal(1))

		// Wait until the action is dispatched and the gate is armed. The frozen
		// timestamp then keeps it armed every following tick.
		Eventually(func() bool {
			return containsLogEvent(buf.String(), "action_gating_pending")
		}, 1*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"worker never dispatched an action, so the action-gating path under test was never armed")

		// Without shutdown the gate must engage and block Next(): the blocked-path
		// log line is the positive proof the gate held. Deleting the gate (or
		// neutralizing it to `if false`) skips this whole block, so this line
		// never appears and this assertion fails. That is the falsifiability the
		// first spec lacks: the first spec passes even with the gate gone, this
		// one does not.
		Eventually(func() bool {
			return containsLogEvent(buf.String(), "action_gating_blocked")
		}, 1*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"action_gating_blocked never logged: the gate did not engage, so the worker would progress past a pending action without shutdown")

		// The worker must stay resident and never reap: with no shutdown the
		// gatedActionState shutdown branch is unreachable, so SignalNeedsRemoval
		// is never emitted while the gate holds.
		Consistently(s.TestWorkerCount, 300*time.Millisecond, 20*time.Millisecond).Should(Equal(1),
			"the worker reaped without a shutdown request, which means the gate did not hold")
	})
})
