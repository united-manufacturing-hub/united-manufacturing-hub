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
