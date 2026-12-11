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
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type caseSupervisor = supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]

const (
	caseChildType  = "casechild"
	caseParentType = "caseparent"
	caseStaleType  = "casestale"
	caseParentID   = "parent-worker"
)

type stopSeen struct {
	instance int
	deleted  bool
}

type caseRecorder struct {
	mu        sync.Mutex
	seen      map[string][]stopSeen
	instances map[string]int
}

func newCaseRecorder() *caseRecorder {
	return &caseRecorder{seen: map[string][]stopSeen{}, instances: map[string]int{}}
}

func (r *caseRecorder) nextInstance(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.instances[name]++

	return r.instances[name]
}

func (r *caseRecorder) record(name string, instance int, deleted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.seen[name] = append(r.seen[name], stopSeen{instance: instance, deleted: deleted})
}

func (r *caseRecorder) stops(name string) []stopSeen {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]stopSeen{}, r.seen[name]...)
}

func (r *caseRecorder) sawDeletion(name string) bool {
	for _, seen := range r.stops(name) {
		if seen.deleted {
			return true
		}
	}

	return false
}

func (r *caseRecorder) instanceSawDeletion(name string, instance int) bool {
	for _, seen := range r.stops(name) {
		if seen.instance == instance && seen.deleted {
			return true
		}
	}

	return false
}

type caseConfig struct {
	recorder          *caseRecorder
	childCleanupTicks int
	parentStopTicks   int

	mu               sync.Mutex
	specs            []config.ChildSpec
	emptyFirstRender bool
	restartParent    atomic.Bool
}

func (c *caseConfig) setSpecs(specs []config.ChildSpec) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.specs = specs
}

func (c *caseConfig) currentSpecs() []config.ChildSpec {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]config.ChildSpec{}, c.specs...)
}

type caseWorker struct {
	cfg      *caseConfig
	name     string
	instance int
	stale    bool
	parent   bool
}

func (w *caseWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	collectedAt := time.Now()
	if w.stale {
		collectedAt = collectedAt.Add(-time.Hour)
	}

	return &supervisor.TestObservedState{ID: w.name, CollectedAt: collectedAt}, nil
}

func (w *caseWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *caseWorker) GetInitialState() fsmv2.State[any, any] {
	return &caseState{worker: w}
}

type caseState struct {
	worker    *caseWorker
	ticks     int
	stopTicks int
}

func (s *caseState) String() string { return "case" }

func (s *caseState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func (s *caseState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	cfg := s.worker.cfg

	if snap.Desired.IsShutdownRequested() {
		marked, deletable := snap.Desired.(fsmv2.Deletable)
		cfg.recorder.record(s.worker.name, s.worker.instance, deletable && marked.IsDeleted())
		s.stopTicks++

		cleanupTicks := cfg.childCleanupTicks
		if s.worker.parent {
			cleanupTicks = cfg.parentStopTicks
		}

		if s.stopTicks < cleanupTicks {
			return fsmv2.NextResult[any, any]{State: s, Reason: "cleaning up"}
		}

		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "cleaned up"}
	}

	if !s.worker.parent {
		return fsmv2.NextResult[any, any]{State: s, Reason: "running"}
	}

	if cfg.restartParent.CompareAndSwap(true, false) {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRestart, State: s, Reason: "restart", Children: cfg.currentSpecs()}
	}

	s.ticks++
	if s.ticks == 1 && s.worker.instance > 1 && cfg.emptyFirstRender {
		return fsmv2.NextResult[any, any]{State: s, Reason: "starting", Children: []config.ChildSpec{}}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running", Children: cfg.currentSpecs()}
}

func registerCaseWorkerType(cfg *caseConfig, workerType string, stale, parent bool) {
	Expect(factory.RegisterFactoryByType(workerType,
		func(identity deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
			return &caseWorker{
				cfg:      cfg,
				name:     identity.Name,
				instance: cfg.recorder.nextInstance(identity.Name),
				stale:    stale,
				parent:   parent,
			}
		})).To(Succeed())

	Expect(factory.RegisterSupervisorFactoryByType(workerType, func(cfg any) any {
		return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
	})).To(Succeed())
}

func newCaseWorker(workerType string, name string) fsmv2.Worker {
	worker, err := factory.NewWorkerByType(workerType, deps.Identity{Name: name}, deps.NewNopFSMLogger(), nil, nil)
	Expect(err).NotTo(HaveOccurred())

	return worker
}

