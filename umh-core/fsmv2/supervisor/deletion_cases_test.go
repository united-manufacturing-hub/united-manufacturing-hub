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
	"slices"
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

func treeChildSpecWithConfig(configText string) config.ChildSpec {
	spec := treeChildSpec()
	spec.UserSpec = config.UserSpec{Config: configText}

	return spec
}

func newDeletionCaseTree(cfg *treeConfig) *treeSupervisor {
	registerTreeWorkerType(cfg, treeParentType, treeKindParent)
	registerTreeWorkerType(cfg, treeChildType, treeKindChild)

	parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
	parent.TestMarkAsStarted()
	DeferCleanup(parent.Shutdown)

	return parent
}

var _ = Describe("Deletion cases", func() {
	var (
		ctx context.Context
		cfg *treeConfig
	)

	BeforeEach(func() {
		ctx = context.Background()
		cfg = newTreeConfig()
	})

	It("(j) a child left out for one tick and listed again runs again with a new worker", func() {
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})
		parent := newDeletionCaseTree(cfg)

		treeTick(ctx, parent, 2)

		cfg.setSpecs([]config.ChildSpec{})
		treeTick(ctx, parent, 1)

		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})
		treeTick(ctx, parent, 6)

		child := treeChildOf(parent, treeChildName)
		Expect(child).NotTo(BeNil())
		Expect(child.ListWorkers()).To(HaveLen(1), "a child listed again must have a running worker")
		Expect(cfg.stopsOfInstance(treeChildName, cfg.instanceCount(treeChildName))).To(BeEmpty(),
			"the child's latest worker must not see the old child's deletion")
	})

	It("(k, ENG-7850) a child added again under the same name during its cleanup runs with the new config", func() {
		cfg.setSpecs([]config.ChildSpec{treeChildSpecWithConfig("v1")})
		cfg.childCleanupTicks = 3
		parent := newDeletionCaseTree(cfg)

		treeTick(ctx, parent, 2)

		cfg.setSpecs([]config.ChildSpec{})
		treeTick(ctx, parent, 1)

		cfg.setSpecs([]config.ChildSpec{treeChildSpecWithConfig("v2")})
		treeTick(ctx, parent, 10)

		child := treeChildOf(parent, treeChildName)
		Expect(child).NotTo(BeNil())
		Expect(child.ListWorkers()).To(HaveLen(1), "the child added again must have a running worker")
		Expect(child.TestGetUserSpec().Config).To(Equal("v2"))
		Expect(cfg.instanceCount(treeChildName)).To(Equal(2), "the old child is reaped and a new one created")
		Expect(cfg.stopsOfInstance(treeChildName, 2)).To(BeEmpty(), "only the old child saw the deletion")
	})
})

// shutdownCollectingWorker records whether each desired state its CollectObservedState gets has ShutdownRequested.
type shutdownCollectingWorker struct {
	parentStopObservedWorker

	mu            sync.Mutex
	shutdownFlags []bool
}

func (w *shutdownCollectingWorker) CollectObservedState(ctx context.Context, desired fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	w.mu.Lock()
	w.shutdownFlags = append(w.shutdownFlags, desired.IsShutdownRequested())
	w.mu.Unlock()

	return w.parentStopObservedWorker.CollectObservedState(ctx, desired)
}

func (w *shutdownCollectingWorker) collectedShutdownFlags() []bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.shutdownFlags)
}

var _ = Describe("The deletion mark in the desired state a worker collects with", func() {
	It("reaches the first collection of a worker added after the mark", func() {
		const workerType = "deletionaddcollect"

		s := supervisor.NewSupervisor[fsmv2.Observation[parentStopObservedStatus], *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      supervisor.CreateTestTriangularStoreForWorkerType(workerType),
			Logger:     deps.NewNopFSMLogger(),
		})
		s.TestMarkDeleted()

		worker := &shutdownCollectingWorker{}
		identity := deps.Identity{ID: "deletion-add-collect", Name: "Deletion Add Collect", WorkerType: workerType}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		Expect(worker.collectedShutdownFlags()).To(Equal([]bool{true}), "the desired state AddWorker collected with omits the mark")
	})

	It("reaches the collector of a worker whose stored desired state lacks it", func() {
		const (
			workerType = "deletioncollector"
			workerID   = "deletion-collector"
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		s := supervisor.NewSupervisor[fsmv2.Observation[parentStopObservedStatus], *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		worker := &shutdownCollectingWorker{}
		identity := deps.Identity{ID: workerID, Name: "Deletion Collector", WorkerType: workerType}
		Expect(s.AddWorker(identity, worker)).To(Succeed())
		s.TestMarkDeleted()
		Expect(s.TestSaveDesired(context.Background(), workerType, workerID, persistence.Document{"id": workerID, supervisor.FieldShutdownRequested: false})).To(Succeed())
		s.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = s.RemoveWorkerForRestart(context.Background(), workerID)
		})

		Eventually(worker.collectedShutdownFlags, 3*time.Second, 25*time.Millisecond).Should(ContainElement(true),
			"the desired state the collector passed omits the mark")
	})
})

type configErrorDeletionWorker struct {
	countingDeriveWorker
	sawDeletion atomic.Bool
}

func (w *configErrorDeletionWorker) GetInitialState() fsmv2.State[any, any] {
	return deletionRecordingState{sawDeletion: &w.sawDeletion}
}

type deletionRecordingState struct {
	sawDeletion *atomic.Bool
}

func (s deletionRecordingState) String() string { return "recording" }

func (s deletionRecordingState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s deletionRecordingState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	if snap.Desired.IsShutdownRequested() {
		s.sawDeletion.Store(true)
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "recording"}
}

var _ = Describe("The deletion mark in the desired state a worker's state sees", func() {
	It("reaches a worker whose config fails to derive and whose stored desired state lacks it", func() {
		ctx := context.Background()
		store := newMockTriangularStore()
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
		s.TestMarkDeleted()
		Expect(s.TestSaveDesired(ctx, "test", mockIdentity().ID, persistence.Document{"id": mockIdentity().ID, supervisor.FieldShutdownRequested: false})).To(Succeed())

		Expect(s.TestTick(ctx)).To(MatchError(ContainSubstring("value is not a number")))

		Expect(worker.sawDeletion.Load()).To(BeTrue(), "the state saw a desired state without the mark")
	})
})
