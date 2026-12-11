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

package collection_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

var _ = Describe("Collector", func() {
	Context("when starting collector", func() {
		It("should start observation loop", func() {
			worker := &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Should be running
			Expect(collector.IsRunning()).To(BeTrue())

			// Clean shutdown
			cancel()
			Eventually(collector.IsRunning, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})
	})

	Context("when triggering immediate collection", func() {
		It("should signal observation loop to collect immediately", func() {
			worker := &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())
			Expect(collector.IsRunning()).To(BeTrue())

			collector.TriggerNow()

			Expect(collector.IsRunning()).To(BeTrue())

			cancel()
			Eventually(collector.IsRunning, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})
	})

	Context("when goroutine doesn't exit during TriggerNow (invariant I6 violation)", func() {
		It("should panic with clear message", func() {
			collector := &testCollectorWithHangingLoop{}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			time.Sleep(50 * time.Millisecond)

			Expect(func() {
				collector.TriggerNow()
			}).To(Panic())
		})
	})

	Context("Invariant I8: Collector lifecycle validation", func() {
		It("should panic when built without a WorkerMetrics handle", func() {
			Expect(func() {
				collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
					Worker:              &supervisor.TestWorker{},
					Identity:            supervisor.TestIdentity(),
					Store:               supervisor.CreateTestTriangularStore(),
					Logger:              deps.NewNopFSMLogger(),
					ObservationInterval: 1 * time.Second,
					ObservationTimeout:  3 * time.Second,
				})
			}).To(PanicWith("NewCollector: WorkerMetrics cannot be nil"))
		})

		It("should panic when Start() is called twice", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			time.Sleep(50 * time.Millisecond)

			Expect(func() {
				_ = collector.Start(ctx)
			}).To(PanicWith(ContainSubstring("collector already started")))

			cancel()
			time.Sleep(100 * time.Millisecond)
		})

		It("should handle TriggerNow() gracefully when called before Start()", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			// Should not panic - logs error and returns
			collector.TriggerNow()
		})

		It("should handle Stop() gracefully when called before Start()", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			// Should not panic - logs warning and returns
			ctx := context.Background()
			collector.Stop(ctx)

			// Collector should still be in created state (not running)
			Expect(collector.IsRunning()).To(BeFalse())
		})

		It("should return false from IsRunning() before Start()", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			Expect(collector.IsRunning()).To(BeFalse())
		})

		It("should track lifecycle correctly through normal flow", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			Expect(collector.IsRunning()).To(BeFalse())

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			Expect(collector.IsRunning()).To(BeTrue())

			cancel()
			Eventually(collector.IsRunning, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})
	})

	Context("when calling Restart()", func() {
		It("should stop and restart the collector goroutine", func() {
			worker := &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())
			Expect(collector.IsRunning()).To(BeTrue())

			// Restart should stop and start the collector goroutine
			collector.Restart()

			// After restart, collector should still be running
			Expect(collector.IsRunning()).To(BeTrue())

			// TriggerNow should still work after Restart
			collector.TriggerNow()
			Expect(collector.IsRunning()).To(BeTrue())

			cancel()
			Eventually(collector.IsRunning, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})

		It("accepts TriggerNow calls while Restart replaces the observation loop (checked by the race detector)", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			Expect(collector.Start(ctx)).To(Succeed())

			triggering := make(chan struct{})
			triggerDone := make(chan struct{})

			go func() {
				defer close(triggerDone)

				for {
					select {
					case <-triggering:
						return
					default:
						collector.TriggerNow()
					}
				}
			}()

			for range 5 {
				collector.Restart()
			}

			close(triggering)
			<-triggerDone

			Expect(collector.IsRunning()).To(BeTrue())
		})

		It("accepts TriggerNow calls during a hung collection while Restart replaces the observation loop (checked by the race detector)", func() {
			collecting := make(chan struct{}, 1)
			worker := &supervisor.TestWorker{CollectFunc: func(ctx context.Context) (fsmv2.ObservedState, error) {
				select {
				case collecting <- struct{}{}:
				default:
				}

				<-ctx.Done()

				return nil, ctx.Err()
			}}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 10 * time.Millisecond,
				ObservationTimeout:  3 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					return &supervisor.TestDesiredState{}, nil
				},
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			Expect(collector.Start(ctx)).To(Succeed())
			Eventually(collecting, 2*time.Second).Should(Receive())

			go func() {
				collector.TriggerNow()
				collector.TriggerNow()
			}()

			// No synchronisation with the trigger goroutine: a happens-before edge would hide the race.
			time.Sleep(50 * time.Millisecond)
			collector.Restart()

			Expect(collector.IsRunning()).To(BeTrue())
		})

		It("should handle Restart() gracefully when called before Start()", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			// Should not panic - logs error and returns
			collector.Restart()
		})

		It("keeps the loop Restart started running and stoppable after the outlived loop exits", func() {
			logger := &recordingLogger{}
			collectionStarted := make(chan struct{})
			releaseCollection := make(chan struct{})

			var startedOnce sync.Once

			worker := &supervisor.TestWorker{
				CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
					startedOnce.Do(func() { close(collectionStarted) })
					<-releaseCollection

					return supervisor.CreateTestObservedStateWithID("test-worker"), nil
				},
			}
			collector := collection.NewCollector[*supervisor.TestObservedState](collection.CollectorConfig[*supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              logger,
				ObservationInterval: time.Hour,
				ObservationTimeout:  5 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					return &supervisor.TestDesiredState{}, nil
				},
			})

			Expect(collector.Start(context.Background())).To(Succeed())
			collector.TriggerNow()
			Eventually(collectionStarted).Should(BeClosed())

			collector.Restart()
			close(releaseCollection)

			Eventually(func() bool {
				return logger.logged("collector_loop_stopped", deps.Bool("superseded_by_restart", true))
			}).Should(BeTrue(), "the outlived loop did not exit")
			Expect(collector.IsRunning()).To(BeTrue())

			collector.Stop(context.Background())

			Expect(collector.IsRunning()).To(BeFalse())
			Eventually(func() bool {
				return logger.logged("collector_loop_stopped", deps.Bool("superseded_by_restart", false))
			}).Should(BeTrue(), "the loop Restart started did not exit")
		})

		It("keeps the action results for a loop that waited behind the outlived loop longer than the observation timeout", func() {
			const observationTimeout = 100 * time.Millisecond

			collectionStarted := make(chan struct{})
			releaseCollection := make(chan struct{})
			historySeenByNextCollection := make(chan []deps.ActionResult, 1)

			var (
				collections          atomic.Int32
				historyMu            sync.Mutex
				recorded             []deps.ActionResult
				historyGivenToWorker atomic.Pointer[[]deps.ActionResult]
			)

			worker := &supervisor.TestWorker{
				CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
					if collections.Add(1) == 1 {
						close(collectionStarted)
						<-releaseCollection
					} else {
						historySeenByNextCollection <- *historyGivenToWorker.Load()
					}

					return supervisor.CreateTestObservedStateWithID("test-worker"), nil
				},
			}
			collector := collection.NewCollector[*supervisor.TestObservedState](collection.CollectorConfig[*supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: time.Hour,
				ObservationTimeout:  observationTimeout,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					return &supervisor.TestDesiredState{}, nil
				},
				CollectionStartProvider: func() (time.Time, []deps.ActionResult) {
					historyMu.Lock()
					defer historyMu.Unlock()

					drained := recorded
					recorded = nil

					return time.Now(), drained
				},
				ActionHistorySetter: func(history []deps.ActionResult) {
					historyGivenToWorker.Store(&history)
				},
			})

			Expect(collector.Start(context.Background())).To(Succeed())
			collector.TriggerNow()
			Eventually(collectionStarted).Should(BeClosed())

			collector.Restart()

			actionResult := deps.ActionResult{ActionType: "finished-action", Timestamp: time.Now(), Success: true}

			historyMu.Lock()
			recorded = []deps.ActionResult{actionResult}
			historyMu.Unlock()

			collector.TriggerNow()
			time.Sleep(3 * observationTimeout)
			close(releaseCollection)

			Eventually(historySeenByNextCollection).Should(Receive(ConsistOf(actionResult)),
				"the loop Restart started dropped the action results it drained")

			collector.Stop(context.Background())
		})

		It("does not complete while a TriggerNow that started before it is still sending", func() {
			logger := &pausingLogger{
				pauseMessage: "collector_trigger_now_requested",
				reached:      make(chan struct{}),
				release:      make(chan struct{}),
			}
			collector := collection.NewCollector[*supervisor.TestObservedState](collection.CollectorConfig[*supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              logger,
				ObservationInterval: time.Hour,
				ObservationTimeout:  5 * time.Second,
			})
			Expect(collector.Start(context.Background())).To(Succeed())

			triggerDone := make(chan struct{})

			go func() {
				collector.TriggerNow()
				close(triggerDone)
			}()

			Eventually(logger.reached).Should(BeClosed())

			restartDone := make(chan struct{})

			go func() {
				collector.Restart()
				close(restartDone)
			}()

			Eventually(func() bool {
				return logger.logged("collector_restart_starting")
			}).Should(BeTrue())
			Consistently(restartDone, 200*time.Millisecond).ShouldNot(BeClosed())

			close(logger.release)
			Eventually(triggerDone).Should(BeClosed())
			Eventually(restartDone).Should(BeClosed())

			collector.Stop(context.Background())
		})

		It("rejects a Restart call before Start while Start runs (checked by the race detector)", func() {
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              &supervisor.TestWorker{},
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			go collector.Restart()

			// No synchronisation with the Restart goroutine: a happens-before edge would hide the race.
			time.Sleep(50 * time.Millisecond)
			Expect(collector.Start(ctx)).To(Succeed())

			defer collector.Stop(context.Background())

			Eventually(collector.IsRunning, time.Second).Should(BeTrue())
		})
	})

	Context("when context is cancelled during collection", func() {
		// select picks a ready case at random, so each entry repeats the run until
		// a loop that collects on a pending trigger fails with near certainty
		DescribeTable("does not drain the action history again after the loop's context is cancelled",
			func(observationInterval time.Duration, queueSecondCollection func(*collection.Collector[*supervisor.TestObservedState])) {
				for range 50 {
					var actionHistoryDrains atomic.Int32

					collectionStarted := make(chan struct{})

					var startedOnce sync.Once

					worker := &supervisor.TestWorker{
						CollectFunc: func(ctx context.Context) (fsmv2.ObservedState, error) {
							startedOnce.Do(func() { close(collectionStarted) })
							<-ctx.Done()

							return nil, ctx.Err()
						},
					}
					collector := collection.NewCollector[*supervisor.TestObservedState](collection.CollectorConfig[*supervisor.TestObservedState]{
						Worker:              worker,
						Identity:            supervisor.TestIdentity(),
						WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
						Store:               supervisor.CreateTestTriangularStore(),
						Logger:              deps.NewNopFSMLogger(),
						ObservationInterval: observationInterval,
						ObservationTimeout:  5 * time.Second,
						DesiredStateProvider: func() (fsmv2.DesiredState, error) {
							return &supervisor.TestDesiredState{}, nil
						},
						CollectionStartProvider: func() (time.Time, []deps.ActionResult) {
							actionHistoryDrains.Add(1)

							return time.Now(), nil
						},
					})

					Expect(collector.Start(context.Background())).To(Succeed())
					collector.TriggerNow()
					Eventually(collectionStarted).Should(BeClosed())

					queueSecondCollection(collector)
					collector.Stop(context.Background())

					Expect(actionHistoryDrains.Load()).To(Equal(int32(1)))
				}
			},
			Entry("with a TriggerNow pending", time.Hour, func(collector *collection.Collector[*supervisor.TestObservedState]) {
				collector.TriggerNow()
			}),
			Entry("with a ticker tick pending", time.Millisecond, func(_ *collection.Collector[*supervisor.TestObservedState]) {
				time.Sleep(5 * time.Millisecond)
			}),
		)

		It("does not collect when its context is cancelled while it waits for a running collection", func() {
			var actionHistoryDrains atomic.Int32

			logger := &recordingLogger{}

			collectionStarted := make(chan struct{})
			releaseCollection := make(chan struct{})

			var startedOnce sync.Once

			worker := &supervisor.TestWorker{
				CollectFunc: func(_ context.Context) (fsmv2.ObservedState, error) {
					startedOnce.Do(func() { close(collectionStarted) })
					<-releaseCollection

					return supervisor.CreateTestObservedStateWithID("test-worker"), nil
				},
			}
			collector := collection.NewCollector[*supervisor.TestObservedState](collection.CollectorConfig[*supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              logger,
				ObservationInterval: time.Hour,
				ObservationTimeout:  5 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					return &supervisor.TestDesiredState{}, nil
				},
				CollectionStartProvider: func() (time.Time, []deps.ActionResult) {
					actionHistoryDrains.Add(1)

					return time.Now(), nil
				},
			})
			Expect(collector.Start(context.Background())).To(Succeed())

			finalObservationDone := make(chan struct{})

			go func() {
				_ = collector.CollectFinalObservation(context.Background())

				close(finalObservationDone)
			}()

			Eventually(collectionStarted).Should(BeClosed())

			collector.TriggerNow()
			Eventually(func() bool {
				return logger.logged("collector_restart_triggered")
			}).Should(BeTrue())

			alreadyCancelled, cancel := context.WithCancel(context.Background())
			cancel()
			collector.Stop(alreadyCancelled)

			close(releaseCollection)
			Eventually(finalObservationDone).Should(BeClosed())
			Eventually(collector.IsRunning).Should(BeFalse())

			Expect(actionHistoryDrains.Load()).To(Equal(int32(1)))
		})

		It("should stop gracefully and mark as not running", func() {
			worker := &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 50 * time.Millisecond, // Short interval for fast test
				ObservationTimeout:  1 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Verify running before cancelling
			Expect(collector.IsRunning()).To(BeTrue())

			// Cancel context while collection loop is running
			cancel()

			// Collector should stop within reasonable time
			Eventually(func() bool {
				return collector.IsRunning()
			}, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})

		It("should skip COS when context is cancelled after desired state load", func() {
			cosCalled := &atomic.Bool{}
			worker := &cosTrackingWorker{called: cosCalled}

			var cancelCollector context.CancelFunc

			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 50 * time.Millisecond,
				ObservationTimeout:  5 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					// Cancel context inside DesiredStateProvider  -  after desired
					// state is loaded but before the framework ctx check.
					if cancelCollector != nil {
						cancelCollector()
					}

					return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
				},
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelCollector = cancel

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Wait for the cancellation triggered inside DesiredStateProvider to
			// stop the collector loop instead of relying on a fixed sleep.
			Eventually(func() bool {
				return collector.IsRunning()
			}, 2*time.Second, 25*time.Millisecond).Should(BeFalse())

			// COS should NOT have been called  -  the framework ctx check caught the cancellation.
			Expect(cosCalled.Load()).To(BeFalse())
		})

		It("should handle immediate cancellation after start", func() {
			worker := &supervisor.TestWorker{Observed: supervisor.CreateTestObservedStateWithID("test-worker")}
			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              worker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 1 * time.Second,
				ObservationTimeout:  3 * time.Second,
			})

			ctx, cancel := context.WithCancel(context.Background())

			err := collector.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Cancel immediately after start (before first collection completes)
			cancel()

			// Collector should stop gracefully
			Eventually(func() bool {
				return collector.IsRunning()
			}, 2*time.Second, 50*time.Millisecond).Should(BeFalse())
		})
	})

	Describe("DesiredStateProvider transient error (non-ErrNoDesiredState)", func() {
		It("skips the cycle and keeps the collector running", func() {
			// Regression lock for the Sentry-flooding fix: a transient store
			// error (timeout, deserialization failure) must NOT be propagated
			// back to the outer observationLoop, which fires SentryError on
			// every non-nil error return (~1/s/worker). Instead the cycle is
			// skipped and the provider is retried on the next tick.
			transientErr := errors.New("store timeout")
			var providerCallCount atomic.Int32

			trackedWorker := &cosTrackingWorker{called: &atomic.Bool{}}

			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:              trackedWorker,
				Identity:            supervisor.TestIdentity(),
				WorkerMetrics:       metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:               supervisor.CreateTestTriangularStore(),
				Logger:              deps.NewNopFSMLogger(),
				ObservationInterval: 50 * time.Millisecond,
				ObservationTimeout:  1 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) {
					providerCallCount.Add(1)

					return nil, transientErr
				},
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			Expect(collector.Start(ctx)).To(Succeed())
			Expect(collector.IsRunning()).To(BeTrue())

			// Allow multiple ticks to fire.
			time.Sleep(200 * time.Millisecond)

			// Collector must still be running — the error is not fatal.
			Expect(collector.IsRunning()).To(BeTrue())

			// COS must not have been called — collection was skipped each cycle.
			Expect(trackedWorker.called.Load()).To(BeFalse())

			// Provider must have been called on multiple ticks (cycle retries each tick).
			Expect(providerCallCount.Load()).To(BeNumerically(">", 1))
		})
	})

	Describe("typed desired-state handoff (post-P1.5c)", func() {
		It("passes DesiredStateProvider's typed value into CollectObservedState verbatim", func() {
			// Locks the contract that replaced the pre-P1.5c duck-typed
			// observedDesiredState injection: the collector must pass the
			// same typed DesiredState pointer the DesiredStateProvider
			// returned to CollectObservedState, so workers can ExtractConfig
			// from it without a separate plumbing path.
			expected := &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}
			cosCalled := &atomic.Bool{}
			worker := &desiredCapturingWorker{called: cosCalled}

			collector := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:               worker,
				Identity:             supervisor.TestIdentity(),
				WorkerMetrics:        metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:                supervisor.CreateTestTriangularStore(),
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: func() (fsmv2.DesiredState, error) { return expected, nil },
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			Expect(collector.Start(ctx)).To(Succeed())

			Eventually(func() bool { return cosCalled.Load() }, 2*time.Second, 25*time.Millisecond).Should(BeTrue())

			got := worker.gotDesired.Load()
			Expect(got).NotTo(BeNil(), "collector must pass non-nil typed DesiredState into CollectObservedState")
			gotTyped, ok := got.(fsmv2.DesiredState)
			Expect(ok).To(BeTrue(), "captured value must satisfy fsmv2.DesiredState; collector must not box-and-unbox the type")
			Expect(gotTyped).To(BeIdenticalTo(fsmv2.DesiredState(expected)),
				"collector must hand the worker the same DesiredState pointer the provider returned")
		})
	})
})

