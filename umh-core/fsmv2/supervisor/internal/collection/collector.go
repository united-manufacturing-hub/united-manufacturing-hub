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

package collection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/panicutil"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

type collectorState int

const (
	collectorStateCreated collectorState = iota
	collectorStateRunning
	collectorStateStopped
)

// String returns a human-readable name for the collector state.
func (s collectorState) String() string {
	switch s {
	case collectorStateCreated:
		return "created"
	case collectorStateRunning:
		return "running"
	case collectorStateStopped:
		return "stopped"
	default:
		return fmt.Sprintf("unknown(%d)", s)
	}
}

// CollectorConfig provides configuration for observation data collection.
// The type parameter TObserved represents the observed state type for this collector.
type CollectorConfig[TObserved any] struct {
	Worker                    fsmv2.Worker
	Store                     storage.TriangularStoreInterface
	Logger                    deps.FSMLogger
	StateProvider             func() string // Returns current FSM state name (injected by supervisor)
	ShutdownRequestedProvider func() bool   // Returns current shutdown requested status (injected by supervisor)
	// ChildrenCountsProvider is the legacy two-int interface. New workers should
	// consume ChildrenView instead and read HealthyCount / UnhealthyCount as fields.
	// The collector still calls both setters during migration; counts agree because
	// ChildrenView derives them from the same per-child Phase.
	ChildrenCountsProvider func() (healthy int, unhealthy int)
	// ChildrenViewProvider returns the full ChildrenView snapshot for parent
	// workers that need per-child detail.
	ChildrenViewProvider func() config.ChildrenView
	// FrameworkMetricsProvider returns current framework metrics from supervisor.
	// Called before collection; the value is captured into a collector local and
	// injected onto the Observation in wrapNewObservation, so this must be set for
	// any worker that needs framework metrics on its Observation. The provider
	// captures workerCtx and acquires RLock when called (thread-safe).
	FrameworkMetricsProvider func() *deps.FrameworkMetrics
	// FrameworkMetricsSetter writes the captured framework metrics into worker
	// dependencies before CollectObservedState, so a worker can read
	// deps.GetFrameworkState() during collection. It does not feed the Observation
	// injection, which uses the same collector local. Invoked only when the
	// Provider is also set.
	FrameworkMetricsSetter func(*deps.FrameworkMetrics)
	// CollectionStartProvider returns the collection's start time and the action
	// results recorded before it, taken in one step so that no result is recorded
	// between them. The results are injected onto the Observation in
	// wrapNewObservation, so this must be set for any worker that needs action
	// history on its Observation. Without it the start time is time.Now().
	CollectionStartProvider func() (startedAt time.Time, actionHistory []deps.ActionResult)
	// ActionHistorySetter writes the captured action history into worker
	// dependencies before CollectObservedState, so a worker can read
	// deps.GetActionHistory() during collection. It does not feed the Observation
	// injection, which uses the same collector local. Invoked only when
	// CollectionStartProvider is also set.
	ActionHistorySetter func([]deps.ActionResult)
	// DesiredStateProvider returns the current desired state from the CSE store.
	// Called BEFORE CollectObservedState so workers can access configuration
	// (target IP, port, etc.) without workarounds. Returns (nil, fsmv2.ErrNoDesiredState)
	// when no desired state exists yet; collection is skipped entirely so workers are
	// guaranteed to always receive a non-nil desired state.
	DesiredStateProvider func() (fsmv2.DesiredState, error)
	// WorkerMetrics exports the worker's metrics after each saved observation. Required.
	WorkerMetrics       *metrics.WorkerMetricsHandle
	Identity            deps.Identity
	ObservationInterval time.Duration
	ObservationTimeout  time.Duration
	EnableTraceLogging  bool // Whether to emit verbose per-collection logs
}

// Collector manages the observation loop lifecycle and data collection.
// The type parameter TObserved represents the observed state type for this collector.
type Collector[TObserved any] struct {
	ctx           context.Context
	parentCtx     context.Context
	cancel        context.CancelFunc
	goroutineDone chan struct{}
	restartChan   chan struct{}
	config        CollectorConfig[TObserved]
	state         collectorState
	mu            sync.RWMutex
	collectionMu  sync.Mutex // Serializes collectAndSaveObservedState between observation loop and CollectFinalObservation
	running       bool
}

