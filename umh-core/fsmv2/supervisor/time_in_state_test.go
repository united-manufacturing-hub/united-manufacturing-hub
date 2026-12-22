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
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type timeInStateStatus struct {
	ID string `json:"id"`
}

type timeInStateObservation = fsmv2.Observation[timeInStateStatus]

// timeInStateFirstState stays until leave is set, then transitions to next.
type timeInStateFirstState struct {
	leave *atomic.Bool
	next  fsmv2.State[any, any]
}

func (s *timeInStateFirstState) Next(_ any) fsmv2.NextResult[any, any] {
	if s.leave.Load() {
		return fsmv2.Transition(s.next, fsmv2.SignalNone, nil, "leaving first state", nil)
	}

	return fsmv2.Transition(s, fsmv2.SignalNone, nil, "staying in first state", nil)
}

func (s *timeInStateFirstState) String() string { return "TimeInStateFirst" }

func (s *timeInStateFirstState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

// timeInStateSecondState records the time in state and the state names its first Next call reads, and when that call ran.
type timeInStateSecondState struct {
	readTimeInStateMs      atomic.Int64
	readObservedStateName  atomic.Value
	readFrameworkStateName atomic.Value
	// a time.Time, not UnixNano: the monotonic reading keeps the duration right when the wall clock is set back
	calledAt atomic.Pointer[time.Time]
	called   atomic.Bool
}

func (s *timeInStateSecondState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snapshot := snapshotAny.(fsmv2.Snapshot)
	observation := snapshot.Observed.(timeInStateObservation)

	if s.called.CompareAndSwap(false, true) {
		s.readTimeInStateMs.Store(observation.Metrics.Framework.TimeInCurrentStateMs)
		s.readObservedStateName.Store(observation.State)
		s.readFrameworkStateName.Store(observation.Metrics.Framework.StateName)

		calledAt := time.Now()
		s.calledAt.Store(&calledAt)
	}

	return fsmv2.Transition(s, fsmv2.SignalNone, nil, "in second state", nil)
}

func (s *timeInStateSecondState) String() string { return "TimeInStateSecond" }

func (s *timeInStateSecondState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

// timeInStateWorker stops saving observations once freezeCollection is set, so the stored observation stays from before the transition.
type timeInStateWorker struct {
	initial          fsmv2.State[any, any]
	freezeCollection *atomic.Bool
}

func (w *timeInStateWorker) CollectObservedState(ctx context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.freezeCollection.Load() {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	return fsmv2.NewObservation(timeInStateStatus{ID: "time-in-state-worker"}), nil
}

func (w *timeInStateWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}, State: "running"}, nil
}

func (w *timeInStateWorker) GetInitialState() fsmv2.State[any, any] {
	return w.initial
}

// heldCollectionWorker holds one collection open until release is closed; every later collection blocks until its context ends.
type heldCollectionWorker struct {
	initial           fsmv2.State[any, any]
	holdNext          *atomic.Bool
	heldStarted       chan struct{}
	release           chan struct{}
	heldCollectionRan atomic.Bool
}

func (w *heldCollectionWorker) CollectObservedState(ctx context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.heldCollectionRan.Load() {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	if !w.holdNext.Load() {
		return fsmv2.NewObservation(timeInStateStatus{ID: "held-collection-worker"}), nil
	}

	w.heldCollectionRan.Store(true)
	close(w.heldStarted)

	select {
	case <-w.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	return fsmv2.NewObservation(timeInStateStatus{ID: "held-collection-worker"}), nil
}

func (w *heldCollectionWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}, State: "running"}, nil
}

func (w *heldCollectionWorker) GetInitialState() fsmv2.State[any, any] {
	return w.initial
}

var _ = Describe("Time in state after a transition (ENG-7940)", func() {
	It("does not count the time of the previous state in the first Next of the new state", func() {
		const (
			workerType          = "time-in-state-transition"
			workerID            = "time-in-state-worker"
			firstStateMinimumMs = 300
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		leaveFirst := &atomic.Bool{}
		freezeCollection := &atomic.Bool{}
		second := &timeInStateSecondState{}
		first := &timeInStateFirstState{leave: leaveFirst, next: second}

		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		sup := supervisor.NewSupervisor[timeInStateObservation, *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		ctx := context.Background()
		identity := deps.Identity{ID: workerID, Name: "Time In State Worker", WorkerType: workerType}
		Expect(sup.AddWorker(identity, &timeInStateWorker{initial: first, freezeCollection: freezeCollection})).To(Succeed())

		sup.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = sup.RemoveWorkerForRestart(context.Background(), workerID)
		})

		storedTimeInStateMs := func() int64 {
			var loaded timeInStateObservation
			if err := store.LoadObservedTyped(ctx, workerType, workerID, &loaded); err != nil {
				return 0
			}

			return loaded.Metrics.Framework.TimeInCurrentStateMs
		}

		Eventually(storedTimeInStateMs, 3*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", firstStateMinimumMs),
			"the collector must have stored a time in state of the first state")

		freezeCollection.Store(true)
		leaveFirst.Store(true)

		transitionStartedAt := time.Now()

		Expect(sup.TestTick(ctx)).To(Succeed())
		Expect(sup.TestTick(ctx)).To(Succeed())

		staleTimeInStateMs := storedTimeInStateMs()
		Expect(staleTimeInStateMs).To(BeNumerically(">=", firstStateMinimumMs),
			"the stored observation must still hold the first state's time in state, or the spec does not test the stale path")
		Expect(second.called.Load()).To(BeTrue(), "the second state's Next must have run")

		maximumTimeInSecondStateMs := second.calledAt.Load().Sub(transitionStartedAt).Milliseconds()
		Expect(maximumTimeInSecondStateMs).To(BeNumerically("<", staleTimeInStateMs),
			"the ticks took as long as the first state's stored time in state, so the spec cannot tell the two values apart")
		Expect(second.readTimeInStateMs.Load()).To(BeNumerically("<=", maximumTimeInSecondStateMs),
			"the second state read a time in state longer than it has existed, so the value belongs to the first state")
	})

	It("stores the state name of the state whose time in state the observation holds, when a transition runs during a collection", func() {
		const (
			workerType          = "time-in-state-held-collection"
			workerID            = "held-collection-worker"
			firstStateMinimumMs = 300
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		leaveFirst := &atomic.Bool{}
		second := &timeInStateSecondState{}
		first := &timeInStateFirstState{leave: leaveFirst, next: second}
		worker := &heldCollectionWorker{
			initial:     first,
			holdNext:    &atomic.Bool{},
			heldStarted: make(chan struct{}),
			release:     make(chan struct{}),
		}

		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		sup := supervisor.NewSupervisor[timeInStateObservation, *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		ctx := context.Background()
		identity := deps.Identity{ID: workerID, Name: "Held Collection Worker", WorkerType: workerType}
		Expect(sup.AddWorker(identity, worker)).To(Succeed())

		sup.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = sup.RemoveWorkerForRestart(context.Background(), workerID)
		})

		loadStored := func() timeInStateObservation {
			var loaded timeInStateObservation

			_ = store.LoadObservedTyped(ctx, workerType, workerID, &loaded)

			return loaded
		}

		Eventually(func() int64 { return loadStored().Metrics.Framework.TimeInCurrentStateMs }, 3*time.Second, 10*time.Millisecond).
			Should(BeNumerically(">=", firstStateMinimumMs), "the first state must have run long enough to tell its time in state apart")

		worker.holdNext.Store(true)
		Eventually(worker.heldStarted, 2*time.Second).Should(BeClosed(), "a collection must be held open")

		leaveFirst.Store(true)
		Expect(sup.TestTick(ctx)).To(Succeed())
		Expect(sup.TestTick(ctx)).To(Succeed())
		Expect(second.called.Load()).To(BeTrue(), "the transition to the second state must run while the collection is held")

		releasedAt := time.Now()

		close(worker.release)
		Eventually(func() time.Time { return loadStored().CollectedAt }, 2*time.Second, 10*time.Millisecond).Should(BeTemporally(">", releasedAt),
			"the held collection must be stored")

		stored := loadStored()
		Expect(stored.Metrics.Framework.TimeInCurrentStateMs).To(BeNumerically(">=", firstStateMinimumMs),
			"the held collection must hold the first state's time in state, or the spec does not test the mixed pair")
		Expect(stored.State).To(Equal(first.String()),
			"the stored observation names a state other than the one its time in state was measured for")
	})

	It("names the new state in both the observation's state and its framework metrics in the first Next after a transition", func() {
		const (
			workerType = "time-in-state-state-name"
			workerID   = "state-name-worker"
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		leaveFirst := &atomic.Bool{}
		freezeCollection := &atomic.Bool{}
		second := &timeInStateSecondState{}
		first := &timeInStateFirstState{leave: leaveFirst, next: second}

		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		sup := supervisor.NewSupervisor[timeInStateObservation, *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		ctx := context.Background()
		identity := deps.Identity{ID: workerID, Name: "State Name Worker", WorkerType: workerType}
		Expect(sup.AddWorker(identity, &timeInStateWorker{initial: first, freezeCollection: freezeCollection})).To(Succeed())

		sup.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = sup.RemoveWorkerForRestart(context.Background(), workerID)
		})

		storedStateName := func() string {
			var loaded timeInStateObservation

			_ = store.LoadObservedTyped(ctx, workerType, workerID, &loaded)

			return loaded.State
		}

		Eventually(storedStateName, 3*time.Second, 10*time.Millisecond).Should(Equal(first.String()),
			"the collector must have stored an observation of the first state")

		freezeCollection.Store(true)
		leaveFirst.Store(true)

		Expect(sup.TestTick(ctx)).To(Succeed())
		Expect(sup.TestTick(ctx)).To(Succeed())

		Expect(storedStateName()).To(Equal(first.String()),
			"the stored observation must still name the first state, or the spec does not test the stale path")
		Expect(second.called.Load()).To(BeTrue(), "the second state's Next must have run")
		Expect(second.readFrameworkStateName.Load()).To(Equal(second.String()),
			"the framework metrics in the second state's first Next must name the second state")
		Expect(second.readObservedStateName.Load()).To(Equal(second.String()),
			"the observation's state in the second state's first Next names a state other than its framework metrics")
	})
})
