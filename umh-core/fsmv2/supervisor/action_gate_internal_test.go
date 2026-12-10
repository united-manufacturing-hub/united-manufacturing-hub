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

package supervisor

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

const (
	internalGateWorkerType = "container"
	internalGateWorkerID   = "internal-gate-worker"
)

func newInternalGateWorker() (*Supervisor[*TestObservedState, *TestDesiredState], *WorkerContext[*TestObservedState, *TestDesiredState]) {
	return newInternalGateWorkerWithShutdownTimeout(0)
}

func newInternalGateWorkerWithShutdownTimeout(gracefulShutdownTimeout time.Duration) (*Supervisor[*TestObservedState, *TestDesiredState], *WorkerContext[*TestObservedState, *TestDesiredState]) {
	s := NewSupervisor[*TestObservedState, *TestDesiredState](Config{
		WorkerType:              internalGateWorkerType,
		Store:                   CreateTestTriangularStoreForWorkerType(internalGateWorkerType),
		Logger:                  deps.NewNopFSMLogger(),
		GracefulShutdownTimeout: gracefulShutdownTimeout,
	})
	worker := &TestWorker{
		CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
			return &TestObservedState{ID: internalGateWorkerID, CollectedAt: time.Now(), Desired: &TestDesiredState{}}, nil
		},
	}
	Expect(s.AddWorker(deps.Identity{ID: internalGateWorkerID, Name: "Internal Gate Worker", WorkerType: internalGateWorkerType}, worker)).To(Succeed())

	s.mu.RLock()
	workerCtx := s.workers[internalGateWorkerID]
	s.mu.RUnlock()

	return s, workerCtx
}

var _ = Describe("The action gate's record of a finished action", func() {
	It("ignores the completion result of an action the gate does not wait for", func() {
		s, workerCtx := newInternalGateWorker()

		s.armActionGate(workerCtx, "second-action")
		workerCtx.recordActionFinished(deps.ActionResult{ActionType: "first-action", Timestamp: time.Now(), Success: true})

		Expect(s.actionGateBlocks(workerCtx, time.Now().Add(time.Second), false)).To(BeTrue(),
			"the result of another action opened the gate")

		workerCtx.recordActionFinished(deps.ActionResult{ActionType: "second-action", Timestamp: time.Now(), Success: true})

		Expect(s.actionGateBlocks(workerCtx, time.Now().Add(time.Second), false)).To(BeFalse())
	})
})

var _ = Describe("The action gate and the action history", func() {
	It("keeps the gate closed for an observation whose collection read the action history before the finished action was recorded", func() {
		s, workerCtx := newInternalGateWorker()

		s.armActionGate(workerCtx, "history-action")

		executorResultTimestamp := time.Now()

		time.Sleep(time.Millisecond)

		collectionStartedAt := time.Now()
		historyReadByCollection := workerCtx.actionHistory.Drain()

		workerCtx.executor.TestRunCompletionCallback(deps.ActionResult{
			Timestamp:  executorResultTimestamp,
			ActionType: "history-action",
			Success:    true,
		})

		Expect(historyReadByCollection).To(BeEmpty())
		Expect(s.actionGateBlocks(workerCtx, collectionStartedAt, false)).To(BeTrue(),
			"the gate opened on an observation whose action history lacks the finished action")
	})
})

var _ = Describe("The action gate during umh-core's exit", func() {
	It("keeps the gate closed for a worker that is not asked to stop", func() {
		s, workerCtx := newInternalGateWorkerWithShutdownTimeout(20 * time.Millisecond)
		s.exitDraining.Store(true)

		s.armActionGate(workerCtx, "running-action")
		Expect(s.actionGateBlocks(workerCtx, time.Now(), false)).To(BeTrue())

		time.Sleep(2 * s.actionGateExitLimit())

		Expect(s.actionGateBlocks(workerCtx, time.Now(), false)).To(BeTrue(),
			"the exit escape released the gate for a worker that was not asked to stop")
	})

	It("counts only the time the gate blocked a stopping worker towards the exit limit", func() {
		s, workerCtx := newInternalGateWorkerWithShutdownTimeout(200 * time.Millisecond)
		s.exitDraining.Store(true)

		s.armActionGate(workerCtx, "first-stop-action")
		Expect(s.actionGateBlocks(workerCtx, time.Now(), true)).To(BeTrue())

		workerCtx.recordActionFinished(deps.ActionResult{ActionType: "first-stop-action", Timestamp: time.Now(), Success: true})
		time.Sleep(time.Millisecond)
		Expect(s.actionGateBlocks(workerCtx, time.Now(), true)).To(BeFalse())

		time.Sleep(2 * s.actionGateExitLimit())

		s.armActionGate(workerCtx, "second-stop-action")
		Expect(s.actionGateBlocks(workerCtx, time.Now(), true)).To(BeTrue(),
			"the second action passed the gate at once, although the gate blocked the worker only briefly before")
	})
})
