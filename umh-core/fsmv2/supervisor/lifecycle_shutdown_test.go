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
	"bytes"
	"context"
	"encoding/json"
	"slices"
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
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

// shutdownTestSyncBuffer is a goroutine-safe bytes.Buffer for log capture in these tests.
type shutdownTestSyncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *shutdownTestSyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *shutdownTestSyncBuffer) Sync() error { return nil }

func (b *shutdownTestSyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// findLogEvents returns every JSON log entry with the given msg, in buffer
// order. The single JSON-line parse site: containsLogEvent and findLogEvent
// wrap it, so a log-format drift breaks every helper at once instead of
// leaving an absence-assertion vacuously green.
func findLogEvents(logOutput, msg string) []map[string]interface{} {
	var entries []map[string]interface{}

	for _, line := range strings.Split(logOutput, "\n") {
		if line == "" {
			continue
		}

		var entry map[string]interface{}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		if entry["msg"] == msg {
			entries = append(entries, entry)
		}
	}

	return entries
}

// containsLogEvent returns true if any JSON log line has the given msg value.
func containsLogEvent(logOutput, msg string) bool {
	return len(findLogEvents(logOutput, msg)) > 0
}

// findLogEvent returns the first log entry with the given msg, or nil.
func findLogEvent(logOutput, msg string) map[string]interface{} {
	entries := findLogEvents(logOutput, msg)
	if len(entries) == 0 {
		return nil
	}

	return entries[0]
}

// shutdownHonoringState returns SignalNeedsRemoval when the snapshot's Desired
// implements fsmv2.DesiredState and IsShutdownRequested is true; otherwise
// SignalNone. Mirrors testutil.State's signature.
//
// State must be non-nil in NextResult; tickWorker reads it.
type shutdownHonoringState struct{}

func (shutdownHonoringState) String() string { return "running" }

func (shutdownHonoringState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s shutdownHonoringState) Next(snapshot any) fsmv2.NextResult[any, any] {
	if snap, ok := snapshot.(fsmv2.Snapshot); ok {
		if snap.Desired.IsShutdownRequested() {
			return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "shutdown requested"}
		}
	}

	return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNone, State: shutdownHonoringState{}, Reason: "running"}
}