// NewCollector creates a new collector with the given configuration.
// The type parameter TObserved is inferred from the config parameter.
func NewCollector[TObserved any](config CollectorConfig[TObserved]) *Collector[TObserved] {
	if config.WorkerMetrics == nil {
		panic("NewCollector: WorkerMetrics cannot be nil")
	}

	return &Collector[TObserved]{
		config:      config,
		state:       collectorStateCreated,
		restartChan: make(chan struct{}, 1),
	}
}

// logTrace logs a structured message only when trace logging is enabled.
// Used for per-collection verbose logs to reduce noise at scale.
func (c *Collector[TObserved]) logTrace(msg string, fields ...deps.Field) {
	if c.config.EnableTraceLogging {
		c.config.Logger.Debug(msg, fields...)
	}
}

// Start launches the observation loop in a goroutine.
// The loop runs until the context is cancelled.
func (c *Collector[TObserved]) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == collectorStateRunning {
		panic("Invariant I8 violated: collector already started. Collector.Start() must not be called twice. Check lifecycle management in supervisor code.")
	}

	c.config.Logger.Debug("collector_starting",
		deps.String("from_state", c.state.String()),
		deps.String("to_state", "running"))

	c.state = collectorStateRunning
	c.parentCtx = ctx
	c.ctx, c.cancel = context.WithCancel(ctx)
	c.goroutineDone = make(chan struct{})
	c.running = true

	go c.observationLoop()

	return nil
}

// IsRunning returns true if the observation loop is currently active.
func (c *Collector[TObserved]) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.running
}

// TriggerNow signals the observation loop to collect immediately.
// This does NOT restart the collector goroutine - it just triggers an early collection.
// Use Restart() for emergency recovery when the collector goroutine is hung.
func (c *Collector[TObserved]) TriggerNow() {
	// the send holds the read lock so Restart cannot replace restartChan in between
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state != collectorStateRunning {
		c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_trigger_now_failed",
			deps.Reason("not_running"),
			deps.String("current_state", c.state.String()))

		return
	}

	c.config.Logger.Debug("collector_trigger_now_requested")

	select {
	case c.restartChan <- struct{}{}:
		c.config.Logger.Debug("collector_trigger_now_signal_sent")
	default:
		c.config.Logger.Debug("collector_trigger_now_already_pending")
	}
}

// Restart stops and restarts the collector goroutine.
// This is an emergency recovery mechanism for hung collectors.
// Use TriggerNow() for normal on-demand collection triggering.
func (c *Collector[TObserved]) Restart() {
	c.mu.RLock()
	state := c.state
	parentCtx := c.parentCtx
	c.mu.RUnlock()

	if state != collectorStateRunning {
		c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_restart_failed",
			deps.Reason("not_running"),
			deps.String("current_state", state.String()))

		return
	}

	c.config.Logger.Info("collector_restart_starting")

	// Stop the current collector goroutine
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c.Stop(stopCtx)

	// Reset state so we can start again
	c.mu.Lock()
	c.state = collectorStateCreated
	c.restartChan = make(chan struct{}, 1)
	c.mu.Unlock()

	// Start again with the original parent context.
	// NOTE: Start() currently always returns nil (panics on double-start instead).
	// Error handling preserved for future extensibility (e.g., context validation, resource allocation).
	if parentCtx != nil {
		if err := c.Start(parentCtx); err != nil {
			c.config.Logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, err, "collector_restart_start_failed")
		} else {
			c.config.Logger.Info("collector_restart_complete")
		}
	} else {
		c.config.Logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, errors.New("no_parent_context"), "collector_restart_failed")
	}
}

func (c *Collector[TObserved]) Stop(ctx context.Context) {
	c.mu.Lock()

	if c.state != collectorStateRunning {
		// Stopping a collector that never ran or already stopped is benign on the
		// teardown path: a worker reaped before its collector started, a
		// double-stop, or the supervisor shutdown path passing context.Background(),
		// whose Err() is always nil. Log it at Debug.
		c.config.Logger.Debug("collector_stop_skipped",
			deps.Reason("not_running"),
			deps.String("current_state", c.state.String()))
		c.mu.Unlock()

		return
	}

	c.config.Logger.Debug("collector_stopping")
	c.cancel()
	doneChan := c.goroutineDone
	c.mu.Unlock()

	stopTimer := time.NewTimer(5 * time.Second)
	defer stopTimer.Stop()

	select {
	case <-doneChan:
		c.config.Logger.Debug("collector_stopped",
			deps.String("result", "success"))
	case <-ctx.Done():
		// Phase-4 teardown cancels this ctx and races the collector goroutine's
		// own exit; the goroutine drains right after. This is the expected
		// shutdown cancellation (the mirror of collector_stop_skipped), so log it
		// at Debug. A non-cancellation ctx error would be unexpected and stays a
		// warn.
		if errors.Is(ctx.Err(), context.Canceled) {
			c.config.Logger.Debug("collector_stopped",
				deps.String("result", "context_cancelled"))
		} else {
			c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_stopped",
				deps.String("result", "context_cancelled"))
		}
	case <-stopTimer.C:
		c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_stopped",
			deps.String("result", "timeout"))
	}
}

