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

var _ = Describe("A parent stops its child while the child's worker restarts", func() {
	Context("when the parent stops before the restart ends", func() {
		var (
			cfg    *treeConfig
			parent *treeSupervisor
		)

		BeforeEach(func() {
			ctx := context.Background()
			cfg = newTreeConfig()
			cfg.childCleanupTicks = 3
			cfg.parentStopTicks = 6
			registerTreeWorkerType(cfg, treeParentType, treeKindParent)
			registerTreeWorkerType(cfg, treeChildType, treeKindChild)
			cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

			parent = newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
			parent.TestMarkAsStarted()
			DeferCleanup(parent.Shutdown)

			treeTick(ctx, parent, 2)
			Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

			cfg.restartChild.Store(true)
			treeTick(ctx, parent, 2)
			Expect(cfg.stopsOf(treeChildName)).NotTo(BeEmpty(), "the child's worker entered its stop for the restart")

			Expect(parent.TestRequestShutdown(ctx, treeRootID, "supervisor_shutdown")).To(Succeed())
			treeTick(ctx, parent, 15)
		})

		It("lets every child worker the restart creates see the parent's stop", func() {
			Expect(cfg.instanceCount(treeChildName)).To(Equal(2), "the restart created a second child worker")
			Expect(cfg.instancesWithoutStop(treeChildName)).To(BeEmpty(),
				"a child worker instance ran without ever seeing the parent's stop")
		})

		It("removes the parent's worker without waiting for the child shutdown timeout", func() {
			Expect(parent.ListWorkers()).To(BeEmpty(), "15 ticks after the exit the parent's worker is removed")
		})
	})

	It("runs the child again when the parent lists it again before the child's restart ends", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.childCleanupTicks = 3
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		cfg.restartChild.Store(true)
		treeTick(ctx, parent, 1)

		cfg.setSpecs([]config.ChildSpec{})
		treeTick(ctx, parent, 1)
		Expect(parent.TestIsPendingRemoval(treeChildName)).To(BeTrue(), "the parent asked the child to stop")

		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})
		treeTick(ctx, parent, 15)

		latest := cfg.instanceCount(treeChildName)
		Expect(latest).To(BeNumerically(">=", 2), "the restart created another child worker")
		Expect(cfg.stopsOfInstance(treeChildName, latest)).To(BeEmpty(),
			"the latest child worker stopped although the parent lists the child again")
		Expect(treeChildOf(parent, treeChildName).ListWorkers()).To(HaveLen(1))
	})
})

var _ = Describe("A supervisor whose parent stops it while its worker restarts", func() {
	It("stops the children while the new worker stops on a config error", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.parentStopTicks = 3
		cfg.parentStopKeepsSpecs = true
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(cfg.instanceCount(treeChildName)).To(Equal(1))

		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 1)
		Expect(parent.RequestShutdown(ctx, "removed_from_specs")).To(Succeed())

		for range 10 {
			if cfg.instanceCount("parent") == 2 {
				break
			}

			treeTick(ctx, parent, 1)
		}

		Expect(cfg.instanceCount("parent")).To(Equal(2), "the restart created a second parent worker")

		parent.TestUpdateUserSpec(config.UserSpec{Config: "{{ broken"})
		treeTick(ctx, parent, 10)

		Expect(cfg.stopsOfInstance("parent", 2)).NotTo(BeEmpty(), "the second parent worker saw the parent's stop")
		Expect(cfg.instancesWithoutStop(treeChildName)).To(BeEmpty(),
			"a child worker ran on without a stop while the parent's worker stopped on a config error")
	})
})

type parentStopObservedStatus struct {
	ID string `json:"id"`
}

type parentStopObservedWorker struct{}

func (w *parentStopObservedWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return fsmv2.NewObservation(parentStopObservedStatus{ID: "parent-stop-observed"}), nil
}

func (w *parentStopObservedWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *parentStopObservedWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

var _ = Describe("The observation of a worker whose parent stopped its supervisor", func() {
	It("carries the parent's stop although the stored desired state lacks it", func() {
		const (
			workerType = "parentstopobserved"
			workerID   = "parent-stop-observed"
		)

		fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

		ctx := context.Background()
		store := supervisor.CreateTestTriangularStoreForWorkerType(workerType)
		sup := supervisor.NewSupervisor[fsmv2.Observation[parentStopObservedStatus], *config.DesiredState](supervisor.Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		Expect(sup.RequestShutdown(ctx, "removed_from_specs")).To(Succeed())

		identity := deps.Identity{ID: workerID, Name: "Parent Stop Observed", WorkerType: workerType}
		Expect(sup.AddWorker(identity, &parentStopObservedWorker{})).To(Succeed())
		sup.TestMarkAsStarted()
		DeferCleanup(func() {
			_ = sup.RemoveWorkerForRestart(context.Background(), workerID)
		})

		var stored config.DesiredState
		Expect(store.LoadDesiredTyped(ctx, workerType, workerID, &stored)).To(Succeed())
		Expect(stored.IsShutdownRequested()).To(BeFalse(), "the worker was added after the parent's stop")

		addedAt := time.Now()

		Eventually(func(g Gomega) {
			var observed fsmv2.Observation[parentStopObservedStatus]
			g.Expect(store.LoadObservedTyped(ctx, workerType, workerID, &observed)).To(Succeed())
			g.Expect(observed.CollectedAt).To(BeTemporally(">", addedAt))
			g.Expect(observed.ShutdownRequested).To(BeTrue(), "the observation omits the parent's stop")
		}, 3*time.Second, 25*time.Millisecond).Should(Succeed())
	})
})
