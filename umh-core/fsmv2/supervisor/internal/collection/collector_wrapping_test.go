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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

// ---------------------------------------------------------------------------
// Test types for collector wrapping
// ---------------------------------------------------------------------------

// testWrappingObservedState satisfies ObservedState and implements all duck-type
// setters used by wrapNewObservation. Type name ends in "ObservedState" so
// DeriveWorkerType produces "testwrapping"  -  matching the CSE collection name.
type testWrappingObservedState struct {
	CollectedAt         time.Time             `json:"collected_at"`
	CollectionStartedAt time.Time             `json:"collection_started_at"`
	State               string                `json:"state"`
	Metrics             deps.MetricsContainer `json:"metrics,omitempty"`
	ActionResults       []deps.ActionResult   `json:"last_action_results,omitempty"`
}

func (o testWrappingObservedState) GetTimestamp() time.Time { return o.CollectedAt }

func (o testWrappingObservedState) SetCollectedAt(t time.Time) fsmv2.ObservedState {
	o.CollectedAt = t

	return o
}

func (o testWrappingObservedState) SetCollectionStartedAt(t time.Time) fsmv2.ObservedState {
	o.CollectionStartedAt = t

	return o
}

func (o testWrappingObservedState) SetFrameworkMetrics(fm deps.FrameworkMetrics) fsmv2.ObservedState {
	o.Metrics.Framework = fm

	return o
}

func (o testWrappingObservedState) SetActionHistory(h []deps.ActionResult) fsmv2.ObservedState {
	o.ActionResults = h

	return o
}

func (o testWrappingObservedState) SetWorkerMetrics(m deps.Metrics) fsmv2.ObservedState {
	o.Metrics.Worker = m

	return o
}

func (o testWrappingObservedState) SetState(s string) fsmv2.ObservedState {
	o.State = s

	return o
}

// wrappingTestWorker implements Worker + DependencyProvider for testing
// the NewObservation collector wrapping path.
type wrappingTestWorker struct {
	baseDeps *deps.BaseDependencies
	observed fsmv2.ObservedState
}

func (w *wrappingTestWorker) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return w.observed, nil
}

func (w *wrappingTestWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *wrappingTestWorker) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

func (w *wrappingTestWorker) GetDependenciesAny() any {
	return w.baseDeps
}

// wrappingTestWorkerNoDeps implements Worker but NOT DependencyProvider.
type wrappingTestWorkerNoDeps struct {
	observed fsmv2.ObservedState
}

func (w *wrappingTestWorkerNoDeps) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return w.observed, nil
}

func (w *wrappingTestWorkerNoDeps) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *wrappingTestWorkerNoDeps) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

// wrappingTestWorkerStructDeps implements Worker + DependencyProvider but returns
// struct{}{} — a non-accessor value that fails the baseDepsAccessor type
// assertion. struct{}{} and nil fail the assertion identically, so the deps
// guard in wrapNewObservation skips step 5 (worker-metric accumulation) for this
// worker. Framework metrics and action history still reach its Observation
// because they are injected from the collector's locals before the guard.
type wrappingTestWorkerStructDeps struct {
	observed fsmv2.ObservedState
}

func (w *wrappingTestWorkerStructDeps) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return w.observed, nil
}

func (w *wrappingTestWorkerStructDeps) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *wrappingTestWorkerStructDeps) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

// GetDependenciesAny returns struct{}{}, the non-accessor value. This type
// implements DependencyProvider but its deps carry no framework state, so it
// must NOT satisfy baseDepsAccessor.
func (w *wrappingTestWorkerStructDeps) GetDependenciesAny() any {
	return struct{}{}
}

// wrappingTestWorkerDepsReader implements Worker + DependencyProvider with a real
// *BaseDependencies, and during CollectObservedState reads the pre-COS-written
// framework state and action history out of it into worker-authored fields.
// It is the GUARD fixture: it proves a worker that reads deps.GetFrameworkState()
// / deps.GetActionHistory() during collection actually sees the values the
// collector's Setters wrote before COS. Asserting on these worker-authored fields
// (not Observation.Metrics.Framework, which the collector fills from its own
// locals) is what makes a deleted Setter invocation visible.
type wrappingTestWorkerDepsReader struct {
	baseDeps *deps.BaseDependencies
	fmSeen   int64
	ahSeen   []deps.ActionResult
}