// CollectFinalObservation triggers one final observation synchronously before shutdown.
// The terminal FSM state (e.g., "Stopped") is captured in the database
// before the collector is stopped. Without this, the last observation may show
// an intermediate state like "TryingToStop" instead of the final state.
//
// This method is safe to call even if the collector is not running (returns error).
// The caller should handle errors gracefully - a failed final observation is not fatal.
func (c *Collector[TObserved]) CollectFinalObservation(ctx context.Context) error {
	c.mu.RLock()

	if c.state != collectorStateRunning {
		currentState := c.state.String()
		c.mu.RUnlock()

		c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_final_observation_skipped",
			deps.Reason("not_running"),
			deps.String("current_state", currentState))

		return errors.New("collector not running")
	}

	timeout := c.config.ObservationTimeout
	c.mu.RUnlock()

	collectCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c.config.Logger.Debug("collector_final_observation_starting")

	c.collectionMu.Lock()
	err := c.collectAndSaveObservedState(collectCtx)
	c.collectionMu.Unlock()

	if err != nil {
		// The reap path (reconciliation.go) wraps the live reconcile context in a
		// local WithTimeout and cancels it only after this returns. context.Canceled
		// here therefore means that reconcile context was cancelled (the expected
		// shutdown race where the worker is already going away and no data is lost),
		// so log it at Debug to keep Sentry quiet. Any other failure stays a warn;
		// notably context.DeadlineExceeded means the collection overran
		// ObservationTimeout (a genuinely stuck collector), which must stay visible.
		if errors.Is(err, context.Canceled) {
			c.config.Logger.Debug("collector_final_observation_failed",
				deps.Err(err))
		} else {
			c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_final_observation_failed",
				deps.Err(err))
		}

		return err
	}

	c.config.Logger.Debug("collector_final_observation_completed")

	return nil
}

func (c *Collector[TObserved]) observationLoop() {
	c.mu.RLock()
	doneChan := c.goroutineDone
	// a loop that outlived Restart keeps its own channel, so it cannot take the new loop's trigger
	restartChan := c.restartChan
	ctx := c.ctx
	interval := c.config.ObservationInterval
	timeout := c.config.ObservationTimeout
	c.mu.RUnlock()

	defer func() {
		c.mu.Lock()
		// Restart may start loop B while loop A is still stuck in a check.
		// When A eventually exits, it must not mark B as stopped:
		// Stop would then skip cancelling B when the component is deleted.
		// Only the current loop may update the collector's running state.
		superseded := doneChan != c.goroutineDone
		if !superseded {
			c.state = collectorStateStopped
			c.running = false
		}

		close(doneChan)
		// Read state string while holding lock to avoid race with Restart()
		finalState := c.state.String()
		c.mu.Unlock()
		c.config.Logger.Debug("collector_loop_stopped",
			deps.String("final_state", finalState),
			deps.Bool("superseded_by_restart", superseded))
	}()

	c.config.Logger.Debug("collector_loop_starting",
		deps.String("interval", interval.String()),
		deps.String("timeout", timeout.String()))

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			c.config.Logger.Debug("collector_loop_context_done")

			return

		case <-restartChan:
			c.config.Logger.Debug("collector_restart_triggered")

			if collected := c.collectUnlessCancelled(ctx, timeout, "restart"); !collected {
				return
			}

		case <-ticker.C:
			if collected := c.collectUnlessCancelled(ctx, timeout, "ticker"); !collected {
				return
			}
		}
	}
}

// collectUnlessCancelled runs one collection and returns false when ctx was cancelled before it could start.
func (c *Collector[TObserved]) collectUnlessCancelled(ctx context.Context, timeout time.Duration, trigger string) bool {
	c.collectionMu.Lock()
	// checked after Lock: select picks a ready case at random (https://go.dev/ref/spec#Select_statements),
	// and the loop can be cancelled while it waits here for a hung collection
	if ctx.Err() != nil {
		c.collectionMu.Unlock()

		return false
	}

	// created after Lock, so a wait behind a hung collection does not spend the timeout
	collectCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := c.collectAndSaveObservedState(collectCtx)
	c.collectionMu.Unlock()

	if err != nil {
		c.config.Logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, err, "collector_observation_failed",
			deps.String("trigger", trigger))
	}

	return true
}

