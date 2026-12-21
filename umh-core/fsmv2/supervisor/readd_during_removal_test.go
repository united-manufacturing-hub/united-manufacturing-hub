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
	"fmt"
	"slices"
	"sync"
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

// removalLog records, in order, when each child worker instance first runs
// and when it finishes its removal.
type removalLog struct {
	mu     sync.Mutex
	events []string
}

func (l *removalLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.events = append(l.events, event)
}

func (l *removalLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.events)
}

// gatedRemovalWorker stays in its removal until release is set, then runs its
// cleanup and asks to be removed.
type gatedRemovalWorker struct {
	instance   int
	log        *removalLog
	release    *atomic.Bool
	lastConfig atomic.Value
	started    atomic.Bool
	stopping   atomic.Bool
}

func (w *gatedRemovalWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: "slowremoval-worker", CollectedAt: time.Now()}, nil
}

func (w *gatedRemovalWorker) DeriveDesiredState(spec any) (fsmv2.DesiredState, error) {
	if us, ok := spec.(config.UserSpec); ok {
		w.lastConfig.Store(us.Config)
	}

	return &config.DesiredState{State: "running"}, nil
}

func (w *gatedRemovalWorker) GetInitialState() fsmv2.State[any, any] {
	return gatedRemovalState{w: w}
}

func (w *gatedRemovalWorker) config() string {
	cfg, _ := w.lastConfig.Load().(string)

	return cfg
}

type gatedRemovalState struct{ w *gatedRemovalWorker }

func (s gatedRemovalState) String() string { return "slow_removal" }

func (s gatedRemovalState) LifecyclePhase() config.LifecyclePhase {
	if s.w.stopping.Load() {
		return config.PhaseStopping
	}

	return config.PhaseRunningHealthy
}

func (s gatedRemovalState) Next(snapshot any) fsmv2.NextResult[any, any] {
	if s.w.started.CompareAndSwap(false, true) {
		s.w.log.add(fmt.Sprintf("start:%d", s.w.instance))
	}

	snap, ok := snapshot.(fsmv2.Snapshot)
	if !ok || !snap.Desired.IsShutdownRequested() {
		return fsmv2.NextResult[any, any]{State: s, Reason: "running"}
	}

	s.w.stopping.Store(true)

	if !s.w.release.Load() {
		return fsmv2.NextResult[any, any]{State: s, Reason: "removing"}
	}

	s.w.log.add(fmt.Sprintf("cleanup:%d", s.w.instance))

	return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "removed"}
}

// mutableChildrenParent declares whatever children specs the test sets.
type mutableChildrenParent struct {
	mu    sync.Mutex
	specs []config.ChildSpec
}

func (p *mutableChildrenParent) setSpecs(specs ...config.ChildSpec) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.specs = specs
}

func (p *mutableChildrenParent) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: "test-worker", CollectedAt: time.Now()}, nil
}

func (p *mutableChildrenParent) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return &config.DesiredState{State: "running", ChildrenSpecs: slices.Clone(p.specs)}, nil
}

func (p *mutableChildrenParent) GetInitialState() fsmv2.State[any, any] {
	return &mockState{}
}