func newCaseRoot(workerType string, rootConfig supervisor.Config) *caseSupervisor {
	s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](rootConfig)

	identity := deps.Identity{
		ID:            "root-worker",
		Name:          "root",
		WorkerType:    workerType,
		HierarchyPath: "root-worker(" + workerType + ")",
	}
	Expect(s.AddWorker(identity, newCaseWorker(workerType, "root"))).To(Succeed())

	return s
}

func caseChildSpec(configText string) config.ChildSpec {
	return config.ChildSpec{
		Name:       "child1",
		WorkerType: caseChildType,
		Enabled:    true,
		UserSpec:   config.UserSpec{Config: configText},
	}
}

func newCaseParent(store storage.TriangularStoreInterface) *caseSupervisor {
	return newCaseParentWithLogger(store, deps.NewNopFSMLogger())
}

func newCaseParentWithLogger(store storage.TriangularStoreInterface, logger deps.FSMLogger) *caseSupervisor {
	s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
		WorkerType:              caseParentType,
		Logger:                  logger,
		Store:                   store,
		GracefulShutdownTimeout: 100 * time.Millisecond,
	})

	identity := deps.Identity{
		ID:            caseParentID,
		Name:          "parent",
		WorkerType:    caseParentType,
		HierarchyPath: caseParentID + "(" + caseParentType + ")",
	}
	Expect(s.AddWorker(identity, newCaseWorker(caseParentType, "parent"))).To(Succeed())

	return s
}

type exitDuringParentTickStore struct {
	*mockTriangularStore
	beforeParentSnapshot atomic.Pointer[func()]
}

func (s *exitDuringParentTickStore) LoadSnapshot(ctx context.Context, workerType string, id string) (*storage.Snapshot, error) {
	if workerType == caseParentType {
		if requestExitNow := s.beforeParentSnapshot.Swap(nil); requestExitNow != nil {
			(*requestExitNow)()
		}
	}

	return s.mockTriangularStore.LoadSnapshot(ctx, workerType, id)
}

func newStartedCaseParent(ctx context.Context) *caseSupervisor {
	parent := newCaseRoot(caseParentType, supervisor.Config{
		WorkerType:              caseParentType,
		Store:                   createStoreForWorkerTypes(caseParentType, caseChildType),
		Logger:                  deps.NewNopFSMLogger(),
		TickInterval:            10 * time.Millisecond,
		GracefulShutdownTimeout: time.Second,
	})
	parent.Start(ctx)

	return parent
}

func childOf(parent *caseSupervisor, name string) *caseSupervisor {
	child, exists := parent.GetChildren()[name]
	if !exists {
		return nil
	}

	return child.(*caseSupervisor)
}

func requestExit(ctx context.Context, s *caseSupervisor, workerID string) {
	Expect(s.TestRequestShutdown(ctx, workerID, "supervisor_shutdown")).To(Succeed())
}

func requestRestart(ctx context.Context, s *caseSupervisor, workerID string) {
	s.TestSetPendingRestart(workerID)
	Expect(s.TestRequestShutdown(ctx, workerID, "restart_requested")).To(Succeed())
}

func tickTimes(ctx context.Context, s *caseSupervisor, times int) {
	for range times {
		_ = s.TestTick(ctx)
	}
}