func (c *Collector[TObserved]) collectAndSaveObservedState(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = c.handleCollectorPanic(r)
		}
	}()

	collectionStartTime := time.Now()

	var actionHistory []deps.ActionResult
	if c.config.CollectionStartProvider != nil {
		collectionStartTime, actionHistory = c.config.CollectionStartProvider()
	}

	c.logTrace("observation_collection_starting",
		deps.String("collection_start_time", collectionStartTime.Format(time.RFC3339Nano)))

	// A worker whose deps fail the baseDepsAccessor assertion (step 4 in
	// wrapNewObservation) carries no framework state of its own. So fetch the metrics
	// into a local here, ahead of that guard, and wrapNewObservation injects them
	// whatever the deps shape. Fetching on the Provider alone calls the provider
	// exactly once per tick even when the Setter is nil.
	var frameworkMetrics *deps.FrameworkMetrics
	if c.config.FrameworkMetricsProvider != nil {
		frameworkMetrics = c.config.FrameworkMetricsProvider()
		if c.config.FrameworkMetricsSetter != nil {
			// Preserved for workers that read deps.GetFrameworkState() during
			// CollectObservedState.
			c.config.FrameworkMetricsSetter(frameworkMetrics)
		}
	}

	if c.config.CollectionStartProvider != nil && c.config.ActionHistorySetter != nil {
		// Preserved for workers that read deps.GetActionHistory() during
		// CollectObservedState.
		c.config.ActionHistorySetter(actionHistory)
	}

	// Load desired state to pass to CollectObservedState.
	// Skip collection entirely if no desired state exists yet  -  the supervisor
	// guarantees workers always receive a non-nil desired state.
	var desired fsmv2.DesiredState

	if c.config.DesiredStateProvider != nil {
		var providerErr error

		desired, providerErr = c.config.DesiredStateProvider()
		if providerErr != nil {
			if errors.Is(providerErr, fsmv2.ErrNoDesiredState) {
				c.logTrace("collector_skipped_no_desired_state")

				return nil
			}
			// Non-ErrNoDesiredState error (transient store timeout, deserialization failure).
			// Skip this collection cycle and log at Info; the outer loop would otherwise
			// fire SentryError on every tick (~1/s/worker) and exhaust Sentry quota
			// during brief store outages. Sentry escalation happens upstream in api.go's
			// DesiredStateProvider closure, which fires SentryWarn at the source.
			// (Sticky-error dedup at that layer is ENG-5658; FSMLogger lacks a
			// Loki-only Warn method today, which is why Info is the current best fit.)
			c.config.Logger.Info("collector_skipped_desired_state_error",
				deps.Err(providerErr))

			return nil
		}
	}

	if desired == nil {
		c.logTrace("collector_skipped_no_desired_state")

		return nil
	}

	// Framework-level ctx check before calling into worker code.
	// Guarantees responsive shutdown even if the worker omits its own check.
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	observed, err := c.config.Worker.CollectObservedState(ctx, desired)
	if err != nil {
		c.config.Logger.Debug("collector_collect_failed",
			deps.Err(err))

		return err
	}

	// Post-COS framework wrapping for NewObservation-based workers.
	// Gate: zero CollectedAt means the worker returned NewObservation.
	if observed.GetTimestamp().IsZero() {
		observed = c.wrapNewObservation(ctx, observed, collectionStartTime, frameworkMetrics, actionHistory)
	}

	// Inject FSM state via callback to preserve "Collector-only writes ObservedState" boundary
	if c.config.StateProvider != nil {
		stateName := c.config.StateProvider()
		if setter, ok := observed.(interface {
			SetState(string) fsmv2.ObservedState
		}); ok {
			observed = setter.SetState(stateName)
		}
	}

	// Inject shutdown requested status from desired state into observed snapshot
	if c.config.ShutdownRequestedProvider != nil {
		shutdownRequested := c.config.ShutdownRequestedProvider()
		if setter, ok := observed.(interface {
			SetShutdownRequested(bool) fsmv2.ObservedState
		}); ok {
			observed = setter.SetShutdownRequested(shutdownRequested)
		}
	}

	// Inject children health counts for parent workers to track state transitions
	if c.config.ChildrenCountsProvider != nil {
		healthy, unhealthy := c.config.ChildrenCountsProvider()
		if setter, ok := observed.(interface {
			SetChildrenCounts(int, int) fsmv2.ObservedState
		}); ok {
			observed = setter.SetChildrenCounts(healthy, unhealthy)
		}
	}

	// Inject children view so parent workers can inspect individual child states
	if c.config.ChildrenViewProvider != nil {
		childrenView := c.config.ChildrenViewProvider()
		if setter, ok := observed.(interface {
			SetChildrenView(config.ChildrenView) fsmv2.ObservedState
		}); ok {
			observed = setter.SetChildrenView(childrenView)
		}
	}

	observationTimestamp := observed.GetTimestamp()
	c.logTrace("observation_collected",
		deps.String("observation_timestamp", observationTimestamp.Format(time.RFC3339Nano)))

	saveStartTime := time.Now()

	observedTyped, ok := observed.(TObserved)
	if !ok {
		err := fmt.Errorf("observed state type mismatch: expected %T, got %T", *new(TObserved), observed)
		c.config.Logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, err, "collector_type_mismatch",
			deps.String("expected_type", fmt.Sprintf("%T", *new(TObserved))),
			deps.String("actual_type", fmt.Sprintf("%T", observed)))

		return err
	}

	// Use non-generic save path: marshal to JSON → unmarshal to Document → SaveObserved.
	// SaveObservedTyped[TObserved] would call DeriveWorkerType which fails for generic
	// type names like Observation[SomeStatus] (name ends in "]" not "ObservedState").
	observedJSON, err := json.Marshal(observedTyped)
	if err != nil {
		return fmt.Errorf("collector marshal observed: %w", err)
	}

	observedDoc := make(persistence.Document)
	if err := json.Unmarshal(observedJSON, &observedDoc); err != nil {
		return fmt.Errorf("collector unmarshal observed to document: %w", err)
	}

	observedDoc["id"] = c.config.Identity.ID

	changed, err := c.config.Store.SaveObserved(ctx, c.config.Identity.WorkerType, c.config.Identity.ID, observedDoc)
	if err != nil {
		c.config.Logger.SentryWarn(deps.FeatureForWorker(c.config.Identity.WorkerType), c.config.Identity.HierarchyPath, "collector_save_failed",
			deps.Err(err))

		return err
	}

	saveDuration := time.Since(saveStartTime)

	metrics.RecordObservationSave(c.config.Identity.HierarchyPath, changed, saveDuration)
	c.config.WorkerMetrics.Export(observed)

	if changed {
		c.logTrace("observation_saved",
			deps.Duration("save_duration", saveDuration),
			deps.Bool("changed", true))
	} else {
		c.logTrace("observation_unchanged",
			deps.Duration("save_duration", saveDuration),
			deps.Bool("changed", false))
	}

	return nil
}

