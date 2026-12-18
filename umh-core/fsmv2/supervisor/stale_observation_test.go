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

type staleSupervisor = supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]

const (
	staleChildType           = "stalechild"
	staleParentType          = "staleparent"
	staleChildWorkerID       = "child1-001"
	staleObservationInterval = 20 * time.Millisecond
	staleThreshold           = 150 * time.Millisecond
	staleCollectorTimeout    = 300 * time.Millisecond
	staleWindow              = 3 * time.Second
)

var staleChildCollectorHealth = supervisor.CollectorHealthConfig{
	ObservationTimeout: 30 * time.Millisecond,
	StaleThreshold:     staleThreshold,
	Timeout:            staleCollectorTimeout,
	MaxRestartAttempts: 1,
}

type staleNextCall struct {
	calledAt   time.Time
	observedAt time.Time
	instance   int64
	stop       bool
	deleted    bool
	disabled   bool
}

type staleEnv struct {
	mu    sync.Mutex
	specs []config.ChildSpec
	calls []staleNextCall

	instances          atomic.Int64
	hangInstance       atomic.Int64
	finishFromInstance atomic.Int64
	actionRuns         atomic.Int64
}

func (e *staleEnv) setSpecs(specs []config.ChildSpec) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.specs = specs
}

func (e *staleEnv) currentSpecs() []config.ChildSpec {
	e.mu.Lock()
	defer e.mu.Unlock()

	return append([]config.ChildSpec{}, e.specs...)
}

func (e *staleEnv) record(call staleNextCall) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.calls = append(e.calls, call)
}

func (e *staleEnv) callsBetween(from, to time.Time) []staleNextCall {
	e.mu.Lock()
	defer e.mu.Unlock()

	var selected []staleNextCall

	for _, call := range e.calls {
		if call.calledAt.After(from) && call.calledAt.Before(to) {
			selected = append(selected, call)
		}
	}

	return selected
}

func (e *staleEnv) callsSince(from time.Time) []staleNextCall {
	return e.callsBetween(from, time.Now().Add(time.Hour))
}

func (e *staleEnv) sawCall(match func(staleNextCall) bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, call := range e.calls {
		if match(call) {
			return true
		}
	}

	return false
}

type staleCallSummary struct {
	count               int
	distinctObservedAts int
	maxObservationAge   time.Duration
	allStop             bool
	allDeleted          bool
}

func summarizeStaleCalls(calls []staleNextCall) staleCallSummary {
	summary := staleCallSummary{count: len(calls), allStop: true, allDeleted: true}
	observedAts := map[time.Time]bool{}

	for _, call := range calls {
		observedAts[call.observedAt] = true
		summary.maxObservationAge = max(summary.maxObservationAge, call.calledAt.Sub(call.observedAt))
		summary.allStop = summary.allStop && call.stop
		summary.allDeleted = summary.allDeleted && call.deleted
	}

	summary.distinctObservedAts = len(observedAts)

	return summary
}

func (s staleCallSummary) String() string {
	return fmt.Sprintf("Next calls=%d, distinct observation timestamps=%d, max observation age=%s, all stop=%t, all deleted=%t",
		s.count, s.distinctObservedAts, s.maxObservationAge.Round(time.Millisecond), s.allStop, s.allDeleted)
}

func staleEventCount(recorder *recordingSentryLogger, event string) int {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	count := 0

	for _, call := range recorder.sentryWarns {
		if call.Event == event {
			count++
		}
	}

	for _, call := range recorder.sentryErrors {
		if call.Event == event {
			count++
		}
	}

	for _, call := range recorder.infos {
		if call.Event == event {
			count++
		}
	}

	return count
}

type staleCleanupAction struct {
	env *staleEnv
}

func (a staleCleanupAction) Execute(context.Context, any) error {
	a.env.actionRuns.Add(1)

	return nil
}

func (staleCleanupAction) Name() string { return "cleanup" }

