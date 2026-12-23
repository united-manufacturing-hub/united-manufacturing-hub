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
	"errors"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("The time of a deletion mark", func() {
	It("stays the time the mark was first set when the parent marks the child again", func() {
		child := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType: "readdnofactory",
			Store:      newMockTriangularStore(),
			Logger:     deps.NewNopFSMLogger(),
		})

		child.TestMarkDeleted()
		firstMarkedAt, _ := child.TestDeletionMarkedAt()

		time.Sleep(time.Millisecond)
		child.TestMarkDeleted()
		markedAt, marked := child.TestDeletionMarkedAt()

		Expect(marked).To(BeTrue())
		Expect(markedAt).To(Equal(firstMarkedAt), "a later mark moved the start of the re-add wait")
	})
})

var _ = Describe("(e) A parent deleting a child whose re-add is pending", func() {
	// The child's worker type has no factory, so each retry of its re-add fails without a config error.
	const childWorkerType = "readdnofactory"

	var (
		ctx    context.Context
		parent *treeSupervisor
		child  *treeSupervisor
	)

	childIdentity := deps.Identity{ID: "child1-001", Name: "child1", WorkerType: childWorkerType}

	BeforeEach(func() {
		ctx = context.Background()
		store := newMockTriangularStore()

		parent = newParentSupervisorWithSpecs(ctx, store, []config.ChildSpec{})
		child = supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType: childWorkerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})
		parent.TestLinkChild("child1", child)
	})

	It("waits up to the pending re-add wait before it drops the child", func() {
		child.TestSetPendingReAdd("child1-001", childIdentity, time.Now(), false)

		child.TestMarkAsStarted()
		defer child.Shutdown()

		Expect(parent.TestTick(ctx)).To(Succeed())
		Expect(parent.GetChildren()).To(HaveKey("child1"),
			"a child without workers but with a pending re-add gets time to re-add the worker that cleans up")

		longAgo := time.Now().Add(-2 * supervisor.DefaultPendingReAddRemovalWait)
		child.TestSetPendingReAdd("child1-001", childIdentity, longAgo, false)
		child.TestSetDeletionMarkedAt(longAgo)
		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"),
			"a re-add that keeps failing must not block the parent's removal")
	})

	It("counts the wait from when the re-add became pending, if that is later than the deletion", func() {
		child.TestSetPendingReAdd("child1-001", childIdentity, time.Now(), false)

		child.TestMarkAsStarted()
		defer child.Shutdown()

		Expect(parent.TestTick(ctx)).To(Succeed())
		child.TestSetDeletionMarkedAt(time.Now().Add(-2 * supervisor.DefaultPendingReAddRemovalWait))
		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).To(HaveKey("child1"))
	})

	It("(f) does not wait for a re-add that failed on a config error, which a deleted child never gets fixed", func() {
		child.TestSetPendingReAdd("child1-001", childIdentity, time.Now(), true)

		child.TestMarkAsStarted()
		defer child.Shutdown()

		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
	})

	It("does not wait for a child that is shut down, whose re-add is never retried", func() {
		child.TestMarkAsStarted()
		child.TestSetPendingReAdd("child1-001", childIdentity, time.Now(), false)
		child.Shutdown()

		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
	})
})

type reAddFailingWorker struct {
	signaled     atomic.Bool
	collectFails atomic.Bool
}

func (w *reAddFailingWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.collectFails.Load() {
		return nil, errors.New("collection temporarily broken")
	}

	return &supervisor.TestObservedState{ID: "test-worker", CollectedAt: time.Now()}, nil
}

func (w *reAddFailingWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *reAddFailingWorker) GetInitialState() fsmv2.State[any, any] {
	return restartOnceState{signaled: &w.signaled}
}

// reAddConfigWorker is a reAddFailingWorker whose derive fails with a config error while the user config contains "{{".
type reAddConfigWorker struct {
	reAddFailingWorker
}

func (w *reAddConfigWorker) DeriveDesiredState(spec any) (fsmv2.DesiredState, error) {
	userSpec, _ := spec.(config.UserSpec)
	if strings.Contains(userSpec.Config, "{{") {
		return nil, &config.ConfigError{Field: "config", Err: errors.New(userSpec.Config)}
	}

	return &config.DesiredState{State: "running"}, nil
}