var _ = Describe("Deletion cases", func() {
	var (
		ctx   context.Context
		store *mockTriangularStore
		cfg   *caseConfig
	)

	BeforeEach(func() {
		ctx = context.Background()
		store = newMockTriangularStore()
		cfg = &caseConfig{recorder: newCaseRecorder(), childCleanupTicks: 1, parentStopTicks: 1}

		registerCaseWorkerType(cfg, caseChildType, false, false)
		registerCaseWorkerType(cfg, caseParentType, false, true)
		registerCaseWorkerType(cfg, caseStaleType, true, false)
	})

	It("(a) a child removed from the specs sees the deletion, cleans up and is reaped", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})

		parent := newCaseParent(store)

		tickTimes(ctx, parent, 2)
		Expect(parent.GetChildren()).To(HaveKey("child1"))

		cfg.setSpecs([]config.ChildSpec{})
		tickTimes(ctx, parent, 4)

		Expect(cfg.recorder.sawDeletion("child1")).To(BeTrue())
		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
	})

	It("(h) a removed parent deletes its children", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.parentStopTicks = 2
		parent := newCaseParent(store)

		tickTimes(ctx, parent, 2)

		parent.MarkDeleted()
		tickTimes(ctx, parent, 3)

		Expect(cfg.recorder.sawDeletion("child1")).To(BeTrue())
	})

	It("(i) a parent's exit stops its children without deleting them", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.parentStopTicks = 2
		parent := newCaseParent(store)

		tickTimes(ctx, parent, 2)

		requestExit(ctx, parent, caseParentID)
		tickTimes(ctx, parent, 2)

		Expect(cfg.recorder.stops("child1")).NotTo(BeEmpty())
		Expect(cfg.recorder.sawDeletion("child1")).To(BeFalse())
	})

	It("(l) a deleted child whose parent exits during its cleanup keeps the deletion until it is removed", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 5
		parent := newCaseRoot(caseParentType, supervisor.Config{
			WorkerType:              caseParentType,
			Store:                   createStoreForWorkerTypes(caseParentType, caseChildType),
			Logger:                  deps.NewNopFSMLogger(),
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 2 * time.Second,
		})

		parent.Start(ctx)
		Eventually(func() *caseSupervisor { return childOf(parent, "child1") }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		cfg.setSpecs([]config.ChildSpec{})
		Eventually(func() bool { return cfg.recorder.sawDeletion("child1") }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		parent.Shutdown()

		stops := cfg.recorder.stops("child1")
		Expect(len(stops)).To(BeNumerically(">=", cfg.childCleanupTicks), "the child finishes its cleanup")
		Expect(stops).To(HaveEach(stopSeen{instance: 1, deleted: true}), "the exit never replaces the deletion")
	})

	It("(g) a parent's restart leaves its children running", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.parentStopTicks = 2
		parent := newCaseParent(store)

		parent.TestMarkAsStarted()
		defer parent.Shutdown()

		tickTimes(ctx, parent, 2)
		childBefore := childOf(parent, "child1")
		Expect(childBefore).NotTo(BeNil())

		cfg.restartParent.Store(true)
		tickTimes(ctx, parent, 5)

		Expect(cfg.recorder.stops("parent")).NotTo(BeEmpty(), "the parent went through its restart")
		Expect(cfg.recorder.stops("child1")).To(BeEmpty(), "no child saw a stop")
		Expect(childOf(parent, "child1")).To(BeIdenticalTo(childBefore), "the new parent worker adopted the same child")
	})

	It("(b) an exit of umh-core stops a worker without deleting it", func() {
		root := newCaseRoot(caseChildType, supervisor.Config{
			WorkerType:              caseChildType,
			Store:                   createStoreForWorkerTypes(caseChildType),
			Logger:                  deps.NewNopFSMLogger(),
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 2 * time.Second,
		})

		root.Start(ctx)
		root.Shutdown()

		Expect(cfg.recorder.stops("root")).NotTo(BeEmpty(), "the worker drains through its stop state")
		Expect(cfg.recorder.sawDeletion("root")).To(BeFalse())
	})

	It("(c) an unresponsive collector resets the worker without deleting it", func() {
		root := newCaseRoot(caseStaleType, supervisor.Config{
			WorkerType:              caseStaleType,
			Store:                   store,
			Logger:                  deps.NewNopFSMLogger(),
			CollectorHealth:         supervisor.CollectorHealthConfig{MaxRestartAttempts: 1},
			GracefulShutdownTimeout: 100 * time.Millisecond,
		})

		root.TestMarkAsStarted()
		defer root.Shutdown()

		root.TestSetRestartCount(1)
		Expect(root.TestTick(ctx)).To(Succeed())
		Expect(root.TestIsPendingRestart("root-worker")).To(BeTrue())

		Expect(root.TestTick(ctx)).To(Succeed())
		Expect(cfg.recorder.stops("root")).To(BeEmpty(), "a worker whose observation is stale is paused, also while it stops")
		Expect(root.TestIsPendingRestart("root-worker")).To(BeTrue())

		root.TestSetRestartRequestedAt("root-worker", time.Now().Add(-time.Hour))
		Expect(root.TestTick(ctx)).To(Succeed())

		Expect(root.TestIsPendingRestart("root-worker")).To(BeFalse(), "the restart timeout recreates the worker")
		Expect(root.ListWorkers()).To(HaveLen(1), "the worker is reset, not removed")
		Expect(cfg.recorder.sawDeletion("root")).To(BeFalse())

		stop, deleted := storedStopFlags(ctx, store, caseStaleType, "root-worker")
		Expect(stop).To(BeFalse(), "the new worker starts without a stop request")
		Expect(deleted).To(BeFalse())
	})

	It("(j) a child left out for one tick and listed again runs again with a new worker", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})

		parent := newCaseParent(store)

		tickTimes(ctx, parent, 2)

		cfg.setSpecs([]config.ChildSpec{})
		tickTimes(ctx, parent, 1)

		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		tickTimes(ctx, parent, 6)

		child := childOf(parent, "child1")
		Expect(child).NotTo(BeNil())
		Expect(child.ListWorkers()).To(HaveLen(1), "a child listed again must have a running worker")

		stop, deleted := storedStopFlags(ctx, store, caseChildType, "child1-001")
		Expect(stop).To(BeFalse())
		Expect(deleted).To(BeFalse())
	})

	It("(k, ENG-7850) a child added again under the same name during its cleanup runs with the new config", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 3
		parent := newCaseParent(store)

		tickTimes(ctx, parent, 2)

		cfg.setSpecs([]config.ChildSpec{})
		tickTimes(ctx, parent, 1)

		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v2")})
		tickTimes(ctx, parent, 10)

		child := childOf(parent, "child1")
		Expect(child).NotTo(BeNil())
		Expect(child.ListWorkers()).To(HaveLen(1), "the child added again must have a running worker")
		Expect(child.TestGetUserSpec().Config).To(Equal("v2"))
		Expect(cfg.recorder.stops("child1")).To(HaveEach(stopSeen{instance: 1, deleted: true}),
			"only the old child saw the deletion")

		stop, deleted := storedStopFlags(ctx, store, caseChildType, "child1-001")
		Expect(stop).To(BeFalse())
		Expect(deleted).To(BeFalse())
	})

	It("(h2) a removed parent that signals removal on its first stop tick is removed after its children finished their cleanup", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 3

		parent := newStartedCaseParent(ctx)
		defer parent.Shutdown()

		Eventually(func() *caseSupervisor { return childOf(parent, "child1") }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		parent.MarkDeleted()

		Eventually(parent.ListWorkers, 2*time.Second, 10*time.Millisecond).Should(BeEmpty())

		stops := cfg.recorder.stops("child1")
		Expect(len(stops)).To(BeNumerically(">=", cfg.childCleanupTicks), "the child finished its cleanup before its parent was removed")
		Expect(stops).To(HaveEach(stopSeen{instance: 1, deleted: true}))
	})

	It("(h2) a removed parent whose child does not finish its cleanup in time shuts the child down and is removed", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 1_000_000

		parent := newStartedCaseParent(ctx)
		defer parent.Shutdown()

		Eventually(func() *caseSupervisor { return childOf(parent, "child1") }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		parent.MarkDeleted()
		Eventually(func() bool { return cfg.recorder.sawDeletion("child1") }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())
		Consistently(parent.ListWorkers, 200*time.Millisecond, 10*time.Millisecond).Should(HaveLen(1), "the parent waits for its child")

		parent.TestSetRemovalWaitSince("root-worker", time.Now().Add(-2*supervisor.DefaultChildShutdownTimeout))

		Eventually(parent.ListWorkers, 5*time.Second, 10*time.Millisecond).Should(BeEmpty())
		Expect(parent.GetChildren()).To(BeEmpty())
	})

	It("(i2) a parent that signals removal on its first stop tick of an exit is removed after its children ran their stop", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 3

		parent := newStartedCaseParent(ctx)
		defer parent.Shutdown()

		Eventually(func() *caseSupervisor { return childOf(parent, "child1") }, 2*time.Second, 10*time.Millisecond).ShouldNot(BeNil())

		requestExit(ctx, parent, "root-worker")

		Eventually(parent.ListWorkers, 2*time.Second, 10*time.Millisecond).Should(BeEmpty())

		stops := cfg.recorder.stops("child1")
		Expect(len(stops)).To(BeNumerically(">=", cfg.childCleanupTicks), "the child ran its stop before its parent was removed")
		Expect(stops).To(HaveEach(stopSeen{instance: 1, deleted: false}))
	})

	It("(i3) an exit requested while the parent's tick runs stops its children without deleting them", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.childCleanupTicks = 3
		exitStore := &exitDuringParentTickStore{mockTriangularStore: store}
		parent := newCaseParent(exitStore)

		parent.TestMarkAsStarted()
		defer parent.Shutdown()

		tickTimes(ctx, parent, 2)
		Expect(childOf(parent, "child1")).NotTo(BeNil())

		requestExitNow := func() { requestExit(ctx, parent, caseParentID) }
		exitStore.beforeParentSnapshot.Store(&requestExitNow)
		tickTimes(ctx, parent, 6)

		stops := cfg.recorder.stops("child1")
		Expect(stops).NotTo(BeEmpty(), "the child ran its stop")
		Expect(stops).To(HaveEach(stopSeen{instance: 1, deleted: false}))
	})

	It("(g2, ENG-7885) a parent whose new worker renders no children on its first tick deletes them", func() {
		cfg.setSpecs([]config.ChildSpec{caseChildSpec("v1")})
		cfg.emptyFirstRender = true
		parent := newCaseParent(store)

		parent.TestMarkAsStarted()
		defer parent.Shutdown()

		tickTimes(ctx, parent, 2)

		cfg.restartParent.Store(true)
		tickTimes(ctx, parent, 6)

		Expect(cfg.recorder.sawDeletion("child1")).To(BeTrue(),
			"the restart's stop leaves the child alone, but the new worker's first render deletes it")
	})

	It("(d) a deletion during a restart reaches the worker the reset creates", func() {
		root := newCaseRoot(caseChildType, supervisor.Config{
			WorkerType:              caseChildType,
			Store:                   store,
			Logger:                  deps.NewNopFSMLogger(),
			GracefulShutdownTimeout: 100 * time.Millisecond,
		})

		root.TestMarkAsStarted()
		defer root.Shutdown()

		requestRestart(ctx, root, "root-worker")
		root.MarkDeleted()

		Expect(root.TestTick(ctx)).To(Succeed())
		Expect(root.ListWorkers()).To(HaveLen(1), "the restart recreates the worker")

		tickTimes(ctx, root, 2)

		Expect(cfg.recorder.instanceSawDeletion("root", 2)).To(BeTrue(), "the recreated worker must see the deletion")
		Expect(root.ListWorkers()).To(BeEmpty(), "the recreated worker cleans up and is removed")
	})
})