type staleChildWorker struct {
	env      *staleEnv
	instance int64
}

func (w *staleChildWorker) CollectObservedState(ctx context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.env.hangInstance.Load() == w.instance {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	return &supervisor.TestObservedState{ID: "child1", CollectedAt: time.Now()}, nil
}

func (w *staleChildWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *staleChildWorker) GetInitialState() fsmv2.State[any, any] {
	return &staleChildState{worker: w}
}

type staleChildState struct {
	worker    *staleChildWorker
	stopTicks int
}

func (s *staleChildState) String() string { return "stalechild" }

func (s *staleChildState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func (s *staleChildState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	desired := snap.Desired

	disabled := false
	if disableable, ok := desired.(interface{ IsDisabled() bool }); ok {
		disabled = disableable.IsDisabled()
	}

	call := staleNextCall{
		calledAt:   time.Now(),
		observedAt: snap.Observed.GetTimestamp(),
		instance:   s.worker.instance,
		stop:       desired.IsShutdownRequested(),
		deleted:    isDeleted(desired),
		disabled:   disabled,
	}
	s.worker.env.record(call)

	if !call.stop && !call.disabled {
		return fsmv2.NextResult[any, any]{State: s, Reason: "running"}
	}

	s.stopTicks++

	finishFrom := s.worker.env.finishFromInstance.Load()
	if call.stop && finishFrom > 0 && s.worker.instance >= finishFrom && s.stopTicks >= 3 {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "cleaned up"}
	}

	return fsmv2.NextResult[any, any]{State: s, Action: staleCleanupAction{env: s.worker.env}, Reason: "cleaning up"}
}

func isDeleted(desired fsmv2.DesiredState) bool {
	marked, ok := desired.(fsmv2.Deletable)

	return ok && marked.IsDeleted()
}

type staleParentWorker struct {
	env *staleEnv
}

func (w *staleParentWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: "parent", CollectedAt: time.Now()}, nil
}

func (w *staleParentWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *staleParentWorker) GetInitialState() fsmv2.State[any, any] {
	return &staleParentState{env: w.env}
}

type staleParentState struct {
	env *staleEnv
}

func (s *staleParentState) String() string { return "staleparent" }

func (s *staleParentState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func (s *staleParentState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	if snap.Desired.IsShutdownRequested() {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running", Children: s.env.currentSpecs()}
}

func registerStaleWorkerTypes(env *staleEnv) {
	fsmv2.RegisterObservationInterval(staleChildType, staleObservationInterval)
	fsmv2.RegisterObservationInterval(staleParentType, staleObservationInterval)

	Expect(factory.RegisterFactoryByType(staleChildType,
		func(deps.Identity, deps.FSMLogger, deps.StateReader, map[string]any) fsmv2.Worker {
			return &staleChildWorker{env: env, instance: env.instances.Add(1)}
		})).To(Succeed())

	Expect(factory.RegisterSupervisorFactoryByType(staleChildType, func(cfg any) any {
		childConfig := cfg.(supervisor.Config)
		childConfig.CollectorHealth = staleChildCollectorHealth

		return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](childConfig)
	})).To(Succeed())

	Expect(factory.RegisterFactoryByType(staleParentType,
		func(deps.Identity, deps.FSMLogger, deps.StateReader, map[string]any) fsmv2.Worker {
			return &staleParentWorker{env: env}
		})).To(Succeed())
}

func staleChildSpec(enabled bool) config.ChildSpec {
	return config.ChildSpec{
		Name:       "child1",
		WorkerType: staleChildType,
		Enabled:    enabled,
		UserSpec:   config.UserSpec{Config: "v1"},
	}
}

func startStaleParent(ctx context.Context, env *staleEnv, recorder *recordingSentryLogger) *staleSupervisor {
	parent := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
		WorkerType:              staleParentType,
		Store:                   createStoreForWorkerTypes(staleParentType, staleChildType),
		Logger:                  recorder,
		TickInterval:            10 * time.Millisecond,
		GracefulShutdownTimeout: 300 * time.Millisecond,
	})

	identity := deps.Identity{ID: "parent-worker", Name: "parent", WorkerType: staleParentType, HierarchyPath: "parent-worker(" + staleParentType + ")"}
	Expect(parent.AddWorker(identity, &staleParentWorker{env: env})).To(Succeed())

	parent.Start(ctx)

	return parent
}

