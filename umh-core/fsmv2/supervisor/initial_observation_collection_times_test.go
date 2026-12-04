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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type slowInitialCollectionStatus struct {
	ID string `json:"id"`
}

type slowInitialCollectionWorker struct {
	collectionEnteredAt  time.Time
	collectionReturnedAt time.Time
}

func (w *slowInitialCollectionWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.collectionEnteredAt.IsZero() {
		w.collectionEnteredAt = time.Now()
	}

	time.Sleep(100 * time.Millisecond)

	if w.collectionReturnedAt.IsZero() {
		w.collectionReturnedAt = time.Now()
	}

	return fsmv2.NewObservation(slowInitialCollectionStatus{ID: "slow-initial"}), nil
}

func (w *slowInitialCollectionWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *slowInitialCollectionWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

var _ = Describe("The collection times of the observation a worker is added with", func() {
	It("records the start of the collection in CollectionStartedAt and its end in CollectedAt", func() {
		const workerType = "slowinitialcollection"

		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		sup := supervisor.NewSupervisor[fsmv2.Observation[slowInitialCollectionStatus], *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		worker := &slowInitialCollectionWorker{}
		identity := deps.Identity{ID: "slow-initial", Name: "slow-initial", WorkerType: workerType}
		Expect(sup.AddWorker(identity, worker)).To(Succeed())

		var saved fsmv2.Observation[slowInitialCollectionStatus]
		Expect(store.LoadObservedTyped(context.Background(), workerType, identity.ID, &saved)).To(Succeed())

		Expect(saved.CollectionStartedAt).NotTo(BeZero())
		Expect(saved.CollectionStartedAt).NotTo(BeTemporally(">", worker.collectionEnteredAt))
		Expect(saved.CollectedAt).NotTo(BeTemporally("<", worker.collectionReturnedAt))
	})
})