// baseDepsAccessor accesses a worker's MetricsRecorder for step 5 (worker-metric
// accumulation).
type baseDepsAccessor interface {
	MetricsRecorder() *deps.MetricsRecorder
}

// wrapNewObservation fills framework fields on a NewObservation-based ObservedState.
// Called only when the zero-time gate fires (CollectedAt is zero), meaning the
// worker returned NewObservation.
//
// Steps: set CollectedAt and CollectionStartedAt, inject framework metrics + action history,
// accumulate worker metrics (load previous from CSE, drain recorder, merge).
func (c *Collector[TObserved]) wrapNewObservation(ctx context.Context, observed fsmv2.ObservedState, collectionStartTime time.Time, frameworkMetrics *deps.FrameworkMetrics, actionHistory []deps.ActionResult) fsmv2.ObservedState {
	// Step 1: Set CollectedAt to now and CollectionStartedAt to the collection start.
	if setter, ok := observed.(interface {
		SetCollectedAt(time.Time) fsmv2.ObservedState
	}); ok {
		observed = setter.SetCollectedAt(time.Now())
	}

	if setter, ok := observed.(interface {
		SetCollectionStartedAt(time.Time) fsmv2.ObservedState
	}); ok {
		observed = setter.SetCollectionStartedAt(collectionStartTime)
	}

	// Step 2: Inject framework metrics from the collector's local, ahead of the deps
	// guard at step 4.
	if frameworkMetrics != nil {
		if setter, ok := observed.(interface {
			SetFrameworkMetrics(deps.FrameworkMetrics) fsmv2.ObservedState
		}); ok {
			observed = setter.SetFrameworkMetrics(*frameworkMetrics)
		}
	}

	// Step 3: Inject action history from the collector's local, before the deps
	// guard, for the same reason.
	if actionHistory != nil {
		if setter, ok := observed.(interface {
			SetActionHistory([]deps.ActionResult) fsmv2.ObservedState
		}); ok {
			observed = setter.SetActionHistory(actionHistory)
		}
	}

	// Step 4: deps guard  -  DependencyProvider → baseDepsAccessor gates step 5
	// (worker-metric accumulation) only. Framework metrics and action history
	// are already injected from the collector locals above.
	depProvider, ok := c.config.Worker.(fsmv2.DependencyProvider)
	if !ok {
		c.config.Logger.Debug("wrap_new_observation_no_dependency_provider",
			deps.String("worker_type", fmt.Sprintf("%T", c.config.Worker)))

		return observed
	}

	depsAny := depProvider.GetDependenciesAny()

	bd, ok := depsAny.(baseDepsAccessor)
	if !ok {
		c.config.Logger.Debug("wrap_new_observation_no_base_deps_accessor",
			deps.String("deps_type", fmt.Sprintf("%T", depsAny)))

		return observed
	}

	// Step 5: Accumulate worker metrics (load previous → drain → merge).
	var prevWorkerMetrics deps.Metrics

	// Step 5a: Load previous state from CSE BEFORE drain (drain is destructive).
	if ctx.Err() == nil {
		var prev struct {
			Metrics deps.MetricsContainer `json:"metrics"`
		}

		if err := c.config.Store.LoadObservedTyped(ctx, c.config.Identity.WorkerType, c.config.Identity.ID, &prev); err == nil {
			prevWorkerMetrics = prev.Metrics.Worker
		} else {
			c.config.Logger.Debug("wrap_new_observation_cse_load_failed",
				deps.Err(err))
		}
	}

	// Step 5b: Init empty maps if CSE load failed or returned nil maps.
	if prevWorkerMetrics.Counters == nil {
		prevWorkerMetrics.Counters = make(map[string]int64)
	}

	if prevWorkerMetrics.Gauges == nil {
		prevWorkerMetrics.Gauges = make(map[string]float64)
	}

	// Step 5c: Drain MetricsRecorder AFTER CSE read.
	if recorder := bd.MetricsRecorder(); recorder != nil {
		drained := recorder.Drain()

		// Step 5d: Merge  -  counters additive, gauges replace.
		for name, delta := range drained.Counters {
			prevWorkerMetrics.Counters[name] += delta
		}

		for name, value := range drained.Gauges {
			prevWorkerMetrics.Gauges[name] = value
		}
	}

	// Step 5e: Set accumulated worker metrics.
	if setter, ok := observed.(interface {
		SetWorkerMetrics(deps.Metrics) fsmv2.ObservedState
	}); ok {
		observed = setter.SetWorkerMetrics(prevWorkerMetrics)
	}

	return observed
}

