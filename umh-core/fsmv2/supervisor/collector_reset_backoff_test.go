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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("Resets of a worker whose collector does not recover", func() {
	const staleName = "stale"

	var (
		ctx    context.Context
		cfg    *treeConfig
		logger *recordingSentryLogger
		root   *treeSupervisor
	)

	unresponsiveErrors := func() int {
		count := 0

		for _, event := range logger.sentryErrorEvents() {
			if event == "collector_unresponsive_max_attempts" {
				count++
			}
		}

		return count
	}

	resetRequested := func() bool { return root.TestIsPendingRestart(treeRootID) }

	// A reset worker whose observation stays stale is recreated only by the restart timeout, so the specs move its request back.
	completeReset := func(instances int) {
		GinkgoHelper()
		Eventually(resetRequested, 10*time.Second, 10*time.Millisecond).Should(BeTrue())
		root.TestSetRestartRequestedAt(treeRootID, time.Now().Add(-supervisor.DefaultGracefulRestartTimeout-time.Second))
		Eventually(func() int { return cfg.instanceCount(staleName) }, 5*time.Second, 10*time.Millisecond).Should(Equal(instances))
	}

	BeforeEach(func() {
		ctx = context.Background()
		cfg = newTreeConfig()
		logger = newRecordingSentryLogger()

		registerTreeWorkerType(cfg, treeStaleType, treeKindStale)

		root = newTreeRoot(treeStaleType, staleName, supervisor.Config{
			WorkerType:              treeStaleType,
			Logger:                  logger,
			Store:                   createStoreForWorkerTypes(treeStaleType),
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 100 * time.Millisecond,
			CollectorHealth:         supervisor.CollectorHealthConfig{MaxRestartAttempts: 1},
		})
		root.Start(ctx)
		DeferCleanup(root.Shutdown)

		completeReset(2)
	})

	It("waits before the next reset instead of resetting on every collector timeout", func() {
		Consistently(resetRequested, 5*time.Second, 50*time.Millisecond).Should(BeFalse(),
			"the next reset waits for the backoff, which is longer than the 5s window")
	})

	It("sends one Sentry error per run of resets", func() {
		root.TestSetLastCollectorResetAt(time.Now().Add(-supervisor.CollectorResetBackoffMax))

		completeReset(3)
		Expect(unresponsiveErrors()).To(Equal(1), "the second reset of the run is not sent to Sentry")
		Expect(logger.sentryErrorEvents()).To(ConsistOf("collector_unresponsive_max_attempts"),
			"a run of resets sends one Sentry error, and the tick that requests a reset reports none")
	})

	It("starts a new run once the worker gets a fresh observation", func() {
		cfg.staleRecovered.Store(true)
		Eventually(root.TestCollectorResetsInRun, 5*time.Second, 10*time.Millisecond).Should(BeZero(),
			"a fresh observation ends the run")

		cfg.staleRecovered.Store(false)
		completeReset(3)
		Expect(unresponsiveErrors()).To(Equal(2), "the first reset of each run is sent to Sentry")
	})
})

var _ = Describe("The wait between resets of a worker whose collector does not recover", func() {
	It("doubles after each reset of the run, up to 5 minutes", func() {
		Expect(supervisor.TestCollectorResetWait(1)).To(Equal(time.Minute))
		Expect(supervisor.TestCollectorResetWait(2)).To(Equal(2 * time.Minute))
		Expect(supervisor.TestCollectorResetWait(3)).To(Equal(4 * time.Minute))
		Expect(supervisor.TestCollectorResetWait(4)).To(Equal(supervisor.CollectorResetBackoffMax))
		Expect(supervisor.TestCollectorResetWait(40)).To(Equal(supervisor.CollectorResetBackoffMax))
	})
})
