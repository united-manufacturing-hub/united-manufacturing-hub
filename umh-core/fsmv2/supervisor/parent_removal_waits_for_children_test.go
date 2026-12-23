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
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("The removal of a deleted parent's worker", func() {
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

	newStartedParent := func(parentConfig supervisor.Config) *treeSupervisor {
		parent := newTreeRoot(treeParentType, "parent", parentConfig)
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		return parent
	}

	It("(h2) waits until the children finished their cleanup", func() {
		cfg.childCleanupTicks = 3
		parent := newStartedParent(treeTickedParentConfig(newMockTriangularStore()))

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		parent.TestMarkDeleted()
		treeTick(ctx, parent, 10)

		Expect(parent.ListWorkers()).To(BeEmpty())
		Expect(len(cfg.stopsOf(treeChildName))).To(BeNumerically(">=", cfg.childCleanupTicks),
			"the child finished its cleanup before its parent's worker was removed")
	})

	It("(h2) waits no longer than ChildShutdownTimeout for a child that does not finish its cleanup", func() {
		cfg.childCleanupTicks = 1_000_000
		parent := newStartedParent(treeTickedParentConfig(newMockTriangularStore()))

		treeTick(ctx, parent, 2)
		parent.TestMarkDeleted()
		treeTick(ctx, parent, 5)
		Expect(parent.ListWorkers()).To(HaveLen(1), "the parent's worker waits for its child")

		parent.TestSetRemovalWaitSince(treeRootID, time.Now().Add(-2*supervisor.DefaultChildShutdownTimeout))
		treeTick(ctx, parent, 2)

		Expect(parent.ListWorkers()).To(BeEmpty())
		Expect(parent.GetChildren()).To(BeEmpty())
	})

	It("waits one ChildShutdownTimeout for each level of supervisors below it", func() {
		const midName, leafName = "mid", "leaf"

		registerTreeWorkerType(cfg, treeMidType, treeKindMid)
		cfg.setSpecs([]config.ChildSpec{{Name: midName, WorkerType: treeMidType, Enabled: true}})
		cfg.midSpecs = []config.ChildSpec{{Name: leafName, WorkerType: treeChildType, Enabled: true}}
		cfg.childCleanupTicks = 1_000_000
		parent := newStartedParent(treeTickedParentConfig(newMockTriangularStore()))

		treeTick(ctx, parent, 3)
		Expect(cfg.instanceCount(leafName)).To(Equal(1))

		parent.TestMarkDeleted()
		treeTick(ctx, parent, 3)

		parent.TestSetRemovalWaitSince(treeRootID, time.Now().Add(-3*supervisor.DefaultChildShutdownTimeout/2))
		treeTick(ctx, parent, 2)
		Expect(parent.ListWorkers()).To(HaveLen(1), "two levels below allow two ChildShutdownTimeouts")

		parent.TestSetRemovalWaitSince(treeRootID, time.Now().Add(-5*supervisor.DefaultChildShutdownTimeout/2))
		treeTick(ctx, parent, 2)
		Expect(parent.ListWorkers()).To(BeEmpty())
	})

	It("does not wait once Shutdown has ended the children", func() {
		cfg.childCleanupTicks = 1_000_000
		parent := newStartedParent(treeTickedParentConfig(newMockTriangularStore()))

		treeTick(ctx, parent, 2)
		parent.TestMarkDeleted()
		parent.Shutdown()
		treeTick(ctx, parent, 2)

		Expect(parent.ListWorkers()).To(BeEmpty())
	})
})
