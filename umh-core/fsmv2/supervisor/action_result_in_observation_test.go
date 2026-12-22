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
	actionResultObservationWorkerType = "actionresultinobservation"
	actionResultObservationWorkerID   = "action-result-in-observation-worker"

	actionResultObservationTickInterval       = 5 * time.Millisecond
	actionResultObservationCollectionInterval = 200 * time.Millisecond
)

type actionResultObservationStatus struct {
	ID string `json:"id"`
}

type actionResultObservationAction struct{}

func (actionResultObservationAction) Name() string { return "action-result-in-observation" }

func (actionResultObservationAction) Execute(context.Context, any) error { return nil }

type actionResultObservationRecorder struct {
	mu            sync.Mutex
	actionEmitted atomic.Bool
	histories     [][]deps.ActionResult
}

func (r *actionResultObservationRecorder) record(history []deps.ActionResult) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.histories = append(r.histories, history)
}

func (r *actionResultObservationRecorder) recorded() [][]deps.ActionResult {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([][]deps.ActionResult{}, r.histories...)
}

type actionResultObservationState struct {
	recorder *actionResultObservationRecorder
}

func (actionResultObservationState) String() string { return "actionresultinobservation" }

func (actionResultObservationState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s actionResultObservationState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)

	observed := snap.Observed.(fsmv2.Observation[actionResultObservationStatus])
	s.recorder.record(observed.LastActionResults)

	if s.recorder.actionEmitted.Swap(true) {
		return fsmv2.NextResult[any, any]{State: s, Reason: "action done"}
	}

	return fsmv2.NextResult[any, any]{State: s, Action: actionResultObservationAction{}, Reason: "starting the action"}
}

type actionResultObservationWorker struct {
	initialState fsmv2.State[any, any]
}

func (w *actionResultObservationWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return fsmv2.NewObservation(actionResultObservationStatus{ID: actionResultObservationWorkerID}), nil
}

func (w *actionResultObservationWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *actionResultObservationWorker) GetInitialState() fsmv2.State[any, any] {
	return w.initialState
}

func newActionResultObservationSupervisor(state actionResultObservationState) *supervisor.Supervisor[fsmv2.Observation[actionResultObservationStatus], *config.DesiredState] {
	fsmv2.RegisterObservationInterval(actionResultObservationWorkerType, actionResultObservationCollectionInterval)

	store := supervisor.CreateTestTriangularStoreForWorkerType(actionResultObservationWorkerType)
	sup := supervisor.NewSupervisor[fsmv2.Observation[actionResultObservationStatus], *config.DesiredState](supervisor.Config{
		WorkerType:   actionResultObservationWorkerType,
		Store:        store,
		Logger:       deps.NewNopFSMLogger(),
		TickInterval: actionResultObservationTickInterval,
	})

	identity := deps.Identity{ID: actionResultObservationWorkerID, Name: "Action Result In Observation Worker", WorkerType: actionResultObservationWorkerType}
	Expect(sup.AddWorker(identity, &actionResultObservationWorker{initialState: state})).To(Succeed())

	desired := persistence.Document{
		supervisor.FieldID:  actionResultObservationWorkerID,
		"ShutdownRequested": false,
		"state":             "running",
	}
	_, err := store.SaveDesired(context.Background(), actionResultObservationWorkerType, actionResultObservationWorkerID, desired)
	Expect(err).NotTo(HaveOccurred())

	return sup
}

var _ = Describe("An action's result in the observation", func() {
	It("reaches the first observation that Next receives after the action", func() {
		recorder := &actionResultObservationRecorder{}
		sup := newActionResultObservationSupervisor(actionResultObservationState{recorder: recorder})

		sup.Start(context.Background())
		defer sup.Shutdown()

		Eventually(func() int { return len(recorder.recorded()) }, 3*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", 2))

		firstHistoryAfterAction := recorder.recorded()[1]
		Expect(firstHistoryAfterAction).To(ContainElement(HaveField("ActionType", actionResultObservationAction{}.Name())),
			"the first observation after the action does not hold the action's result")
	})
})
