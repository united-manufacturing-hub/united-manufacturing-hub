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
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

const (
	actionGateWorkerType          = "actiongate"
	actionGateWorkerID            = "action-gate-worker"
	actionGateObservationInterval = 20 * time.Millisecond
	actionGateActionDuration      = 300 * time.Millisecond
)

type actionGateSupervisor = supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]

type actionGateNextCall struct {
	observedAt time.Time
	stop       bool
}

type actionGateEnv struct {
	mu               sync.Mutex
	calls            []actionGateNextCall
	actionFinishedAt time.Time

	actionEmitted atomic.Bool
}

func (e *actionGateEnv) record(call actionGateNextCall) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.calls = append(e.calls, call)
}

func (e *actionGateEnv) recordedCalls() []actionGateNextCall {
	e.mu.Lock()
	defer e.mu.Unlock()

	return append([]actionGateNextCall{}, e.calls...)
}

func (e *actionGateEnv) finishAction() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.actionFinishedAt = time.Now()
}

func (e *actionGateEnv) finishedAt() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.actionFinishedAt
}

type actionGateSlowAction struct {
	env *actionGateEnv
}

func (actionGateSlowAction) Name() string { return "action-gate-slow" }

func (a actionGateSlowAction) Execute(ctx context.Context, _ any) error {
	select {
	case <-time.After(actionGateActionDuration):
	case <-ctx.Done():
	}

	a.env.finishAction()

	return nil
}

type actionGateHungAction struct {
	release <-chan struct{}
	running *atomic.Bool
}

func (actionGateHungAction) Name() string { return "action-gate-hung" }

func (a actionGateHungAction) Execute(context.Context, any) error {
	a.running.Store(true)
	<-a.release
	a.running.Store(false)

	return nil
}

type actionGateNamedHungAction struct {
	name string
	hung actionGateHungAction
}

func (a actionGateNamedHungAction) Name() string { return a.name }

func (a actionGateNamedHungAction) Execute(ctx context.Context, deps any) error {
	return a.hung.Execute(ctx, deps)
}

type actionGateInstantAction struct{}

func (actionGateInstantAction) Name() string { return "action-gate-instant" }

func (actionGateInstantAction) Execute(context.Context, any) error { return nil }

type actionGateTwoActionsState struct {
	env    *actionGateEnv
	first  fsmv2.Action[any]
	second fsmv2.Action[any]
}

func (actionGateTwoActionsState) String() string { return "actiongatetwoactions" }

func (actionGateTwoActionsState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s actionGateTwoActionsState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)

	s.env.record(actionGateNextCall{
		observedAt: snap.Observed.GetTimestamp(),
		stop:       snap.Desired.IsShutdownRequested(),
	})

	switch len(s.env.recordedCalls()) {
	case 1:
		return fsmv2.NextResult[any, any]{State: s, Action: s.first, Reason: "starting the first action"}
	case 2:
		return fsmv2.NextResult[any, any]{State: s, Action: s.second, Reason: "starting the second action"}
	default:
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
	}
}

type actionGateState struct {
	env    *actionGateEnv
	action fsmv2.Action[any]
}

func (actionGateState) String() string { return "actiongate" }

func (actionGateState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func (s actionGateState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)

	s.env.record(actionGateNextCall{
		observedAt: snap.Observed.GetTimestamp(),
		stop:       snap.Desired.IsShutdownRequested(),
	})

	actionDone := s.env.actionEmitted.Swap(true)
	if actionDone && snap.Desired.IsShutdownRequested() {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
	}

	if actionDone {
		return fsmv2.NextResult[any, any]{State: s, Reason: "action done"}
	}

	return fsmv2.NextResult[any, any]{State: s, Action: s.action, Reason: "starting the action"}
}

func newActionGateSupervisor(env *actionGateEnv, action fsmv2.Action[any], collectedAt func() time.Time, logger deps.FSMLogger) *actionGateSupervisor {
	return newActionGateSupervisorInState(actionGateState{env: env, action: action}, collectedAt, logger, 200*time.Millisecond)
}

func newActionGateSupervisorInState(initialState fsmv2.State[any, any], collectedAt func() time.Time, logger deps.FSMLogger, drainBudget time.Duration) *actionGateSupervisor {
	fsmv2.RegisterObservationInterval(actionGateWorkerType, actionGateObservationInterval)

	store := supervisor.CreateTestTriangularStoreForWorkerType(actionGateWorkerType)
	sup := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
		WorkerType:              actionGateWorkerType,
		Store:                   store,
		Logger:                  logger,
		TickInterval:            10 * time.Millisecond,
		GracefulShutdownTimeout: drainBudget,
	})

	worker := &supervisor.TestWorker{
		InitialState: initialState,
		CollectFunc: func(context.Context) (fsmv2.ObservedState, error) {
			return &supervisor.TestObservedState{
				ID:          actionGateWorkerID,
				CollectedAt: collectedAt(),
				Desired:     &supervisor.TestDesiredState{},
			}, nil
		},
	}

	identity := deps.Identity{ID: actionGateWorkerID, Name: "Action Gate Worker", WorkerType: actionGateWorkerType}
	Expect(sup.AddWorker(identity, worker)).To(Succeed())

	desired := persistence.Document{
		supervisor.FieldID:  actionGateWorkerID,
		"ShutdownRequested": false,
		"state":             "running",
	}
	_, err := store.SaveDesired(context.Background(), actionGateWorkerType, actionGateWorkerID, desired)
	Expect(err).NotTo(HaveOccurred())

	return sup
}