var _ = Describe("(f) A pending re-add that failed on a config error", func() {
	newRestartingRoot := func(workerType string, worker fsmv2.Worker) *treeSupervisor {
		Expect(factory.RegisterFactoryByType(workerType,
			func(_ deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
				return worker
			})).To(Succeed())

		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:   workerType,
			Store:        createStoreForWorkerTypes(workerType),
			Logger:       deps.NewNopFSMLogger(),
			TickInterval: 20 * time.Millisecond,
		})

		identity := deps.Identity{ID: "test-worker", Name: "Test Worker", WorkerType: workerType}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		return s
	}

	retryable := func(s *treeSupervisor) bool {
		_, found := s.TestRetryableReAddSince()

		return found
	}

	It("is not retryable when the restart's own re-add fails on the config", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		worker := &restartBrokenConfigWorker{}
		s := newRestartingRoot("readdconfigrestart", worker)

		s.Start(ctx)
		defer s.Shutdown()

		Eventually(worker.deriveCalls.Load, 5*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", 2))
		s.TestUpdateUserSpec(config.UserSpec{Config: "{{ broken"})

		Eventually(func() int { return len(s.ListWorkers()) }, 5*time.Second, 10*time.Millisecond).Should(BeZero())
		Consistently(func() bool { return retryable(s) }, 200*time.Millisecond, 20*time.Millisecond).Should(BeFalse())
	})

	It("stops being retryable when a later retry fails on the config", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		worker := &reAddConfigWorker{}
		s := newRestartingRoot("readdconfigretry", worker)

		worker.collectFails.Store(true)

		s.Start(ctx)
		defer s.Shutdown()

		Eventually(func() bool { return retryable(s) }, 5*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"a re-add that failed on broken collection can still succeed")

		s.TestUpdateUserSpec(config.UserSpec{Config: "{{ broken"})

		Eventually(func() bool { return retryable(s) }, 5*time.Second, 10*time.Millisecond).Should(BeFalse())
	})
})

var _ = Describe("A removed parent and a deleted child whose re-add is pending", func() {
	const childWorkerType = "readdnofactory"

	var (
		ctx           context.Context
		parent        *treeSupervisor
		parentLogger  *recordingSentryLogger
		child         *treeSupervisor
		childIdentity deps.Identity
	)

	BeforeEach(func() {
		ctx = context.Background()
		store := newMockTriangularStore()
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		cfg.setSpecs([]config.ChildSpec{})

		parentLogger = newRecordingSentryLogger()
		parentConfig := treeTickedParentConfig(store)
		parentConfig.Logger = parentLogger
		parent = newTreeRoot(treeParentType, "parent", parentConfig)
		parent.TestMarkAsStarted()
		DeferCleanup(parent.Shutdown)

		childIdentity = deps.Identity{ID: "child1-001", Name: "child1", WorkerType: childWorkerType}
		child = supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType: childWorkerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})
		child.TestSetPendingReAdd(childIdentity.ID, childIdentity, time.Now(), false)
		child.TestMarkAsStarted()
		DeferCleanup(child.Shutdown)
		parent.TestLinkChild("child1", child)

		parent.TestMarkDeleted()
		treeTick(ctx, parent, 2)
		Expect(parent.ListWorkers()).To(HaveLen(1), "the removed parent waits for its child")
		Expect(parent.GetChildren()).To(HaveKey("child1"), "the child waits for its pending re-add")
	})

	It("keeps the child while its re-add wait is open, although the parent's wait for children is over", func() {
		parentWaitStart := time.Now().Add(-supervisor.DefaultChildShutdownTimeout - time.Second)
		parent.TestSetRemovalWaitSince(treeRootID, parentWaitStart)
		child.TestSetDeletionMarkedAt(parentWaitStart)
		child.TestSetPendingReAdd(childIdentity.ID, childIdentity, time.Now().Add(-supervisor.DefaultPendingReAddRemovalWait+time.Second), false)

		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).To(HaveKey("child1"), "the child's re-add wait has 1 s left")
		Expect(parent.ListWorkers()).To(HaveLen(1), "the parent's worker waits for the child")
	})

	It("removes the child and then the parent's worker once the child's re-add wait is over", func() {
		parentWaitStart := time.Now().Add(-supervisor.DefaultChildShutdownTimeout - time.Second)
		parent.TestSetRemovalWaitSince(treeRootID, parentWaitStart)
		child.TestSetDeletionMarkedAt(parentWaitStart)
		child.TestSetPendingReAdd(childIdentity.ID, childIdentity, time.Now().Add(-supervisor.DefaultPendingReAddRemovalWait-time.Second), false)

		treeTick(ctx, parent, 3)

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
		Expect(parent.ListWorkers()).To(BeEmpty())
		Expect(parentLogger.sentryWarnEvents()).To(ConsistOf("child_removed_with_pending_re_add"),
			"the reconciliation that reaps the child ends its re-add wait, not the parent's removal timeout")
	})
})