func (w *wrappingTestWorkerDepsReader) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	if fm := w.baseDeps.GetFrameworkState(); fm != nil {
		w.fmSeen = fm.TimeInCurrentStateMs
	}

	w.ahSeen = w.baseDeps.GetActionHistory()

	return testWrappingObservedState{}, nil
}

func (w *wrappingTestWorkerDepsReader) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
}

func (w *wrappingTestWorkerDepsReader) GetInitialState() fsmv2.State[any, any] {
	return &supervisor.TestState{}
}

func (w *wrappingTestWorkerDepsReader) GetDependenciesAny() any {
	return w.baseDeps
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func wrappingTestIdentity(id string) deps.Identity {
	return deps.Identity{ID: id, WorkerType: "testwrapping", Name: id}
}

func wrappingDesiredProvider() func() (fsmv2.DesiredState, error) {
	return func() (fsmv2.DesiredState, error) {
		return &config.DesiredState{BaseDesiredState: config.BaseDesiredState{}}, nil
	}
}

// newWrappingCollector builds a collector with the shared wrapping-test defaults
// (Hour interval so no background ticks fire; one synchronous tick runs via
// CollectFinalObservation, 3s timeout, no-op desired provider) and the given
// worker. The overrides closure sets the provider/setter fields under test.
// It returns the collector and the freshly created store so the caller can load
// the saved observation.
func newWrappingCollector(worker fsmv2.Worker, id deps.Identity, logger deps.FSMLogger, overrides func(*collection.CollectorConfig[testWrappingObservedState])) (*collection.Collector[testWrappingObservedState], *storage.TriangularStore) {
	store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")
	cfg := collection.CollectorConfig[testWrappingObservedState]{
		Worker:               worker,
		Identity:             id,
		WorkerMetrics:        metrics.ClaimWorkerMetrics(id.HierarchyPath),
		Store:                store,
		Logger:               logger,
		ObservationInterval:  time.Hour,
		ObservationTimeout:   3 * time.Second,
		DesiredStateProvider: wrappingDesiredProvider(),
	}

	overrides(&cfg)

	return collection.NewCollector[testWrappingObservedState](cfg), store
}

// runSyncTick starts the collector, runs one synchronous observation, and stops it.
func runSyncTick(ctx context.Context, coll *collection.Collector[testWrappingObservedState]) {
	Expect(coll.Start(ctx)).To(Succeed())
	defer coll.Stop(context.Background())
	Expect(coll.CollectFinalObservation(context.Background())).To(Succeed())
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

var _ = Describe("Collector post-COS wrapping", func() {
	var (
		ctx    context.Context
		cancel context.CancelFunc
	)

	BeforeEach(func() {
		ctx, cancel = context.WithCancel(context.Background())
	})

	AfterEach(func() {
		cancel()
	})

	Context("NewObservation worker (zero CollectedAt)", func() {
		It("should set CollectedAt, framework metrics, action history, and accumulated worker metrics", func() {
			identity := wrappingTestIdentity("wrap-test")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")

			// Pre-seed CSE with previous observation containing worker metrics.
			prevObs := testWrappingObservedState{
				CollectedAt: time.Now().Add(-time.Second),
				Metrics: deps.MetricsContainer{
					Worker: deps.Metrics{
						Counters: map[string]int64{"existing_counter": 10},
						Gauges:   map[string]float64{"old_gauge": 2.0},
					},
				},
			}
			_, err := storage.SaveObservedTyped[testWrappingObservedState](store, ctx, identity.ID, prevObs)
			Expect(err).ToNot(HaveOccurred())

			// Set up worker with real BaseDependencies.
			bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, identity)

			// Seed MetricsRecorder with current-tick data.
			bd.MetricsRecorder().IncrementCounter("existing_counter", 5)
			bd.MetricsRecorder().IncrementCounter("new_counter", 1)
			bd.MetricsRecorder().SetGauge("new_gauge", 3.14)

			expectedFM := &deps.FrameworkMetrics{TimeInCurrentStateMs: 42}
			expectedAH := []deps.ActionResult{{ActionType: "test-action", Success: true}}

			worker := &wrappingTestWorker{
				baseDeps: bd,
				observed: testWrappingObservedState{}, // Zero CollectedAt → triggers wrapping
			}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:                   worker,
				Identity:                 identity,
				WorkerMetrics:            metrics.ClaimWorkerMetrics(identity.HierarchyPath),
				Store:                    store,
				Logger:                   deps.NewNopFSMLogger(),
				ObservationInterval:      50 * time.Millisecond,
				ObservationTimeout:       3 * time.Second,
				DesiredStateProvider:     wrappingDesiredProvider(),
				FrameworkMetricsProvider: func() *deps.FrameworkMetrics { return expectedFM },
				FrameworkMetricsSetter:   func(fm *deps.FrameworkMetrics) { bd.SetFrameworkState(fm) },
				CollectionStartProvider:  func() (time.Time, []deps.ActionResult) { return time.Now(), expectedAH },
				ActionHistorySetter:      func(ah []deps.ActionResult) { bd.SetActionHistory(ah) },
				StateProvider:            func() string { return "running" },
			})

			err = c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Wait until collector writes an observation with accumulated metrics.
			Eventually(func() int64 {
				var loaded testWrappingObservedState
				if loadErr := store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded); loadErr != nil {
					return 0
				}

				return loaded.Metrics.Worker.Counters["existing_counter"]
			}, 2*time.Second, 50*time.Millisecond).Should(Equal(int64(15)))

			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded)).To(Succeed())

			// CollectedAt was set by wrapNewObservation.
			Expect(loaded.CollectedAt).ToNot(BeZero())

			// Framework metrics injected.
			Expect(loaded.Metrics.Framework.TimeInCurrentStateMs).To(Equal(int64(42)))

			// Action history injected.
			Expect(loaded.ActionResults).To(HaveLen(1))
			Expect(loaded.ActionResults[0].ActionType).To(Equal("test-action"))

			// Accumulated worker metrics:
			//   existing_counter: 10 (previous) + 5 (drain) = 15
			//   new_counter:       0 (no previous) + 1 (drain) = 1
			Expect(loaded.Metrics.Worker.Counters["new_counter"]).To(Equal(int64(1)))

			//   Gauges replace: new_gauge=3.14, old_gauge preserved from previous.
			Expect(loaded.Metrics.Worker.Gauges["new_gauge"]).To(Equal(3.14))
			Expect(loaded.Metrics.Worker.Gauges["old_gauge"]).To(Equal(2.0))

			// State injected by collector's SetState duck-type (separate from wrapping).
			Expect(loaded.State).To(Equal("running"))
		})
	})

	Context("WrapStatus worker (non-zero CollectedAt)", func() {
		It("should skip collector wrapping and preserve MetricsRecorder", func() {
			identity := wrappingTestIdentity("skip-test")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")

			bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, identity)
			bd.MetricsRecorder().IncrementCounter("recorder_counter", 5)

			worker := &wrappingTestWorker{
				baseDeps: bd,
				observed: testWrappingObservedState{
					CollectedAt: time.Now(), // Non-zero → wrapping skipped
					Metrics: deps.MetricsContainer{
						Worker: deps.Metrics{
							Counters: map[string]int64{"pre_wrapped": 100},
						},
					},
				},
			}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:               worker,
				Identity:             identity,
				WorkerMetrics:        metrics.ClaimWorkerMetrics(identity.HierarchyPath),
				Store:                store,
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: wrappingDesiredProvider(),
			})

			err := c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Wait for at least one save.
			Eventually(func() error {
				var loaded testWrappingObservedState

				return store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded)
			}, 2*time.Second, 50*time.Millisecond).Should(Succeed())

			// MetricsRecorder should NOT have been drained by the collector.
			drained := bd.MetricsRecorder().Drain()
			Expect(drained.Counters["recorder_counter"]).To(Equal(int64(5)))
		})
	})

	Context("Legacy worker (no duck-type setters)", func() {
		It("should run collection loop without panic", func() {
			worker := &supervisor.TestWorker{
				Observed: supervisor.CreateTestObservedStateWithID("legacy-worker"),
			}
			store := supervisor.CreateTestTriangularStore()

			c := collection.NewCollector[supervisor.TestObservedState](collection.CollectorConfig[supervisor.TestObservedState]{
				Worker:               worker,
				Identity:             supervisor.TestIdentity(),
				WorkerMetrics:        metrics.ClaimWorkerMetrics(supervisor.TestIdentity().HierarchyPath),
				Store:                store,
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: wrappingDesiredProvider(),
			})

			err := c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Let the collector run a few ticks. Legacy workers return
			// non-zero CollectedAt, so the zero-time gate never fires.
			// The collector loop must not panic.
			Eventually(c.IsRunning, 2*time.Second, 50*time.Millisecond).Should(BeTrue())
		})
	})

	Context("CSE read failure (no previous state)", func() {
		It("should start from empty metrics and drain correctly", func() {
			identity := wrappingTestIdentity("no-prev")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")
			// No pre-seeding  -  CSE load will fail.

			bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, identity)
			bd.MetricsRecorder().IncrementCounter("fresh_counter", 7)
			bd.MetricsRecorder().SetGauge("fresh_gauge", 1.5)

			worker := &wrappingTestWorker{
				baseDeps: bd,
				observed: testWrappingObservedState{}, // Zero CollectedAt
			}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:               worker,
				Identity:             identity,
				WorkerMetrics:        metrics.ClaimWorkerMetrics(identity.HierarchyPath),
				Store:                store,
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: wrappingDesiredProvider(),
				FrameworkMetricsProvider: func() *deps.FrameworkMetrics {
					return &deps.FrameworkMetrics{}
				},
				FrameworkMetricsSetter:  func(fm *deps.FrameworkMetrics) { bd.SetFrameworkState(fm) },
				CollectionStartProvider: func() (time.Time, []deps.ActionResult) { return time.Now(), nil },
				ActionHistorySetter:     func(ah []deps.ActionResult) { bd.SetActionHistory(ah) },
			})

			err := c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Metrics should come purely from the current drain.
			Eventually(func() int64 {
				var loaded testWrappingObservedState
				if loadErr := store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded); loadErr != nil {
					return 0
				}

				return loaded.Metrics.Worker.Counters["fresh_counter"]
			}, 2*time.Second, 50*time.Millisecond).Should(Equal(int64(7)))

			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded)).To(Succeed())
			Expect(loaded.Metrics.Worker.Gauges["fresh_gauge"]).To(Equal(1.5))
		})
	})

	Context("Empty MetricsRecorder", func() {
		It("should not panic and save observation with empty worker metrics", func() {
			identity := wrappingTestIdentity("empty-mr")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")

			bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, identity)
			// MetricsRecorder left empty  -  no IncrementCounter/SetGauge calls.

			worker := &wrappingTestWorker{
				baseDeps: bd,
				observed: testWrappingObservedState{}, // Zero CollectedAt
			}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:               worker,
				Identity:             identity,
				WorkerMetrics:        metrics.ClaimWorkerMetrics(identity.HierarchyPath),
				Store:                store,
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: wrappingDesiredProvider(),
				FrameworkMetricsProvider: func() *deps.FrameworkMetrics {
					return &deps.FrameworkMetrics{}
				},
				FrameworkMetricsSetter:  func(fm *deps.FrameworkMetrics) { bd.SetFrameworkState(fm) },
				CollectionStartProvider: func() (time.Time, []deps.ActionResult) { return time.Now(), nil },
				ActionHistorySetter:     func(ah []deps.ActionResult) { bd.SetActionHistory(ah) },
			})

			err := c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Should complete without panic and save a valid observation.
			Eventually(func() bool {
				var loaded testWrappingObservedState
				if loadErr := store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded); loadErr != nil {
					return false
				}

				return !loaded.CollectedAt.IsZero()
			}, 2*time.Second, 50*time.Millisecond).Should(BeTrue())
		})
	})

	Context("No DependencyProvider", func() {
		It("should set CollectedAt but skip metrics injection", func() {
			identity := wrappingTestIdentity("no-deps")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")

			worker := &wrappingTestWorkerNoDeps{
				observed: testWrappingObservedState{}, // Zero CollectedAt, no DependencyProvider
			}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:               worker,
				Identity:             identity,
				WorkerMetrics:        metrics.ClaimWorkerMetrics(identity.HierarchyPath),
				Store:                store,
				Logger:               deps.NewNopFSMLogger(),
				ObservationInterval:  50 * time.Millisecond,
				ObservationTimeout:   3 * time.Second,
				DesiredStateProvider: wrappingDesiredProvider(),
			})

			err := c.Start(ctx)
			Expect(err).ToNot(HaveOccurred())

			// CollectedAt should be set (wrapNewObservation step 1 succeeds).
			Eventually(func() bool {
				var loaded testWrappingObservedState
				if loadErr := store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded); loadErr != nil {
					return false
				}

				return !loaded.CollectedAt.IsZero()
			}, 2*time.Second, 50*time.Millisecond).Should(BeTrue())

			// Worker metrics should be empty (no DependencyProvider → no accumulation).
			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", identity.ID, &loaded)).To(Succeed())
			Expect(loaded.Metrics.Worker.Counters).To(BeEmpty())
			Expect(loaded.Metrics.Worker.Gauges).To(BeEmpty())
		})
	})

	// collectAndSaveObservedState captures framework metrics + action history
	// into locals and passes them into wrapNewObservation, which injects them
	// onto the Observation BEFORE the deps guard. The deps guard
	// (DependencyProvider -> baseDepsAccessor) gates ONLY step 5 (worker-metric
	// accumulation). The two pre-COS compound guards split: fetch when the
	// Provider != nil, set when the Setter != nil.
	//
	// Assertions (a)-(d) verify the injection and split-guard behavior; (e) is a
	// regression guard preserving the two distinct debug keys the deps guard
	// emits.
	Context("struct{}-deps worker gets framework metrics + action history; deps guard gates step 5; compound guard split; both debug keys preserved", func() {
		// (a) A struct{}-deps worker must receive framework metrics from the
		// collector's local, not from its deps (it has no MetricsRecorder). The
		// FrameworkMetricsSetter is also asserted to fire exactly once per tick, so
		// deleting the pre-COS Setter invocation silently redden this test.
		It("(a) injects framework metrics from the collector local onto a struct{}-deps worker", func() {
			id := wrappingTestIdentity("struct-deps-a")

			var fmSetterCalls int

			coll, store := newWrappingCollector(&wrappingTestWorkerStructDeps{observed: testWrappingObservedState{}}, id, deps.NewNopFSMLogger(), func(cfg *collection.CollectorConfig[testWrappingObservedState]) {
				cfg.FrameworkMetricsProvider = func() *deps.FrameworkMetrics { return &deps.FrameworkMetrics{TimeInCurrentStateMs: 987654} }
				cfg.FrameworkMetricsSetter = func(_ *deps.FrameworkMetrics) {
					fmSetterCalls++
				}
				cfg.StateProvider = func() string { return "running" }
			})
			runSyncTick(ctx, coll)

			Expect(fmSetterCalls).To(Equal(1),
				"(a) FrameworkMetricsSetter must be called exactly once per tick (the pre-COS write that feeds workers reading deps.GetFrameworkState())")

			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", id.ID, &loaded)).To(Succeed())
			Expect(loaded.Metrics.Framework.TimeInCurrentStateMs).To(Equal(int64(987654)),
				"(a) struct{}-deps worker must carry framework metrics from the collector's local, not from its deps")
		})

		// (b) A struct{}-deps worker must receive the drained action history
		// from the collector's local even when the Setter is nil (split guard:
		// fetch on Provider != nil alone).
		It("(b) injects action history from the collector local onto a struct{}-deps worker", func() {
			id := wrappingTestIdentity("struct-deps-b")

			coll, store := newWrappingCollector(&wrappingTestWorkerStructDeps{observed: testWrappingObservedState{}}, id, deps.NewNopFSMLogger(), func(cfg *collection.CollectorConfig[testWrappingObservedState]) {
				cfg.CollectionStartProvider = func() (time.Time, []deps.ActionResult) {
					return time.Now(), []deps.ActionResult{{ActionType: "test-action", Success: true}}
				}
				// ActionHistorySetter left nil: the split guard still fetches.
				cfg.StateProvider = func() string { return "running" }
			})
			runSyncTick(ctx, coll)

			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", id.ID, &loaded)).To(Succeed())
			Expect(loaded.ActionResults).To(HaveLen(1),
				"(b) struct{}-deps worker must carry the pre-COS-drained action history")
			Expect(loaded.ActionResults[0].ActionType).To(Equal("test-action"))
		})

		// (c) The split guard fetches on Provider != nil alone, so the provider
		// is invoked exactly once per tick even when the Setter is nil. A second
		// tick guards against cross-tick fetch suppression (e.g. a misguided
		// sync.Once that fetches only on tick 1).
		It("(c) calls CollectionStartProvider exactly once per tick when the Setter is nil", func() {
			id := wrappingTestIdentity("struct-deps-c")

			var ahCalls int

			coll, _ := newWrappingCollector(&wrappingTestWorkerStructDeps{observed: testWrappingObservedState{}}, id, deps.NewNopFSMLogger(), func(cfg *collection.CollectorConfig[testWrappingObservedState]) {
				cfg.CollectionStartProvider = func() (time.Time, []deps.ActionResult) {
					ahCalls++

					return time.Now(), []deps.ActionResult{{ActionType: "test-action", Success: true}}
				}
				// ActionHistorySetter left nil: fetch must still happen once.
				cfg.StateProvider = func() string { return "running" }
			})

			Expect(coll.Start(ctx)).To(Succeed())
			defer coll.Stop(context.Background())

			Expect(coll.CollectFinalObservation(context.Background())).To(Succeed())
			Expect(ahCalls).To(Equal(1),
				"(c) CollectionStartProvider must be called exactly once on the first tick (not zero, not re-fetched)")

			// Second tick: a cross-tick suppression regression (e.g. sync.Once)
			// would leave the count at 1 instead of 2.
			Expect(coll.CollectFinalObservation(context.Background())).To(Succeed())
			Expect(ahCalls).To(Equal(2),
				"(c) CollectionStartProvider must be called exactly once per tick across ticks (no cross-tick suppression)")
		})

		// (d) Framework metrics reach the Observation when the
		// FrameworkMetricsProvider is set but the Setter is nil (split guard:
		// fetch on Provider != nil alone).
		It("(d) puts framework metrics on the Observation when FrameworkMetricsSetter is nil", func() {
			id := wrappingTestIdentity("split-guard")

			coll, store := newWrappingCollector(&wrappingTestWorkerStructDeps{observed: testWrappingObservedState{}}, id, deps.NewNopFSMLogger(), func(cfg *collection.CollectorConfig[testWrappingObservedState]) {
				cfg.FrameworkMetricsProvider = func() *deps.FrameworkMetrics { return &deps.FrameworkMetrics{TimeInCurrentStateMs: 111222} }
				// FrameworkMetricsSetter left nil: the split-guard case.
				cfg.StateProvider = func() string { return "running" }
			})
			runSyncTick(ctx, coll)

			var loaded testWrappingObservedState
			Expect(store.LoadObservedTyped(ctx, "testwrapping", id.ID, &loaded)).To(Succeed())
			Expect(loaded.Metrics.Framework.TimeInCurrentStateMs).To(Equal(int64(111222)),
				"(d) a collector with FrameworkMetricsProvider set but FrameworkMetricsSetter nil must still put framework metrics on the Observation (split-guard)")
		})

		// (e) Regression guard: the deps guard still emits its two distinct
		// debug keys — no_dependency_provider for a worker without
		// DependencyProvider, and no_base_deps_accessor for a struct{}-deps
		// worker. These keys must survive the guard relocation.
		It("(e) preserves both deps-guard debug keys", func() {
			// key 1: worker without DependencyProvider emits no_dependency_provider.
			noProvLogger := &severityCapturingLogger{}
			noProvID := wrappingTestIdentity("no-provider")

			noProvColl, _ := newWrappingCollector(&wrappingTestWorkerNoDeps{observed: testWrappingObservedState{}}, noProvID, noProvLogger, func(*collection.CollectorConfig[testWrappingObservedState]) {})
			runSyncTick(ctx, noProvColl)

			Expect(noProvLogger.has("debug", "wrap_new_observation_no_dependency_provider")).To(BeTrue(),
				"(e) a worker without DependencyProvider must emit the wrap_new_observation_no_dependency_provider debug key")

			// key 2: struct{}-deps worker emits no_base_deps_accessor.
			structDepsLogger := &severityCapturingLogger{}
			structDepsID := wrappingTestIdentity("struct-deps-e")

			structDepsColl, _ := newWrappingCollector(&wrappingTestWorkerStructDeps{observed: testWrappingObservedState{}}, structDepsID, structDepsLogger, func(cfg *collection.CollectorConfig[testWrappingObservedState]) {
				cfg.StateProvider = func() string { return "running" }
			})
			runSyncTick(ctx, structDepsColl)

			Expect(structDepsLogger.has("debug", "wrap_new_observation_no_base_deps_accessor")).To(BeTrue(),
				"(e) the struct{}-deps worker must emit the wrap_new_observation_no_base_deps_accessor debug key")
		})
	})

	Context("pre-COS write reaches a worker that reads deps during COS (GUARD)", func() {
		It("makes deps.GetFrameworkState and deps.GetActionHistory readable as worker-authored state during CollectObservedState", func() {
			id := wrappingTestIdentity("precos")
			store := supervisor.CreateTestTriangularStoreForWorkerType("testwrapping")

			bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, id)
			worker := &wrappingTestWorkerDepsReader{baseDeps: bd}

			c := collection.NewCollector[testWrappingObservedState](collection.CollectorConfig[testWrappingObservedState]{
				Worker:                   worker,
				Identity:                 id,
				WorkerMetrics:            metrics.ClaimWorkerMetrics(id.HierarchyPath),
				Store:                    store,
				Logger:                   deps.NewNopFSMLogger(),
				ObservationInterval:      time.Hour,
				ObservationTimeout:       3 * time.Second,
				DesiredStateProvider:     wrappingDesiredProvider(),
				FrameworkMetricsProvider: func() *deps.FrameworkMetrics { return &deps.FrameworkMetrics{TimeInCurrentStateMs: 987654} },
				FrameworkMetricsSetter:   func(fm *deps.FrameworkMetrics) { bd.SetFrameworkState(fm) },
				CollectionStartProvider: func() (time.Time, []deps.ActionResult) {
					return time.Now(), []deps.ActionResult{{ActionType: "precos-action", Success: true}}
				},
				ActionHistorySetter: func(ah []deps.ActionResult) { bd.SetActionHistory(ah) },
			})
			runSyncTick(ctx, c)

			// Assert on the worker's own read of the pre-COS write, not on
			// Observation.Metrics.Framework (which the post-change collector fills
			// from its locals, so it stays green even if the Setter were deleted).
			// This is what makes a deleted Setter invocation visible.
			Expect(worker.fmSeen).To(Equal(int64(987654)),
				"pre-COS FrameworkMetricsSetter write must be readable via deps.GetFrameworkState() during COS")
			Expect(worker.ahSeen).To(HaveLen(1))
			Expect(worker.ahSeen[0].ActionType).To(Equal("precos-action"),
				"pre-COS ActionHistorySetter write must be readable via deps.GetActionHistory() during COS")
		})
	})
})