var _ = Describe("Action gate", func() {
	DescribeTable("Next runs only on an observation collected after the last action finished",
		func(stopping bool) {
			env := &actionGateEnv{}
			sup := newActionGateSupervisor(env, actionGateSlowAction{env: env}, time.Now, deps.NewNopFSMLogger())

			if stopping {
				Expect(sup.TestRequestShutdown(context.Background(), actionGateWorkerID, "test")).To(Succeed())
			}

			sup.Start(context.Background())
			defer sup.Shutdown()

			Eventually(env.finishedAt, 2*time.Second, 10*time.Millisecond).ShouldNot(BeZero())
			Eventually(func() int { return len(env.recordedCalls()) }, 2*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", 2))

			calls := env.recordedCalls()
			Expect(calls[0].stop).To(Equal(stopping))

			for _, call := range calls[1:] {
				Expect(call.observedAt).To(BeTemporally(">", env.finishedAt()),
					"Next ran on an observation collected before the action finished")
			}
		},
		Entry("a running worker", false),
		Entry("a stopping worker", true),
	)

	It("keeps blocking past the exit limit when a worker stops while umh-core runs", func() {
		env := &actionGateEnv{}
		recorder := newRecordingSentryLogger()
		frozenAt := time.Now()

		sup := newActionGateSupervisor(env, actionGateInstantAction{}, func() time.Time { return frozenAt }, recorder)

		sup.Start(context.Background())
		defer sup.Shutdown()

		Eventually(func() int { return len(env.recordedCalls()) }, 2*time.Second, 10*time.Millisecond).Should(Equal(1))
		Expect(sup.TestRequestShutdown(context.Background(), actionGateWorkerID, "test")).To(Succeed())

		Consistently(func() int { return len(env.recordedCalls()) }, supervisor.TestActionGateExitLimit()+500*time.Millisecond, 50*time.Millisecond).Should(Equal(1),
			"Next ran on an observation collected before the action finished")
		Expect(staleEventCount(recorder, "action_gate_shutdown_escape")).To(BeZero())
	})

	It("does not open for the late result of an older action that finishes after the exit escape", func() {
		env := &actionGateEnv{}
		releaseFirst := make(chan struct{})
		releaseSecond := make(chan struct{})
		firstRunning := &atomic.Bool{}
		secondRunning := &atomic.Bool{}
		state := actionGateTwoActionsState{
			env:    env,
			first:  actionGateNamedHungAction{name: "action-gate-first", hung: actionGateHungAction{release: releaseFirst, running: firstRunning}},
			second: actionGateNamedHungAction{name: "action-gate-second", hung: actionGateHungAction{release: releaseSecond, running: secondRunning}},
		}

		sup := newActionGateSupervisorInState(state, time.Now, deps.NewNopFSMLogger(), supervisor.TestActionGateExitLimit()+5*time.Second)
		sup.Start(context.Background())

		Eventually(firstRunning.Load, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		shutdownDone := make(chan struct{})

		go func() {
			defer close(shutdownDone)

			sup.Shutdown()
		}()

		Eventually(secondRunning.Load, supervisor.TestActionGateExitLimit()+2*time.Second, 10*time.Millisecond).Should(BeTrue(),
			"the exit escape did not let Next start the second action")

		close(releaseFirst)
		Eventually(firstRunning.Load, time.Second, 10*time.Millisecond).Should(BeFalse())

		Consistently(func() int { return len(env.recordedCalls()) }, 500*time.Millisecond, 10*time.Millisecond).Should(Equal(2),
			"the first action's late result opened the gate while the second action still runs")

		close(releaseSecond)
		Eventually(shutdownDone, 2*time.Second).Should(BeClosed())
		Expect(env.recordedCalls()).To(HaveLen(3))
	})

	It("counts an action dropped after three times its timeout as finished", func() {
		env := &actionGateEnv{}
		release := make(chan struct{})
		running := &atomic.Bool{}
		action := actionGateHungAction{release: release, running: running}

		sup := newActionGateSupervisor(env, action, time.Now, deps.NewNopFSMLogger())
		sup.TestShortenActionTimeout(actionGateWorkerID, action.Name(), 50*time.Millisecond, 50*time.Millisecond)

		sup.Start(context.Background())
		defer sup.Shutdown()
		defer close(release)

		Eventually(running.Load, 2*time.Second, 10*time.Millisecond).Should(BeTrue())
		Eventually(func() int { return len(env.recordedCalls()) }, 2*time.Second, 10*time.Millisecond).Should(BeNumerically(">=", 2),
			"Next did not run again after the action was dropped")
		Expect(running.Load()).To(BeTrue(), "the dropped action still runs")
	})
})
