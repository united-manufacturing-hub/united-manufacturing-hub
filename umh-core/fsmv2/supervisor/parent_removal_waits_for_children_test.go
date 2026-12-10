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

var _ = Describe("The removal of a parent worker waits for its children", func() {
	var (
		ctx context.Context
		cfg *treeConfig
	)

	BeforeEach(func() {
		ctx = context.Background()
		cfg = newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})
	})

	It("does not wait during Shutdown for a child stuck in its stop state", func() {
		cfg.childCleanupTicks = 1_000_000

		parent := newTreeRoot(treeParentType, "parent", treeRunningParentConfig())
		parent.Start(ctx)

		Eventually(func() *treeSupervisor { return treeChildOf(parent, treeChildName) }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		parent.Shutdown()

		Expect(cfg.stopsOf("parent")).NotTo(BeEmpty(), "the parent's worker ran its stop")
		Expect(parent.ListWorkers()).To(BeEmpty(), "the parent's worker is removed during Shutdown")
	})

	It("waits no longer than the configured ChildShutdownTimeout", func() {
		cfg.childCleanupTicks = 1_000_000

		parentConfig := treeRunningParentConfig()
		parentConfig.ChildShutdownTimeout = 300 * time.Millisecond

		parent := newTreeRoot(treeParentType, "parent", parentConfig)
		parent.Start(ctx)
		DeferCleanup(parent.Shutdown)

		Eventually(func() *treeSupervisor { return treeChildOf(parent, treeChildName) }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		Expect(parent.TestRequestShutdown(ctx, treeRootID, "supervisor_shutdown")).To(Succeed())

		Eventually(parent.ListWorkers, 3*time.Second, 10*time.Millisecond).Should(BeEmpty(),
			"the parent's worker is removed within 3s although its child never finishes its stop")
	})

	It("waits for a grandchild whose cleanup outlasts one ChildShutdownTimeout but not the child's own wait", func() {
		const midName, leafName = "mid", "leaf"

		registerTreeWorkerType(cfg, treeMidType, treeKindMid)
		cfg.setSpecs([]config.ChildSpec{{Name: midName, WorkerType: treeMidType, Enabled: true}})
		cfg.midSpecs = []config.ChildSpec{{Name: leafName, WorkerType: treeChildType, Enabled: true}}
		cfg.midStopTicks = 50
		cfg.childCleanupTicks = 120

		parent := newTreeRoot(treeParentType, "parent", supervisor.Config{
			WorkerType:              treeParentType,
			Logger:                  deps.NewNopFSMLogger(),
			Store:                   createStoreForWorkerTypes(treeParentType, treeMidType, treeChildType),
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 50 * time.Millisecond,
			ChildShutdownTimeout:    time.Second,
		})
		parent.Start(ctx)
		DeferCleanup(parent.Shutdown)

		Eventually(func() int { return cfg.instanceCount(leafName) }, 2*time.Second, 10*time.Millisecond).Should(Equal(1))

		Expect(parent.TestRequestShutdown(ctx, treeRootID, "supervisor_shutdown")).To(Succeed())

		Eventually(parent.ListWorkers, 5*time.Second, 10*time.Millisecond).Should(BeEmpty())
		Expect(cfg.cleanedUpCount(leafName)).To(Equal(1),
			"the grandchild's cleanup was cut short by the wait of the parent two levels up")
	})
})