// handleCollectorPanic processes a recovered panic from collectAndSaveObservedState.
// It classifies the panic, records metrics, and logs to Sentry. If the recovery handler
// itself panics, that secondary panic is caught and logged separately.
func (c *Collector[TObserved]) handleCollectorPanic(r interface{}) (err error) {
	logger := c.config.Logger
	hierarchyPath := c.config.Identity.HierarchyPath

	defer func() {
		if r2 := recover(); r2 != nil {
			err = fmt.Errorf("collector panic (recovery handler also panicked: %v): %v", r2, r)

			func() {
				defer func() { recover() }() //nolint:errcheck // recover() return value is intentionally unused in safety net

				logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), hierarchyPath, err, "collector_double_panic",
					deps.String("stack", string(debug.Stack())))
			}()
		}
	}()

	panicType, panicErr := panicutil.ClassifyPanic(r)
	err = fmt.Errorf("collector panic: %w", panicErr)

	metrics.RecordPanicRecovery(hierarchyPath, panicType)

	logger.SentryError(deps.FeatureForWorker(c.config.Identity.WorkerType), hierarchyPath, err, "collector_panic",
		deps.Field{Key: "panic_value", Value: fmt.Sprintf("%v", r)},
		deps.Field{Key: "panic_type", Value: panicType},
		deps.Field{Key: "stack_trace", Value: string(debug.Stack())})

	return err
}
