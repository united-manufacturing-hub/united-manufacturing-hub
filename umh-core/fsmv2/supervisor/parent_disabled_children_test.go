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

var _ = Describe("A disabled parent that renders no children", func() {
	It("stops its children without deleting them", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		Expect(parent.SetDisabled(ctx, true)).To(Succeed())
		treeTick(ctx, parent, 5)

		Expect(cfg.parentSawDisabled.Load()).To(BeTrue(), "the parent worker saw the disable")
		Expect(cfg.stopsOf(treeChildName)).NotTo(BeEmpty(), "the child ran its stop")
		Expect(cfg.stopsOf(treeChildName)).To(HaveEach(treeStop{instance: 1, deleted: false}),
			"a disable of the parent is not a deletion of its children")
	})
})
