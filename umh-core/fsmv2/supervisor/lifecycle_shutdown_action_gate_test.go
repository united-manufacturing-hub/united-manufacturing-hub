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

// ENG-4971: a worker whose action is pending at its deletion is still reaped.
// ENG-8514: the action gate also holds for a deleted worker, so the worker is
// reaped once an observation collected after its action has finished arrives.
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

var _ = Describe("Deletion reap past action gating (ENG-4971)", func() {
	const (
		workerType = "container"
		workerID   = "gated-action-worker"
	)

	var buf *shutdownTestSyncBuffer

	BeforeEach(func() {
		buf = &shutdownTestSyncBuffer{}
	})

	It("reaps a mid-action worker after its deletion once an observation collected after the action arrives", func() {
		triangularStore := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		logger := deps.NewJSONFSMLogger(buf, deps.LevelDebug)

		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:   workerType,
			Store:        triangularStore,
			Logger:       logger,
			TickInterval: 20 * time.Millisecond,
		})

		identity := deps.Identity{
			ID:         workerID,
			Name:       "Gated Action Worker",
			WorkerType: workerType,
		}

		frozen := time.Now()
		collectionFrozen := &atomic.Bool{}
		collectionFrozen.Store(true)
		worker := &supervisor.TestWorker{
			InitialState: gatedActionState{},
			CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
				collectedAt := time.Now()
				if collectionFrozen.Load() {
					collectedAt = frozen
				}

				return &supervisor.TestObservedState{
					ID:          workerID,
					CollectedAt: collectedAt,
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
		defer s.Shutdown() // Idempotent; reaps if an assertion fails early.

		// Worker must be alive first.
		Eventually(s.TestWorkerCount, 1*time.Second, 10*time.Millisecond).Should(Equal(1))

		Eventually(func() bool {
			return containsLogEvent(buf.String(), "action_gating_pending")
		}, 1*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"worker never dispatched an action, so the action-gating path under test was never armed")

		s.TestMarkDeleted()

		Consistently(s.TestWorkerCount, 500*time.Millisecond, 10*time.Millisecond).Should(Equal(1),
			"Next ran on an observation collected before the action finished")

		collectionFrozen.Store(false)

		Eventually(s.TestWorkerCount, 1*time.Second, 10*time.Millisecond).Should(Equal(0),
			"expected the mid-action worker to be reaped after its deletion")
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
			Name:       "Gated Action Worker",
			WorkerType: workerType,
		}

		// Same frozen observation timestamp as the first spec: once an action is
		// pending the gating predicate currentObsTime.After(lastActionObsTime)
		// stays false, so the gate holds for as many ticks as we run.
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