var _ = Describe("A child declared again while its removal runs", func() {
	const (
		parentWorkerType = "test"
		childWorkerType  = "slowremoval"
		childName        = "x"
	)

	var (
		ctx       context.Context
		cancel    context.CancelFunc
		log       *removalLog
		release   *atomic.Bool
		instances []*gatedRemovalWorker
		instMu    sync.Mutex
		parent    *mutableChildrenParent
		s         *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]
	)

	// declare sets the children the parent declares. The supervisor derives
	// again only when the parent's user spec changes, so each call changes it.
	revision := 0
	declare := func(specs ...config.ChildSpec) {
		revision++
		parent.setSpecs(specs...)
		s.TestUpdateUserSpec(config.UserSpec{Config: fmt.Sprintf("revision-%d", revision)})
	}

	childSpec := func(cfg string) config.ChildSpec {
		return config.ChildSpec{
			Name:       childName,
			WorkerType: childWorkerType,
			UserSpec:   config.UserSpec{Config: cfg},
			Enabled:    true,
		}
	}

	instance := func(n int) *gatedRemovalWorker {
		instMu.Lock()
		defer instMu.Unlock()

		if n > len(instances) {
			return nil
		}

		return instances[n-1]
	}

	instanceCount := func() int {
		instMu.Lock()
		defer instMu.Unlock()

		return len(instances)
	}

	// liveChildWorkers counts the workers the child supervisor x runs.
	liveChildWorkers := func() int {
		child, ok := s.GetChildren()[childName]
		if !ok {
			return 0
		}

		return len(child.ListWorkers())
	}

	BeforeEach(func() {
		ctx, cancel = context.WithCancel(context.Background())
		log = &removalLog{}
		release = &atomic.Bool{}
		instances = nil

		Expect(factory.RegisterFactoryByType(childWorkerType,
			func(_ deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
				instMu.Lock()
				defer instMu.Unlock()

				w := &gatedRemovalWorker{instance: len(instances) + 1, log: log, release: release}
				instances = append(instances, w)

				return w
			})).To(Succeed())
		Expect(factory.RegisterSupervisorFactoryByType(childWorkerType, func(cfg any) any {
			return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
		})).To(Succeed())

		s = supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:              parentWorkerType,
			Store:                   createStoreForWorkerTypes(parentWorkerType, childWorkerType),
			Logger:                  deps.NewNopFSMLogger(),
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 500 * time.Millisecond,
		})

		parent = &mutableChildrenParent{}
		Expect(s.AddWorker(mockIdentity(), parent)).To(Succeed())
		declare(childSpec("v1"))

		s.Start(ctx)

		Eventually(func() bool {
			w := instance(1)

			return w != nil && w.started.Load() && w.config() == "v1"
		}, 5*time.Second, 10*time.Millisecond).Should(BeTrue())

		// Drop x and wait until its worker sits in its removal.
		declare()
		Eventually(func() bool { return instance(1).stopping.Load() }, 5*time.Second, 10*time.Millisecond).Should(BeTrue())
	})

	AfterEach(func() {
		release.Store(true)
		s.Shutdown()
		cancel()
	})

	// expectOneFreshWorkerRunning checks that exactly one worker runs for x,
	// that it is a new instance on cfg, and that the old instance finished its
	// removal before the new one started.
	expectOneFreshWorkerRunning := func(cfg string) {
		Eventually(func(g Gomega) {
			_, childListed := s.GetChildren()[childName]
			g.Expect(liveChildWorkers()).To(Equal(1), "exactly one live worker for x (child supervisor listed: %v, instances: %d, instance 1 config: %q, events: %v)",
				childListed, instanceCount(), instance(1).config(), log.snapshot())
			g.Expect(instanceCount()).To(Equal(2), "x runs on a new worker instance")
			g.Expect(instance(2).started.Load()).To(BeTrue())
			g.Expect(instance(2).stopping.Load()).To(BeFalse())
			g.Expect(instance(2).config()).To(Equal(cfg))
			g.Expect(s.TestChildInfos()).To(ConsistOf(HaveField("IsRemoving", false)))
		}, 5*time.Second, 10*time.Millisecond).Should(Succeed())

		events := log.snapshot()
		Expect(events).To(ContainElements("cleanup:1", "start:2"))
		Expect(slices.Index(events, "cleanup:1")).To(BeNumerically("<", slices.Index(events, "start:2")),
			"the old worker's removal must finish before the new worker starts: %v", events)
	}

	It("lets the old worker finish its removal, then runs a new worker on the new spec", func() {
		declare(childSpec("v2"))

		Expect(s.TestChildInfos()).To(ConsistOf(HaveField("IsRemoving", true)),
			"the parent sees that x is being removed")

		// While the old worker is still removing, no second worker starts.
		Consistently(func() []string { return log.snapshot() }, 200*time.Millisecond, 10*time.Millisecond).
			ShouldNot(ContainElement("start:2"))
		Expect(instance(1).stopping.Load()).To(BeTrue())

		release.Store(true)

		expectOneFreshWorkerRunning("v2")
	})

	It("runs the last spec when the spec changes several times during the removal", func() {
		declare(childSpec("v2"))
		time.Sleep(50 * time.Millisecond)
		declare(childSpec("v3"))
		time.Sleep(50 * time.Millisecond)

		release.Store(true)

		expectOneFreshWorkerRunning("v3")
	})

	It("removes the child for good when the spec disappears again before the removal ends", func() {
		declare(childSpec("v2"))
		time.Sleep(50 * time.Millisecond)
		declare()
		time.Sleep(50 * time.Millisecond)

		release.Store(true)

		Eventually(func() map[string]supervisor.SupervisorInterface { return s.GetChildren() },
			5*time.Second, 10*time.Millisecond).Should(BeEmpty())
		Consistently(instanceCount, 200*time.Millisecond, 10*time.Millisecond).Should(Equal(1))
	})

	It("removes the child when its worker had asked for a restart before the parent dropped it", func() {
		child, ok := s.GetChildren()[childName].(*supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState])
		Expect(ok).To(BeTrue())
		child.TestSetPendingRestart(config.ChildID(childName))

		release.Store(true)

		Eventually(func() map[string]supervisor.SupervisorInterface { return s.GetChildren() },
			5*time.Second, 10*time.Millisecond).Should(BeEmpty(), "the removal wins over the restart")
		Consistently(instanceCount, 200*time.Millisecond, 10*time.Millisecond).Should(Equal(1))
	})
})
