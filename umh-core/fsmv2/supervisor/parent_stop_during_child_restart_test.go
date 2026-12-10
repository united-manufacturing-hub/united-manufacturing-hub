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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
)

var _ = Describe("A parent stops its child while the child's worker restarts", func() {
	It("lets every child worker the restart creates see the parent's stop", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.childCleanupTicks = 3
		cfg.parentStopTicks = 6
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		cfg.restartChild.Store(true)
		treeTick(ctx, parent, 2)
		Expect(cfg.stopsOf(treeChildName)).NotTo(BeEmpty(), "the child's worker entered its stop for the restart")

		Expect(parent.TestRequestShutdown(ctx, treeRootID, "supervisor_shutdown")).To(Succeed())
		treeTick(ctx, parent, 15)

		Expect(cfg.instanceCount(treeChildName)).To(Equal(2), "the restart created a second child worker")
		Expect(cfg.instancesWithoutStop(treeChildName)).To(BeEmpty(),
			"a child worker instance ran without ever seeing the parent's stop")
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
