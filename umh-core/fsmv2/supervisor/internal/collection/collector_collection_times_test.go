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

package collection_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
)

const slowCollectionDuration = 100 * time.Millisecond

type slowCollectionWorker struct {
	collectionEnteredAt  time.Time
	collectionReturnedAt time.Time
}

func (w *slowCollectionWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	w.collectionEnteredAt = time.Now()

	time.Sleep(slowCollectionDuration)

	w.collectionReturnedAt = time.Now()

	return testWrappingObservedState{}, nil
}

func (w *slowCollectionWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{}, nil
}

func (w *slowCollectionWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

var _ = Describe("The collection times of a collected observation", func() {
	It("records the start of the collection in CollectionStartedAt and its end in CollectedAt", func() {
		identity := wrappingTestIdentity("collection-times")
		worker := &slowCollectionWorker{}
		collector, store := newWrappingCollector(worker, identity, deps.NewNopFSMLogger(), func(*collection.CollectorConfig[testWrappingObservedState]) {})

		runSyncTick(context.Background(), collector)

		var saved testWrappingObservedState
		Expect(store.LoadObservedTyped(context.Background(), "testwrapping", identity.ID, &saved)).To(Succeed())

		Expect(saved.CollectionStartedAt).NotTo(BeZero())
		Expect(saved.CollectionStartedAt).NotTo(BeTemporally(">", worker.collectionEnteredAt))
		Expect(saved.CollectedAt).NotTo(BeTemporally("<", worker.collectionReturnedAt))
	})
})
