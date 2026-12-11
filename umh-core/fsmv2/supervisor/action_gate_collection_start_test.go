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
	"sync"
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
	slowCollectionGateWorkerType       = "actiongateslowcollection"
	slowCollectionGateWorkerID         = "action-gate-slow-collection-worker"
	slowCollectionGateCollectionLength = 200 * time.Millisecond
)

type slowCollectionGateStatus struct {
	ID string `json:"id"`
}

type slowCollectionGateRecorder struct {
	mu                   sync.Mutex
	collectionStartedAts []time.Time
}

func (r *slowCollectionGateRecorder) record(collectionStartedAt time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.collectionStartedAts = append(r.collectionStartedAts, collectionStartedAt)
}

func (r *slowCollectionGateRecorder) recorded() []time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]time.Time{}, r.collectionStartedAts...)
}

type slowCollectionGateState struct {
	env      *actionGateEnv
	recorder *slowCollectionGateRecorder
}

func (slowCollectionGateState) String() string { return "slowcollectiongate" }

func (slowCollectionGateState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s slowCollectionGateState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)

	observed := snap.Observed.(fsmv2.Observation[slowCollectionGateStatus])
	s.recorder.record(observed.GetCollectionStartedAt())

	actionDone := s.env.actionEmitted.Swap(true)
	if actionDone && snap.Desired.IsShutdownRequested() {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
	}

	if actionDone {
		return fsmv2.NextResult[any, any]{State: s, Reason: "action done"}
	}

	return fsmv2.NextResult[any, any]{State: s, Action: actionGateSlowAction{env: s.env}, Reason: "starting the action"}
}

type slowCollectionGateWorker struct {
	initialState fsmv2.State[any, any]
}

func (w *slowCollectionGateWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	time.Sleep(slowCollectionGateCollectionLength)

	return fsmv2.NewObservation(slowCollectionGateStatus{ID: slowCollectionGateWorkerID}), nil
}

func (w *slowCollectionGateWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *slowCollectionGateWorker) GetInitialState() fsmv2.State[any, any] {
	return w.initialState
}

func newSlowCollectionGateSupervisor(state slowCollectionGateState) *supervisor.Supervisor[fsmv2.Observation[slowCollectionGateStatus], *config.DesiredState] {
	fsmv2.RegisterObservationInterval(slowCollectionGateWorkerType, actionGateObservationInterval)

	store := supervisor.CreateTestTriangularStoreForWorkerType(slowCollectionGateWorkerType)
	sup := supervisor.NewSupervisor[fsmv2.Observation[slowCollectionGateStatus], *config.DesiredState](supervisor.Config{
		WorkerType:   slowCollectionGateWorkerType,
		Store:        store,
		Logger:       deps.NewNopFSMLogger(),
		TickInterval: 10 * time.Millisecond,
	})

	identity := deps.Identity{ID: slowCollectionGateWorkerID, Name: "Slow Collection Gate Worker", WorkerType: slowCollectionGateWorkerType}
	Expect(sup.AddWorker(identity, &slowCollectionGateWorker{initialState: state})).To(Succeed())

	desired := persistence.Document{
		supervisor.FieldID:  slowCollectionGateWorkerID,
		"ShutdownRequested": false,
		"state":             "running",
	}
	_, err := store.SaveDesired(context.Background(), slowCollectionGateWorkerType, slowCollectionGateWorkerID, desired)
	Expect(err).NotTo(HaveOccurred())

	return sup
}

var _ = Describe("Action gate with a slow collection", func() {
	It("does not open on an observation whose collection started before the action finished and ended after it", func() {
		env := &actionGateEnv{}
		recorder := &slowCollectionGateRecorder{}
		sup := newSlowCollectionGateSupervisor(slowCollectionGateState{env: env, recorder: recorder})

		sup.Start(context.Background())
		defer sup.Shutdown()

		Eventually(env.finishedAt, 3*time.Second, 10*time.Millisecond).ShouldNot(BeZero())
		Eventually(func() int { return len(recorder.recorded()) }, 3*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", 2))

		for _, collectionStartedAt := range recorder.recorded()[1:] {
			Expect(collectionStartedAt).To(BeTemporally(">", env.finishedAt()),
				"Next ran on an observation whose collection started before the action finished")
		}
	})
})
