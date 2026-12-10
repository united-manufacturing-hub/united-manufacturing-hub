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

const (
	freshnessRootType    = "freshnessroot"
	freshnessParentType  = "freshnessparent"
	freshnessRestartType = "freshnessrestart"
)

type freshnessCall struct {
	calledAt   time.Time
	observedAt time.Time
	instance   int64
	stop       bool
}

type freshnessEnv struct {
	mu    sync.Mutex
	specs []config.ChildSpec
	calls []freshnessCall

	instances     atomic.Int64
	hang          atomic.Bool
	stale         atomic.Bool
	allowFinish   atomic.Bool
	signalRestart atomic.Bool
}

func (e *freshnessEnv) setSpecs(specs []config.ChildSpec) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.specs = specs
}

func (e *freshnessEnv) currentSpecs() []config.ChildSpec {
	e.mu.Lock()
	defer e.mu.Unlock()

	return append([]config.ChildSpec{}, e.specs...)
}

func (e *freshnessEnv) record(call freshnessCall) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.calls = append(e.calls, call)
}

func (e *freshnessEnv) callsSince(from time.Time) []freshnessCall {
	e.mu.Lock()
	defer e.mu.Unlock()

	var selected []freshnessCall

	for _, call := range e.calls {
		if call.calledAt.After(from) {
			selected = append(selected, call)
		}
	}

	return selected
}

func (e *freshnessEnv) stopCallCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	count := 0

	for _, call := range e.calls {
		if call.stop {
			count++
		}
	}

	return count
}

type freshnessWorker struct {
	env      *freshnessEnv
	instance int64
}

func (w *freshnessWorker) CollectObservedState(ctx context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if w.env.hang.Load() {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	collectedAt := time.Now()
	if w.env.stale.Load() {
		collectedAt = collectedAt.Add(-time.Hour)
	}

	return &supervisor.TestObservedState{ID: "freshness", CollectedAt: collectedAt}, nil
}

func (w *freshnessWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *freshnessWorker) GetInitialState() fsmv2.State[any, any] {
	return &freshnessState{worker: w}
}

type freshnessState struct {
	worker *freshnessWorker
}

func (s *freshnessState) String() string { return "freshness" }

func (s *freshnessState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func (s *freshnessState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)
	env := s.worker.env
	stop := snap.Desired.IsShutdownRequested()

	env.record(freshnessCall{calledAt: time.Now(), observedAt: snap.Observed.GetTimestamp(), instance: s.worker.instance, stop: stop})

	if stop {
		if env.allowFinish.Load() {
			return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped"}
		}

		return fsmv2.NextResult[any, any]{State: s, Reason: "cleaning up"}
	}

	if env.signalRestart.CompareAndSwap(true, false) {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRestart, State: s, Reason: "restart"}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running", Children: env.currentSpecs()}
}

func registerFreshnessWorkerType(env *freshnessEnv, workerType string) {
	fsmv2.RegisterObservationInterval(workerType, 20*time.Millisecond)

	Expect(factory.RegisterFactoryByType(workerType,
		func(deps.Identity, deps.FSMLogger, deps.StateReader, map[string]any) fsmv2.Worker {
			return &freshnessWorker{env: env, instance: env.instances.Add(1)}
		})).To(Succeed())

	Expect(factory.RegisterSupervisorFactoryByType(workerType, func(cfg any) any {
		return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
	})).To(Succeed())
}

func newFreshnessRoot(workerType string, rootConfig supervisor.Config) *staleSupervisor {
	s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](rootConfig)

	worker, err := factory.NewWorkerByType(workerType, deps.Identity{Name: "root"}, deps.NewNopFSMLogger(), nil, nil)
	Expect(err).NotTo(HaveOccurred())

	identity := deps.Identity{ID: "root-worker", Name: "root", WorkerType: workerType, HierarchyPath: "root-worker(" + workerType + ")"}
	Expect(s.AddWorker(identity, worker)).To(Succeed())

	return s
}

