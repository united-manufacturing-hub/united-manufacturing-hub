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

	It("stops the children without deleting them while a new worker that starts stopped lists them disabled", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		cfg.parentStopKeepsSpecs = true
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

		Expect(cfg.instanceCount("parent")).To(Equal(2), "the restart recreated the parent worker")
		Expect(cfg.deletionsOf(treeChildName)).To(BeEmpty(), "a parent's restart deleted its child")
		Expect(cfg.childSawDisabled.Load()).To(BeTrue(), "the new parent worker stopped its child")
		Expect(cfg.instanceCount(treeChildName)).To(Equal(1), "the child worker was recreated")
		Expect(treeChildOf(parent, treeChildName)).NotTo(BeNil())
	})

	It("does not delete the children while the worker that a collector reset created has not rendered", func() {
		cfg := newTreeConfig()
		cfg.parentStopKeepsSpecs = true
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parentConfig := treeRunningParentConfig()
		parentConfig.CollectorHealth = supervisor.CollectorHealthConfig{MaxRestartAttempts: 1}
		parent := newTreeRoot(treeParentType, "parent", parentConfig)
		parent.Start(context.Background())
		DeferCleanup(parent.Shutdown)

		Eventually(func() int { return cfg.instanceCount(treeChildName) }, 5*time.Second, 10*time.Millisecond).Should(Equal(1))

		cfg.parentStale.Store(true)
		Eventually(func() bool { return parent.TestIsPendingRestart(treeRootID) }, 10*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"the unresponsive collector requested a reset of the parent worker")
		// A reset worker whose observation stays stale is recreated only by the restart timeout, so the spec moves its request back.
		parent.TestSetRestartRequestedAt(treeRootID, time.Now().Add(-supervisor.DefaultGracefulRestartTimeout-time.Second))
		Eventually(func() int { return cfg.instanceCount("parent") }, 5*time.Second, 10*time.Millisecond).Should(Equal(2),
			"the unresponsive collector reset the parent worker")

		Consistently(func() []treeStop { return cfg.deletionsOf(treeChildName) }, time.Second, 10*time.Millisecond).Should(BeEmpty(),
			"a collector reset of the parent deleted its child")
	})
})