type testCollectorWithHangingLoop struct {
	collection.Collector[supervisor.TestObservedState]
	parentCtx     context.Context
	ctx           context.Context
	cancel        context.CancelFunc
	goroutineDone chan struct{}
}

func (c *testCollectorWithHangingLoop) Start(ctx context.Context) error {
	c.parentCtx = ctx
	c.ctx, c.cancel = context.WithCancel(ctx)
	c.goroutineDone = make(chan struct{})

	go func() {
		select {}
	}()

	return nil
}

func (c *testCollectorWithHangingLoop) IsRunning() bool {
	return true
}

func (c *testCollectorWithHangingLoop) TriggerNow() {
	if c.cancel != nil {
		c.cancel()
	}

	done := c.goroutineDone
	parentCtx := c.parentCtx

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		panic("Invariant I6 violated: observation loop goroutine did not exit after context cancellation within grace period (5s). This indicates the Worker does not properly handle context cancellation.")
	}

	_ = c.Start(parentCtx)
}

// cosTrackingWorker records whether CollectObservedState was called.
// Used to verify the framework-level ctx.Done() check in the collector.
type cosTrackingWorker struct {
	called *atomic.Bool
}

func (w *cosTrackingWorker) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	w.called.Store(true)

	return supervisor.CreateTestObservedStateWithID("cos-tracking"), nil
}

