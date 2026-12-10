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
})
