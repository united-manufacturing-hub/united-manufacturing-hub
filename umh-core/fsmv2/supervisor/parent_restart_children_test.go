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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("A parent worker that a restart created", func() {
	It("(g) leaves the children unchanged while it has not rendered them", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		childBefore := treeChildOf(parent, treeChildName)
		Expect(childBefore).NotTo(BeNil())

		cfg.parentStale.Store(true)
		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 5)

		Expect(cfg.instanceCount("parent")).To(Equal(2), "the restart created a second parent worker")
		Expect(treeChildOf(parent, treeChildName)).To(BeIdenticalTo(childBefore),
			"the children stay while the new parent worker's stale observation keeps it from rendering")
		Expect(cfg.stopsOf(treeChildName)).To(BeEmpty(), "the child was deleted before the new parent worker rendered")
	})

	It("stops the children without deleting them while it starts stopped and lists them disabled", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.parentStoppedTicks = 3
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 5)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())
		cfg.childSawDisabled.Store(false)

		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 20)

		Expect(cfg.instanceCount("parent")).To(Equal(2), "the restart created a second parent worker")
		Expect(cfg.childSawDisabled.Load()).To(BeTrue(), "the new parent worker stopped its child")
		Expect(cfg.stopsOf(treeChildName)).To(BeEmpty(), "the child was deleted")
		Expect(cfg.instanceCount(treeChildName)).To(Equal(1), "the child worker was replaced")
	})

	It("(g2, ENG-7885) deletes the children when its first render lists none", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.emptyFirstRender = true
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 6)

		Expect(cfg.stopsOf(treeChildName)).NotTo(BeEmpty(),
			"an empty first render is a render, so the new parent worker deletes the child")
	})
})

var _ = Describe("A parent worker that a collector reset created", func() {
	It("leaves the children unchanged until its first Next, although its desired state lists only some of them", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)

		listedChild := treeChildSpec()
		renderedOnlyChild := treeChildSpec()
		renderedOnlyChild.Name = "rendered-only"
		laterRenderedChild := treeChildSpec()
		laterRenderedChild.Name = "rendered-later"

		cfg.parentDesiredSpecs = []config.ChildSpec{listedChild}
		cfg.setSpecs([]config.ChildSpec{listedChild, renderedOnlyChild})

		parent := newTreeRoot(treeParentType, "parent", supervisor.Config{
			WorkerType:      treeParentType,
			Store:           newMockTriangularStore(),
			Logger:          deps.NewNopFSMLogger(),
			CollectorHealth: supervisor.CollectorHealthConfig{MaxRestartAttempts: 1},
		})
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, renderedOnlyChild.Name)).NotTo(BeNil())

		cfg.parentStale.Store(true)
		parent.TestSetRestartCount(1)
		Eventually(func() int {
			treeTick(ctx, parent, 1)

			return cfg.instanceCount("parent")
		}, 5*time.Second, 20*time.Millisecond).Should(Equal(2), "the collector reset created a second parent worker")

		treeTick(ctx, parent, 3)
		Expect(cfg.stopsOf(renderedOnlyChild.Name)).To(BeEmpty(),
			"a child that only the rendered list holds was deleted before the new parent worker ran Next")
		Expect(cfg.stopsOf(listedChild.Name)).To(BeEmpty())

		cfg.setSpecs([]config.ChildSpec{listedChild, renderedOnlyChild, laterRenderedChild})
		cfg.parentStale.Store(false)
		Eventually(func() bool {
			treeTick(ctx, parent, 1)

			return treeChildOf(parent, laterRenderedChild.Name) != nil
		}, 5*time.Second, 20*time.Millisecond).Should(BeTrue(), "after its first Next the new parent worker's rendered list applies")

		Expect(cfg.stopsOf(renderedOnlyChild.Name)).To(BeEmpty())
		Expect(cfg.stopsOf(listedChild.Name)).To(BeEmpty())
	})
})
