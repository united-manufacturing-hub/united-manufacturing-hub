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

var _ = Describe("A parent worker restarts", func() {
	It("finishes a restart whose stop waits for its children to be gone", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.parentWaitsForChildren = true
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(newMockTriangularStore()))
		cfg.parentChildCount = func() int { return len(parent.GetChildren()) }

		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 2)
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())

		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 20)

		Expect(cfg.stopsOf("parent")).NotTo(BeEmpty(), "the parent entered its stop for the restart")
		Expect(cfg.instanceCount("parent")).To(Equal(2),
			"within 20 ticks the restart recreates the parent worker, without the 30s graceful-restart timeout")
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil(), "the new parent worker has its child again")
	})
})
