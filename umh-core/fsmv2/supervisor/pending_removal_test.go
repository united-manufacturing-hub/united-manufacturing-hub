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
	"go.uber.org/zap/zapcore"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("PendingRemoval of a child listed again", func() {
	var (
		ctx         context.Context
		parentSuper *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]
		mockStore   *mockTriangularStore
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockStore = newMockTriangularStore()
	})

	It("logs at Info that a child listed again waits for the removal of its old worker", func() {
		cfg := newTreeConfig()
		cfg.childCleanupTicks = 5
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		logs, logger := createObservedLogger()
		parentConfig := treeTickedParentConfig(newMockTriangularStore())
		parentConfig.Logger = logger

		parent := newTreeRoot(treeParentType, "parent", parentConfig)
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		cfg.setSpecs([]config.ChildSpec{})
		treeTick(ctx, parent, 1)
		Expect(parent.TestIsPendingRemoval(treeChildName)).To(BeTrue())

		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})
		treeTick(ctx, parent, 1)

		waits := filterLogs(logs, "child_relisted_waits_for_removal")
		Expect(waits).NotTo(BeEmpty(), "the wait is not logged")
		Expect(waits[0].Level).To(Equal(zapcore.InfoLevel))
	})

	Describe("when child with pendingRemoval flag re-appears in specs", func() {
		It("keeps the pending removal when the child appears in the specs again", func() {
			// Create a worker that starts with one child
			childSpecs := []config.ChildSpec{
				{
					Name:       "child1",
					WorkerType: "child",
					UserSpec:   config.UserSpec{Config: "child-config"},
				},
			}

			worker := &hierarchicalWorker{
				id:     "parent",
				logger: newTickLogger(),
				observed: &mockObservedState{
					ID:          "parent-worker",
					CollectedAt: time.Now(),
					Desired:     &mockDesiredState{},
				},
				childrenSpecs: childSpecs,
			}

			parentSuper = supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
				WorkerType: "parent",
				Logger:     deps.NewNopFSMLogger(),
				Store:      mockStore,
			})

			identity := deps.Identity{
				ID:         "parent-worker",
				Name:       "Parent Worker",
				WorkerType: "parent",
			}
			err := parentSuper.AddWorker(identity, worker)
			Expect(err).NotTo(HaveOccurred())

			parentSuper.TestUpdateUserSpec(config.UserSpec{Config: "parent-config"})

			desiredDoc := persistence.Document{
				"id":                identity.ID,
				"ShutdownRequested": false,
			}
			_, err = mockStore.SaveDesired(ctx, "parent", identity.ID, desiredDoc)
			Expect(err).NotTo(HaveOccurred())

			mockStore.Observed["parent"] = map[string]interface{}{
				"parent-worker": persistence.Document{
					"id":          "parent-worker",
					"collectedAt": time.Now(),
				},
			}

			mockStore.Observed["child"] = map[string]interface{}{
				"child-worker": persistence.Document{
					"id":          "child-worker",
					"collectedAt": time.Now(),
				},
			}

			// Tick 1: Create the child
			err = parentSuper.TestTick(ctx)
			Expect(err).NotTo(HaveOccurred())

			// Verify child was created
			children := parentSuper.GetChildren()
			Expect(children).To(HaveKey("child1"))

			// Manually set pendingRemoval flag to simulate a child that was marked for removal
			// (this happens when a child disappears from specs but hasn't finished shutdown yet)
			parentSuper.TestSetPendingRemovalFlag("child1", true)

			// Verify pendingRemoval flag is set
			Expect(parentSuper.TestIsPendingRemoval("child1")).To(BeTrue(),
				"pendingRemoval should be set after manual flag set")

			// The child is in the specs again; it keeps its pending removal until the old child is gone.
			err = parentSuper.TestTick(ctx)
			Expect(err).NotTo(HaveOccurred())

			children = parentSuper.GetChildren()
			Expect(children).To(HaveKey("child1"), "the old child stays while its worker runs")
			Expect(parentSuper.TestIsPendingRemoval("child1")).To(BeTrue(),
				"a name listed again does not cancel the removal of the child that holds it")
		})
	})
})