var _ = Describe("Shutdown and removal", func() {
	const (
		workerType = "container"
		workerID   = "exit-test-worker"
	)

	var buf *shutdownTestSyncBuffer

	BeforeEach(func() {
		buf = &shutdownTestSyncBuffer{}
	})

	newStore := func() *storage.TriangularStore {
		return supervisor.CreateTestTriangularStoreForWorkerType(workerType)
	}

	seedDesiredState := func(s *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]) {
		ctx := context.Background()
		desiredDoc := persistence.Document{
			supervisor.FieldID:  workerID,
			"ShutdownRequested": false,
			"state":             "running",
		}
		Expect(s.TestSaveDesired(ctx, workerType, workerID, desiredDoc)).To(Succeed())
	}

	Describe("Removal takes the final observation before the worker leaves the supervisor", func() {
		It("collects every observation, the final one included, while the worker is still registered", func() {
			triangularStore := newStore()
			logger := deps.NewJSONFSMLogger(buf, deps.LevelDebug)

			s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
				WorkerType:              workerType,
				Store:                   triangularStore,
				Logger:                  logger,
				TickInterval:            50 * time.Millisecond,
				GracefulShutdownTimeout: 1 * time.Second,
			})

			// A collection that runs after the worker left the supervisor can be
			// cut short or skipped.
			var collectionsAfterRemoval atomic.Int32

			// AddWorker collects once while it holds the supervisor lock, so the
			// check below, which takes that lock, starts only with the deletion.
			var shuttingDown atomic.Bool

			worker := &supervisor.TestWorker{
				InitialState: shutdownHonoringState{},
				CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
					if shuttingDown.Load() && !slices.Contains(s.ListWorkers(), workerID) {
						collectionsAfterRemoval.Add(1)
					}

					return &supervisor.TestObservedState{
						ID:          workerID,
						CollectedAt: time.Now(),
						Desired:     &supervisor.TestDesiredState{},
					}, nil
				},
			}
			identity := deps.Identity{
				ID:         workerID,
				Name:       "Final Observation Test Worker",
				WorkerType: workerType,
			}
			Expect(s.AddWorker(identity, worker)).To(Succeed())

			seedDesiredState(s)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_ = s.Start(ctx)

			Eventually(s.TestWorkerCount, 500*time.Millisecond, 10*time.Millisecond).Should(Equal(1))

			shuttingDown.Store(true)
			s.TestMarkDeleted()

			Eventually(s.TestWorkerCount, 2*time.Second, 10*time.Millisecond).Should(Equal(0),
				"expected the deleted worker to be removed")
			s.Shutdown()

			Expect(collectionsAfterRemoval.Load()).To(BeZero(),
				"CollectObservedState ran after the worker was removed from the supervisor")
			Expect(findLogEvents(buf.String(), "collector_final_observation_completed")).To(HaveLen(1),
				"expected exactly one final observation for the removed worker")
		})

		It("lets a worker with the same id be added again while the old one takes its final observation", func() {
			store := &tombstoneHookStore{TriangularStoreInterface: newStore()}
			logger := deps.NewJSONFSMLogger(buf, deps.LevelDebug)

			s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
				WorkerType:              workerType,
				Store:                   store,
				Logger:                  logger,
				TickInterval:            50 * time.Millisecond,
				GracefulShutdownTimeout: 1 * time.Second,
			})
			defer s.Shutdown()

			identity := deps.Identity{
				ID:         workerID,
				Name:       "Re-added Worker",
				WorkerType: workerType,
			}

			// The supervisor tombstones a removed worker just before its final
			// observation, so every collection after the tombstone runs while
			// the old worker is still being removed.
			var removing atomic.Bool
			store.beforeTombstone = func() { removing.Store(true) }

			var addOnce sync.Once

			addDone := make(chan error, 1)

			worker := &supervisor.TestWorker{
				InitialState: shutdownHonoringState{},
				CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
					if removing.Load() {
						addOnce.Do(func() {
							go func() {
								addDone <- s.AddWorker(identity, &supervisor.TestWorker{InitialState: shutdownHonoringState{}})
							}()

							// Give AddWorker time to take the supervisor lock
							// while the old worker is still registered.
							time.Sleep(200 * time.Millisecond)
						})
					}

					return &supervisor.TestObservedState{
						ID:          workerID,
						CollectedAt: time.Now(),
						Desired:     &supervisor.TestDesiredState{},
					}, nil
				},
			}
			Expect(s.AddWorker(identity, worker)).To(Succeed())

			seedDesiredState(s)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_ = s.Start(ctx)

			Eventually(s.TestWorkerCount, 500*time.Millisecond, 10*time.Millisecond).Should(Equal(1))

			Expect(s.TestSaveDesired(ctx, workerType, workerID, persistence.Document{
				supervisor.FieldID:  workerID,
				"ShutdownRequested": true,
				"state":             "running",
			})).To(Succeed())

			Eventually(addDone, 3*time.Second).Should(Receive(BeNil()),
				"AddWorker must wait for the removal to finish instead of failing with \"worker already exists\"")
		})
	})
})