type reAddFailingWorker struct {
	signaled        atomic.Bool
	collectFails    atomic.Bool
	collectsSucceed atomic.Int64
}

func (w *reAddFailingWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.collectFails.Load() {
		return nil, errors.New("collection temporarily broken")
	}

	w.collectsSucceed.Add(1)

	return &supervisor.TestObservedState{ID: "test-worker", CollectedAt: time.Now()}, nil
}

func (w *reAddFailingWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *reAddFailingWorker) GetInitialState() fsmv2.State[any, any] {
	return restartOnceState{signaled: &w.signaled}
}

var _ = Describe("(e) A deletion while a restart's re-add is pending", func() {
	const workerType = "readdfailing"

	It("reaches the re-added worker, which then removes itself", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		worker := &reAddFailingWorker{}

		Expect(factory.RegisterFactoryByType(workerType,
			func(_ deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
				return worker
			})).To(Succeed())

		Expect(factory.RegisterSupervisorFactoryByType(workerType, func(cfg any) any {
			return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
		})).To(Succeed())

		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:              workerType,
			Store:                   createStoreForWorkerTypes(workerType),
			Logger:                  deps.NewNopFSMLogger(),
			TickInterval:            20 * time.Millisecond,
			GracefulShutdownTimeout: 500 * time.Millisecond,
		})

		identity := deps.Identity{ID: "test-worker", Name: "Test Worker", WorkerType: workerType}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		worker.collectFails.Store(true)

		s.Start(ctx)
		defer s.Shutdown()

		Eventually(func() int { return len(s.ListWorkers()) }, 5*time.Second, 10*time.Millisecond).Should(BeZero(),
			"the restart removes the worker and its re-add fails while collection is broken")

		s.MarkDeleted()

		collectsBeforeReAdd := worker.collectsSucceed.Load()
		worker.collectFails.Store(false)

		Eventually(worker.collectsSucceed.Load, 5*time.Second, 10*time.Millisecond).Should(BeNumerically(">", collectsBeforeReAdd),
			"the pending re-add succeeds once collection works again")

		Eventually(func() int { return len(s.ListWorkers()) }, 5*time.Second, 10*time.Millisecond).Should(BeZero(),
			"the re-added worker must start with the deletion and remove itself, not keep running")
		Consistently(func() int { return len(s.ListWorkers()) }, 200*time.Millisecond, 20*time.Millisecond).Should(BeZero())
	})
})

