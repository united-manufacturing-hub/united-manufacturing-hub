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
	"errors"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type configErrorDeletionWorker struct {
	countingDeriveWorker
	sawDeleted atomic.Bool
}

func (w *configErrorDeletionWorker) GetInitialState() fsmv2.State[any, any] {
	return deletionRecordingState{sawDeleted: &w.sawDeleted}
}

type deletionRecordingState struct {
	sawDeleted *atomic.Bool
}

func (s deletionRecordingState) String() string { return "recording" }

func (s deletionRecordingState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s deletionRecordingState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	if marked, ok := snap.Desired.(fsmv2.Deletable); ok && marked.IsDeleted() {
		s.sawDeleted.Store(true)
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "recording"}
}

func storedStopFlags(ctx context.Context, store *mockTriangularStore, workerType, workerID string) (stop, deleted bool) {
	var desired supervisor.TestDesiredState
	Expect(store.LoadDesiredTyped(ctx, workerType, workerID, &desired)).To(Succeed())

	return desired.IsShutdownRequested(), desired.IsDeleted()
}

var _ = Describe("Deletion mark", func() {
	var (
		ctx      context.Context
		store    *mockTriangularStore
		workerID string
	)

	BeforeEach(func() {
		ctx = context.Background()
		store = newMockTriangularStore()
		workerID = mockIdentity().ID
	})

	It("reaches the worker's desired state on the next tick", func() {
		s := newSupervisorWithWorker(&mockWorker{}, store, supervisor.CollectorHealthConfig{})

		s.MarkDeleted()
		Expect(s.TestTick(ctx)).To(Succeed())

		stop, deleted := storedStopFlags(ctx, store, "test", workerID)
		Expect(stop).To(BeTrue())
		Expect(deleted).To(BeTrue())
	})

	It("stays when umh-core exits or a restart is requested afterwards", func() {
		s := newSupervisorWithWorker(&mockWorker{}, store, supervisor.CollectorHealthConfig{})

		s.MarkDeleted()
		Expect(s.TestRequestShutdown(ctx, workerID, "supervisor_shutdown")).To(Succeed())
		Expect(s.TestRequestShutdown(ctx, workerID, "restart_requested")).To(Succeed())
		Expect(s.TestTick(ctx)).To(Succeed())

		stop, deleted := storedStopFlags(ctx, store, "test", workerID)
		Expect(stop).To(BeTrue())
		Expect(deleted).To(BeTrue())
	})

	It("reaches a worker whose config fails to derive, whose tick saves no desired state", func() {
		worker := &configErrorDeletionWorker{}
		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType: "test",
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})
		Expect(s.AddWorker(mockIdentity(), worker)).To(Succeed())
		Expect(s.TestTick(ctx)).To(Succeed(), "a good tick caches the derive the config-error path falls back to")

		worker.err = &config.ConfigError{Field: "read", Err: errors.New("value is not a number")}

		s.TestUpdateUserSpec(config.UserSpec{Config: "broken"})

		s.MarkDeleted()

		Expect(s.TestTick(ctx)).To(MatchError(ContainSubstring("value is not a number")))

		Expect(worker.sawDeleted.Load()).To(BeTrue())

		_, storedDeleted := storedStopFlags(ctx, store, "test", workerID)
		Expect(storedDeleted).To(BeFalse(), "the config-error path saves nothing")
	})

	It("reaches the observation of a worker whose stored desired state lacks it", func() {
		const (
			workerType = "deletionobserved"
			observedID = "deletion-observed"
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		observedStore := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		s := supervisor.NewSupervisor[fsmv2.Observation[parentStopObservedStatus], *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      observedStore,
			Logger:     deps.NewNopFSMLogger(),
		})

		s.MarkDeleted()

		identity := deps.Identity{ID: observedID, Name: "Deletion Observed", WorkerType: workerType}
		Expect(s.AddWorker(identity, &parentStopObservedWorker{})).To(Succeed())
		s.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = s.RemoveWorkerForRestart(context.Background(), observedID)
		})

		var stored config.DesiredState
		Expect(observedStore.LoadDesiredTyped(ctx, workerType, observedID, &stored)).To(Succeed())
		Expect(stored.IsDeleted()).To(BeFalse(), "the worker was added after the mark")

		addedAt := time.Now()

		Eventually(func(g Gomega) {
			var observed fsmv2.Observation[parentStopObservedStatus]
			g.Expect(observedStore.LoadObservedTyped(ctx, workerType, observedID, &observed)).To(Succeed())
			g.Expect(observed.CollectedAt).To(BeTemporally(">", addedAt))
			g.Expect(observed.ShutdownRequested).To(BeTrue(), "the observation omits the stop a deletion implies")
		}, 3*time.Second, 25*time.Millisecond).Should(Succeed())
	})

	It("keeps the time it was first set", func() {
		s := newSupervisorWithWorker(&mockWorker{}, store, supervisor.CollectorHealthConfig{})

		s.MarkDeleted()
		firstMarkedAt, _ := s.DeletionMarkedAt()

		s.MarkDeleted()
		markedAt, marked := s.DeletionMarkedAt()

		Expect(marked).To(BeTrue())
		Expect(markedAt).To(Equal(firstMarkedAt))
	})
})