var _ = Describe("Shutdown while a collection runs", func() {
	It("stops the collector without waiting for its stop timeout", func() {
		recorder := newRecordingSentryLogger()
		collectionCount := atomic.Int64{}
		secondCollectionStarted := make(chan struct{})
		worker := &mockWorker{collectFunc: func(ctx context.Context) (fsmv2.ObservedState, error) {
			if collectionCount.Add(1) == 2 {
				close(secondCollectionStarted)
				<-ctx.Done()
				time.Sleep(300 * time.Millisecond)
			}

			return &supervisor.TestObservedState{ID: "test-worker", CollectedAt: time.Now()}, nil
		}}
		sup := newSupervisorWithWorkerAndLogger(worker, nil, supervisor.CollectorHealthConfig{}, recorder)
		_ = sup.Start(context.Background())

		Eventually(secondCollectionStarted, 10*time.Second).Should(BeClosed())

		shutdownStarted := time.Now()

		sup.Shutdown()

		Expect(time.Since(shutdownStarted)).To(BeNumerically("<", 3*time.Second),
			"Shutdown must not wait the collector's 5 s stop timeout for a collection that is running")
		Expect(recorder.sentryWarnEvents()).NotTo(ContainElement("collector_stopped"))
	})
})

// blockingExitAction runs until its context is cancelled, then takes cleanupTime to return.
type blockingExitAction struct {
	started     chan struct{}
	cleanupTime time.Duration
	returned    atomic.Bool
}

func (a *blockingExitAction) Name() string { return "blocking-exit-action" }

func (a *blockingExitAction) Execute(ctx context.Context, _ any) error {
	close(a.started)
	<-ctx.Done()
	time.Sleep(a.cleanupTime)
	a.returned.Store(true)

	return ctx.Err()
}

type blockingExitActionState struct {
	action *blockingExitAction
	sent   *atomic.Bool
}

func (blockingExitActionState) String() string { return "running" }

func (blockingExitActionState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s blockingExitActionState) Next(any) fsmv2.NextResult[any, any] {
	if s.sent.CompareAndSwap(false, true) {
		return fsmv2.NextResult[any, any]{State: s, Action: s.action, Reason: "start the action"}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running"}
}

var _ = Describe("umh-core's exit", func() {
	It("ends a parent and its child without a stop or a deletion", func() {
		cfg := newTreeConfig()
		registerTreeWorkerType(cfg, treeParentType, treeKindParent)
		registerTreeWorkerType(cfg, treeChildType, treeKindChild)
		cfg.setSpecs([]config.ChildSpec{treeChildSpec()})

		parentConfig := treeTickedParentConfig(newMockTriangularStore())
		parentConfig.TickInterval = 10 * time.Millisecond
		parent := newTreeRoot(treeParentType, "parent", parentConfig)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		_ = parent.Start(ctx)

		Eventually(func() int {
			child := treeChildOf(parent, treeChildName)
			if child == nil {
				return 0
			}

			return len(child.ListWorkers())
		}, 2*time.Second, 10*time.Millisecond).Should(Equal(1))

		parent.Shutdown()

		Expect(cfg.stopsOf("parent")).To(BeEmpty(), "the parent's worker ran its stop on the exit")
		Expect(cfg.stopsOf(treeChildName)).To(BeEmpty(), "the child's worker ran its stop on the exit")
	})

	It("cancels the running action and waits for it to return", func() {
		const workerType = "exitaction"

		action := &blockingExitAction{started: make(chan struct{}), cleanupTime: 200 * time.Millisecond}
		s := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:   workerType,
			Store:        supervisor.CreateTestTriangularStoreForWorkerType(workerType),
			Logger:       deps.NewNopFSMLogger(),
			TickInterval: 10 * time.Millisecond,
		})
		identity := deps.Identity{ID: "exit-action-worker", Name: "Exit Action Worker", WorkerType: workerType}
		Expect(s.AddWorker(identity, &supervisor.TestWorker{
			InitialState: blockingExitActionState{action: action, sent: &atomic.Bool{}},
		})).To(Succeed())

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		_ = s.Start(ctx)

		Eventually(action.started, 2*time.Second).Should(BeClosed())

		s.Shutdown()

		Expect(action.returned.Load()).To(BeTrue(), "Shutdown returned while the action still ran")
	})
})
