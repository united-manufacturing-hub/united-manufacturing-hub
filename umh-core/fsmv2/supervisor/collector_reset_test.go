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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("A worker whose collector does not recover", func() {
	It("is reset to a new worker without its stop states and without a deletion", func() {
		ctx := context.Background()
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeStaleType, treeKindStale)

		store := newMockTriangularStore()
		root := newTreeRoot(treeStaleType, "stale", supervisor.Config{
			WorkerType:      treeStaleType,
			Store:           store,
			Logger:          deps.NewNopFSMLogger(),
			CollectorHealth: supervisor.CollectorHealthConfig{MaxRestartAttempts: 1},
		})
		root.TestMarkAsStarted()
		DeferCleanup(root.Shutdown)

		root.TestSetRestartCount(1)
		Expect(root.TestTick(ctx)).To(Succeed(), "a reset is not a tick error, so it does not reach Sentry")

		Expect(cfg.instanceCount("stale")).To(Equal(2), "the reset created a new worker")
		Expect(cfg.stopsOf("stale")).To(BeEmpty(), "a worker ran its stop for the reset")
		Expect(root.ListWorkers()).To(ConsistOf(treeRootID))

		var desired mockDesiredState
		Expect(store.LoadDesiredTyped(ctx, treeStaleType, treeRootID, &desired)).To(Succeed())
		Expect(desired.ShutdownRequested).To(BeFalse(), "the reset set ShutdownRequested")
	})
})