var _ = Describe("The freshness check while a worker stops", func() {
	var (
		ctx      context.Context
		recorder *recordingSentryLogger
	)

	BeforeEach(func() {
		ctx = context.Background()
		recorder = newRecordingSentryLogger()
	})

	It("does not call Next on a stale observation of a running root worker while the root drains its children", func() {
		childEnv := &staleEnv{}
		registerStaleWorkerTypes(childEnv)

		env := &freshnessEnv{}
		env.allowFinish.Store(true)
		env.setSpecs([]config.ChildSpec{staleChildSpec(true)})
		registerFreshnessWorkerType(env, freshnessRootType)

		root := newFreshnessRoot(freshnessRootType, supervisor.Config{
			WorkerType:              freshnessRootType,
			Store:                   createStoreForWorkerTypes(freshnessRootType, staleChildType),
			Logger:                  recorder,
			TickInterval:            10 * time.Millisecond,
			GracefulShutdownTimeout: 500 * time.Millisecond,
			CollectorHealth: supervisor.CollectorHealthConfig{
				ObservationTimeout: 30 * time.Millisecond,
				StaleThreshold:     staleThreshold,
				Timeout:            10 * time.Second,
				MaxRestartAttempts: 1,
			},
		})
		root.Start(ctx)

		Eventually(func() bool { return childEnv.sawCall(runningCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		env.hang.Store(true)
		time.Sleep(2 * staleThreshold)

		shutdownStart := time.Now()

		root.Shutdown()

		var staleRunningCalls []freshnessCall

		for _, call := range env.callsSince(shutdownStart) {
			if !call.stop && call.calledAt.Sub(call.observedAt) > staleThreshold+2*staleObservationInterval {
				staleRunningCalls = append(staleRunningCalls, call)
			}
		}

		oldest := time.Duration(0)
		for _, call := range staleRunningCalls {
			oldest = max(oldest, call.calledAt.Sub(call.observedAt))
		}

		Expect(staleRunningCalls).To(BeEmpty(),
			fmt.Sprintf("root worker without a stop request got %d Next calls on an observation up to %s old during Shutdown()",
				len(staleRunningCalls), oldest.Round(time.Millisecond)))
	})

	It("restarts the collector of a worker that signalled a restart and whose observation then times out", func() {
		env := &freshnessEnv{}
		env.allowFinish.Store(true)
		registerFreshnessWorkerType(env, freshnessRestartType)

		root := newFreshnessRoot(freshnessRestartType, supervisor.Config{
			WorkerType:              freshnessRestartType,
			Store:                   createStoreForWorkerTypes(freshnessRestartType),
			Logger:                  recorder,
			GracefulShutdownTimeout: 100 * time.Millisecond,
		})

		root.TestMarkAsStarted()
		defer root.Shutdown()

		Eventually(func() int {
			_ = root.TestTick(ctx)

			return len(env.callsSince(time.Time{}))
		}, 2*time.Second, 10*time.Millisecond).Should(BeNumerically(">", 0))

		env.signalRestart.Store(true)

		Eventually(func() bool {
			_ = root.TestTick(ctx)

			return root.TestIsPendingRestart("root-worker")
		}, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		env.stale.Store(true)
		time.Sleep(150 * time.Millisecond)

		tickTimes(ctx, root, 5)

		stopCalls := env.stopCallCount()
		restartCount := root.TestGetRestartCount()

		Expect(stopCalls > 0 || restartCount > 0).To(BeTrue(),
			fmt.Sprintf("stop-state Next calls=%d, collector restarts=%d, pending restart=%t",
				stopCalls, restartCount, root.TestIsPendingRestart("root-worker")))
	})

	It("reports no reset to Sentry that it cannot do while its parent shuts the child down", func() {
		env := &staleEnv{}
		env.finishFromInstance.Store(1)
		registerStaleWorkerTypes(env)
		env.setSpecs([]config.ChildSpec{staleChildSpec(true)})

		parent := startStaleParent(ctx, env, recorder)
		defer parent.Shutdown()

		Eventually(func() bool { return env.sawCall(runningCall) }, 2*time.Second, 10*time.Millisecond).Should(BeTrue())

		child := staleChildOf(parent)
		Expect(child).NotTo(BeNil())

		env.hangInstance.Store(1)
		time.Sleep(staleThreshold + 30*time.Millisecond)

		child.Shutdown()
		time.Sleep(300 * time.Millisecond)

		resetsReported := staleEventCount(recorder, "collector_unresponsive_max_attempts")
		resetsDone := env.instances.Load() - 1

		Expect(resetsDone).To(BeNumerically(">=", resetsReported),
			fmt.Sprintf("collector_unresponsive_max_attempts logged %d times, workers recreated %d times, child still pending reset=%t",
				resetsReported, resetsDone, child.TestIsPendingRestart(staleChildWorkerID)))
	})
})