// desiredCapturingWorker records the typed DesiredState pointer value the
// collector passes into CollectObservedState. Used by the typed-handoff
// regression spec  -  replaces the duck-typed observedDesiredState injection
// test that was removed in P1.5c Row 1. Locks the contract that the
// collector hands the worker the same DesiredState the DesiredStateProvider
// produced, so the worker can ExtractConfig from it directly.
type desiredCapturingWorker struct {
	gotDesired atomic.Value // holds fsmv2.DesiredState
	called     *atomic.Bool
}

func (w *desiredCapturingWorker) CollectObservedState(_ context.Context, desired fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	w.gotDesired.Store(desired)
	w.called.Store(true)

	return supervisor.CreateTestObservedStateWithID("desired-capture"), nil
}

func (w *desiredCapturingWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *desiredCapturingWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

func (w *cosTrackingWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *cosTrackingWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

type loggedMessage struct {
	msg    string
	fields []deps.Field
}

// recordingLogger keeps every Debug and Info message with its fields.
type recordingLogger struct {
	mu       sync.Mutex
	messages []loggedMessage
}

func (l *recordingLogger) Debug(msg string, fields ...deps.Field) {
	l.record(msg, fields)
}

func (l *recordingLogger) Info(msg string, fields ...deps.Field) {
	l.record(msg, fields)
}

func (l *recordingLogger) SentryWarn(_ deps.Feature, _ string, _ string, _ ...deps.Field) {}

func (l *recordingLogger) SentryError(_ deps.Feature, _ string, _ error, _ string, _ ...deps.Field) {}

func (l *recordingLogger) With(_ ...deps.Field) deps.FSMLogger { return l }

func (l *recordingLogger) record(msg string, fields []deps.Field) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.messages = append(l.messages, loggedMessage{msg: msg, fields: fields})
}

// logged reports whether msg was logged with every field in wanted.
func (l *recordingLogger) logged(msg string, wanted ...deps.Field) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, message := range l.messages {
		if message.msg == msg && containsFields(message.fields, wanted) {
			return true
		}
	}

	return false
}

func containsFields(fields []deps.Field, wanted []deps.Field) bool {
	for _, want := range wanted {
		if !slices.Contains(fields, want) {
			return false
		}
	}

	return true
}

// pausingLogger records like recordingLogger and blocks the first Debug call with pauseMessage until release is closed.
type pausingLogger struct {
	recordingLogger

	pauseMessage string
	reached      chan struct{}
	release      chan struct{}
	reachedOnce  sync.Once
}

func (l *pausingLogger) Debug(msg string, fields ...deps.Field) {
	l.record(msg, fields)

	if msg != l.pauseMessage {
		return
	}

	l.reachedOnce.Do(func() {
		close(l.reached)
		<-l.release
	})
}

func (l *pausingLogger) With(_ ...deps.Field) deps.FSMLogger { return l }