var _ = Describe("(e) A parent deleting a child whose re-add is pending", func() {
	// The child's worker type has no factory, so each retry of its re-add fails without a config error.
	const childWorkerType = "readdnofactory"

	var (
		ctx    context.Context
		parent *caseSupervisor
		child  *caseSupervisor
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
		child.TestSetPendingReAdd("child1-001", childIdentity, time.Now(), false)

		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
	})
})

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
	newRestartingRoot := func(workerType string, worker fsmv2.Worker) *caseSupervisor {
		Expect(factory.RegisterFactoryByType(workerType,
			func(_ deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
				return worker
			})).To(Succeed())

		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:              workerType,
			Store:                   createStoreForWorkerTypes(workerType),
			Logger:                  deps.NewNopFSMLogger(),
			TickInterval:            20 * time.Millisecond,
			GracefulShutdownTimeout: 500 * time.Millisecond,
		})

		identity := deps.Identity{ID: "test-worker", Name: "Test Worker", WorkerType: workerType}
		Expect(s.AddWorker(identity, worker)).To(Succeed())

		return s
	}

	retryable := func(s *caseSupervisor) bool {
		_, found := s.RetryableReAddSince()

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
		parent        *caseSupervisor
		parentLogger  *recordingSentryLogger
		child         *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]
		childIdentity deps.Identity
	)

	BeforeEach(func() {
		ctx = context.Background()
		store := newMockTriangularStore()
		cfg := &caseConfig{recorder: newCaseRecorder(), childCleanupTicks: 1, parentStopTicks: 1}
		registerCaseWorkerType(cfg, caseParentType, false, true)
		cfg.setSpecs([]config.ChildSpec{})

		parentLogger = newRecordingSentryLogger()
		parent = newCaseParentWithLogger(store, parentLogger)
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

		parent.MarkDeleted()
		tickTimes(ctx, parent, 2)
		Expect(parent.ListWorkers()).To(HaveLen(1), "the removed parent waits for its child")
		Expect(parent.GetChildren()).To(HaveKey("child1"), "the child waits for its pending re-add")
	})

	It("keeps the child while its re-add wait is open, although the parent's wait for children is over", func() {
		parentWaitStart := time.Now().Add(-supervisor.DefaultChildShutdownTimeout - time.Second)
		parent.TestSetRemovalWaitSince(caseParentID, parentWaitStart)
		child.TestSetDeletionMarkedAt(parentWaitStart)
		child.TestSetPendingReAdd(childIdentity.ID, childIdentity, time.Now().Add(-supervisor.DefaultPendingReAddRemovalWait+time.Second), false)

		Expect(parent.TestTick(ctx)).To(Succeed())

		Expect(parent.GetChildren()).To(HaveKey("child1"), "the child's re-add wait has 1 s left")
		Expect(parent.ListWorkers()).To(HaveLen(1), "the parent's worker waits for the child")
	})

	It("removes the child and then the parent's worker once the child's re-add wait is over", func() {
		parentWaitStart := time.Now().Add(-supervisor.DefaultChildShutdownTimeout - time.Second)
		parent.TestSetRemovalWaitSince(caseParentID, parentWaitStart)
		child.TestSetDeletionMarkedAt(parentWaitStart)
		child.TestSetPendingReAdd(childIdentity.ID, childIdentity, time.Now().Add(-supervisor.DefaultPendingReAddRemovalWait-time.Second), false)

		tickTimes(ctx, parent, 3)

		Expect(parent.GetChildren()).NotTo(HaveKey("child1"))
		Expect(parent.ListWorkers()).To(BeEmpty())
		Expect(parentLogger.sentryWarnEvents()).To(ConsistOf("child_removed_with_pending_re_add"),
			"the reconciliation that reaps the child ends its re-add wait, not the parent's removal timeout")
	})
})
