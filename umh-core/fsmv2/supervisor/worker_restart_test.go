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

var _ = Describe("A worker that signals a restart", func() {
	It("is replaced at once by a new worker without running its stop states", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.parentStopTicks = 5
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{})

		store := newMockTriangularStore()
		parent := newTreeRoot(treeParentType, "parent", treeTickedParentConfig(store))
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		treeTick(ctx, parent, 1)
		cfg.restartParent.Store(true)
		treeTick(ctx, parent, 1)

		Expect(cfg.instanceCount("parent")).To(Equal(2), "the restart signal created a new worker in the same tick")

		treeTick(ctx, parent, 3)

		Expect(cfg.stopsOf("parent")).To(BeEmpty(), "a worker ran its stop for the restart")
		Expect(parent.ListWorkers()).To(ConsistOf(treeRootID))

		var desired mockDesiredState
		Expect(store.LoadDesiredTyped(ctx, treeParentType, treeRootID, &desired)).To(Succeed())
		Expect(desired.ShutdownRequested).To(BeFalse(), "the restart set ShutdownRequested")
	})
})