func staleChildOf(parent *staleSupervisor) *staleSupervisor {
	child, exists := parent.GetChildren()["child1"]
	if !exists {
		return nil
	}

	return child.(*staleSupervisor)
}

func runningCall(call staleNextCall) bool { return call.instance == 1 && !call.stop && !call.disabled }

func deletedCall(call staleNextCall) bool { return call.instance == 1 && call.deleted }

func disabledCall(call staleNextCall) bool { return call.instance == 1 && call.disabled && !call.stop }

func callsOfInstance(calls []staleNextCall, instance int64) []staleNextCall {
	var selected []staleNextCall

	for _, call := range calls {
		if call.instance == instance {
			selected = append(selected, call)
		}
	}

	return selected
}

var _ = Describe("Stale observations while a worker stops", func() {
	var (
		ctx      context.Context
		env      *staleEnv
		recorder *recordingSentryLogger
	)

	BeforeEach(func() {
		ctx = context.Background()
		env = &staleEnv{}
		recorder = newRecordingSentryLogger()

		registerStaleWorkerTypes(env)
	})

	startDeletedChild := func() *staleSupervisor {
		env.setSpecs([]config.ChildSpec{staleChildSpec(true)})
		parent := startStaleParent(ctx, env, recorder)

		Eventually(func() bool { return env.sawCall(runningCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		env.setSpecs([]config.ChildSpec{})
		Eventually(func() bool { return env.sawCall(deletedCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		return parent
	}

	It("pauses a deleted child whose collector hangs and escalates it to a reset", func() {
		parent := startDeletedChild()
		defer parent.Shutdown()

		env.hangInstance.Store(1)

		frozenAt := time.Now()

		Eventually(func() int { return staleEventCount(recorder, "collector_unresponsive_max_attempts") },
			staleWindow, 5*time.Millisecond).Should(BeNumerically(">=", 1))

		Expect(env.callsBetween(frozenAt.Add(staleThreshold+50*time.Millisecond), time.Now())).To(BeEmpty(),
			"the deleted worker is paused once its observation is stale")
		Expect(staleEventCount(recorder, "collector_restarting")).To(Equal(1))
		Expect(staleChildOf(parent).TestIsPendingRestart(staleChildWorkerID)).To(BeTrue())
	})

	It("requests the reset of a deleted child once, and lets the new worker finish the deletion", func() {
		env.finishFromInstance.Store(2)

		parent := startDeletedChild()
		defer parent.Shutdown()

		env.hangInstance.Store(1)

		frozenAt := time.Now()

		Eventually(func() int { return staleEventCount(recorder, "collector_unresponsive_max_attempts") },
			staleWindow, 5*time.Millisecond).Should(BeNumerically(">=", 1))

		time.Sleep(300 * time.Millisecond)

		Expect(staleEventCount(recorder, "collector_unresponsive_max_attempts")).To(Equal(1), "a pending reset is requested once")

		staleChildOf(parent).TestSetRestartRequestedAt(staleChildWorkerID, time.Now().Add(-time.Hour))
		Eventually(env.instances.Load, 2*time.Second, 10*time.Millisecond).Should(Equal(int64(2)), "the restart timeout recreates the worker")

		Eventually(func() bool { return staleChildOf(parent) == nil }, 3*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"the new worker finishes the cleanup and the parent reaps the child")

		newWorker := summarizeStaleCalls(callsOfInstance(env.callsSince(frozenAt), 2))
		Expect(newWorker.count).To(BeNumerically(">=", 3), newWorker.String())
		Expect(newWorker.allDeleted).To(BeTrue(), "the new worker sees the deletion")
		Expect(newWorker.distinctObservedAts).To(Equal(newWorker.count), "the new worker gets a fresh observation per call")
		Expect(newWorker.maxObservationAge).To(BeNumerically("<", staleThreshold))
	})

	It("resets a deleted child whose collector hangs when the restart timeout expires", func() {
		env.finishFromInstance.Store(2)

		parent := startDeletedChild()
		defer parent.Shutdown()

		env.hangInstance.Store(1)

		Eventually(func() bool { return staleChildOf(parent) == nil }, supervisor.DefaultGracefulRestartTimeout+10*time.Second, 50*time.Millisecond).Should(BeTrue(),
			"the restart timeout recreates the worker, which finishes the deletion")

		Expect(staleEventCount(recorder, "collector_unresponsive_max_attempts")).To(Equal(1))
		Expect(env.instances.Load()).To(Equal(int64(2)))
	})

	It("pauses a disabled child whose collector hangs and does not recreate it before the restart timeout", func() {
		env.setSpecs([]config.ChildSpec{staleChildSpec(true)})

		parent := startStaleParent(ctx, env, recorder)
		defer parent.Shutdown()

		Eventually(func() bool { return env.sawCall(runningCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		env.setSpecs([]config.ChildSpec{staleChildSpec(false)})
		Eventually(func() bool { return env.sawCall(disabledCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		env.hangInstance.Store(1)

		frozenAt := time.Now()

		Eventually(func() int { return staleEventCount(recorder, "collector_unresponsive_max_attempts") },
			staleWindow, 5*time.Millisecond).Should(BeNumerically(">=", 1))

		escalatedAt := time.Now()

		Expect(env.callsBetween(frozenAt.Add(staleThreshold+50*time.Millisecond), escalatedAt)).To(BeEmpty(),
			"the worker is paused once its observation is stale")
		Expect(staleEventCount(recorder, "collector_restarting")).To(Equal(1))

		time.Sleep(500 * time.Millisecond)

		Expect(env.instances.Load()).To(Equal(int64(1)), "nothing recreates the worker before the restart timeout")
	})

	It("calls Next on a deleted child's frozen observation during the exit drain only once its action gate's exit limit has passed", func() {
		parent := startDeletedChild()

		child := staleChildOf(parent)
		Expect(child).NotTo(BeNil())

		exitLimit := child.TestActionGateExitLimit()

		env.hangInstance.Store(1)
		time.Sleep(2 * staleThreshold)

		shutdownStart := time.Now()

		parent.Shutdown()

		calls := env.callsSince(shutdownStart)
		Expect(calls).NotTo(BeEmpty(), "the exit escape lets the cleanup run within the drain budget")

		for _, call := range calls {
			Expect(call.calledAt.Sub(shutdownStart)).To(BeNumerically(">=", exitLimit),
				"the cleanup action is pending, and no observation collected after it finished arrives: "+summarizeStaleCalls(calls).String())
		}

		Expect(staleEventCount(recorder, "action_gate_shutdown_escape")).To(BeNumerically(">=", 1))
	})

	It("does not call Next on a deleted child's stale observation when its parent shuts the child down while umh-core runs", func() {
		parent := startDeletedChild()
		defer parent.Shutdown()

		child := staleChildOf(parent)
		Expect(child).NotTo(BeNil())

		env.hangInstance.Store(1)
		time.Sleep(2 * staleThreshold)

		shutdownStart := time.Now()

		child.Shutdown()

		var staleCalls []staleNextCall

		for _, call := range env.callsSince(shutdownStart) {
			if call.calledAt.Sub(call.observedAt) > staleThreshold+2*staleObservationInterval {
				staleCalls = append(staleCalls, call)
			}
		}

		Expect(staleCalls).To(BeEmpty(), summarizeStaleCalls(staleCalls).String())
	})
})
