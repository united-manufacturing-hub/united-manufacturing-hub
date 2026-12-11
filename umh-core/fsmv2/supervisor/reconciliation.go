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

package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/panicutil"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

// ErrPanicCircuitOpen is returned when the tick is suppressed because the panic circuit breaker is open.
// Returning an error (instead of nil) ensures the supervisor knows the worker is unhealthy
// and continues ticking it, allowing the circuit breaker to auto-reset once the sliding window
// of recent panics drains (panics older than the window are forgotten).
var ErrPanicCircuitOpen = errors.New("panic circuit breaker open")

// ErrInfraCircuitOpen is returned when the tick is suppressed because the infrastructure circuit breaker is open.
var ErrInfraCircuitOpen = errors.New("infrastructure circuit breaker open")

// disableMappingSuppressKey identifies a (childName, errorClass) pair for log-flood suppression.
type disableMappingSuppressKey struct {
	childName  string
	errorClass string
}

// disableMappingErrorEntry tracks the last time an error was logged for a given (childName, errorClass).
type disableMappingErrorEntry struct {
	lastSeen time.Time
	count    int
}

// disableMappingErrorSuppressionWindow is the minimum interval between repeated error logs for the same
// (childName, errorClass) pair. Errors within the window are counted but not logged.
const disableMappingErrorSuppressionWindow = time.Minute

// factoryRegistryAdapter provides an adapter for config validation.
type factoryRegistryAdapter struct{}

func (f *factoryRegistryAdapter) ListRegisteredTypes() []string {
	return factory.ListRegisteredTypes()
}

// storedLifecycleFlags reads the ShutdownRequested and Disabled flags from
// the stored desired state. ErrNotFound returns zero flags without an error:
// a worker that never stored a desired state has no flags to preserve, and
// the first save proceeds. Any other read error is returned, so the caller
// can skip a save that would store a document without the flags. The caller
// must hold lifecycleFlagMu, so the read cannot interleave with the setters
// that write the flags.
func (s *Supervisor[TObserved, TDesired]) storedLifecycleFlags(ctx context.Context, workerID string) (shutdown, disabled bool, err error) {
	var existing TDesired

	loadErr := s.store.LoadDesiredTyped(ctx, s.workerType, workerID, &existing)
	if loadErr != nil {
		if errors.Is(loadErr, persistence.ErrNotFound) {
			return false, false, nil
		}

		return false, false, loadErr
	}

	if ds, ok := any(existing).(fsmv2.DesiredState); ok {
		return ds.IsShutdownRequested(), ds.IsDisabled(), nil
	}

	return false, false, nil
}

// workerChildren is what the worker of this tick means for its children.
type workerChildren struct {
	specs []config.ChildSpec
	// renderedByWorker is false when specs come from GetChildrenSpecs or no worker exists.
	renderedByWorker bool
	// awaitingRender is true while the worker exists but has not rendered children, for example while its observation is stale.
	awaitingRender bool
	restarting     bool
	stopping       bool
	disabled       bool
}

// reconcileChildrenForWorker applies what the worker this tick used means for
// its children: a deleted supervisor deletes them, a worker that stops for a
// restart stops the children it no longer renders and leaves the others to
// the new worker, a worker that stops for any other reason stops them without
// deleting them, a disabled worker gets the children it rendered and stops the
// others without deleting them, and a running worker gets the children it
// rendered. A worker that has not rendered and has no specs from its desired
// state leaves them unchanged.
func (s *Supervisor[TObserved, TDesired]) reconcileChildrenForWorker(children workerChildren, workerPath string) error {
	if s.isMarkedDeleted() {
		return s.reconcileChildren(nil, workerPath, true)
	}

	if children.restarting {
		if !children.renderedByWorker {
			return nil
		}

		return s.reconcileChildren(children.specs, workerPath, false)
	}

	if children.stopping {
		return s.reconcileChildren(nil, workerPath, false)
	}

	if children.disabled {
		return s.reconcileChildren(children.specs, workerPath, false)
	}

	if children.awaitingRender && children.specs == nil {
		return nil
	}

	return s.reconcileChildren(children.specs, workerPath, true)
}

// restartPending reports whether workerID stops for a restart. During the supervisor's own shutdown a restart becomes a removal.
func (s *Supervisor[TObserved, TDesired]) restartPending(workerID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.started.Load() && s.pendingRestart[workerID]
}

// collectorResetWait returns the wait after the previous reset of a run that already holds resetsInRun resets.
func collectorResetWait(resetsInRun int) time.Duration {
	wait := CollectorResetBackoffInitial

	for range resetsInRun - 1 {
		wait *= 2
		if wait >= CollectorResetBackoffMax {
			return CollectorResetBackoffMax
		}
	}

	return wait
}

// takeCollectorReset records a reset of workerID when the wait after the
// previous reset of the run is over, no restart is pending and the supervisor
// is not shutting down. It returns the resets of the run before this one, and
// false when it records none.
func (s *Supervisor[TObserved, TDesired]) takeCollectorReset(workerID string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resetsBefore := s.collectorHealth.resetsInRun

	// A second request would move restartRequestedAt, and the restart timeout would never expire.
	if s.pendingRestart[workerID] {
		return resetsBefore, false
	}

	// During Shutdown() no restart runs (restartPending, takeTimedOutRestarts), so none is requested or reported.
	if !s.started.Load() {
		return resetsBefore, false
	}
	if resetsBefore > 0 && time.Since(s.collectorHealth.lastResetAt) < collectorResetWait(resetsBefore) {
		return resetsBefore, false
	}

	now := time.Now()
	s.collectorHealth.resetsInRun++
	s.collectorHealth.lastResetAt = now
	s.pendingRestart[workerID] = true
	s.restartRequestedAt[workerID] = now

	return resetsBefore, true
}

// requestCollectorReset stops workerID for the reset that takeCollectorReset
// recorded. Only the first reset of a run goes to Sentry.
func (s *Supervisor[TObserved, TDesired]) requestCollectorReset(ctx context.Context, workerID string, hierarchyPath string, resetsBefore int) {
	maxAttempts := s.collectorHealth.maxRestartAttempts

	if resetsBefore == 0 {
		maxAttemptsErr := fmt.Errorf("collector unresponsive after %d restart attempts", maxAttempts)
		s.logger.SentryError(deps.FeatureForWorker(s.workerType), s.GetHierarchyPathUnlocked(), maxAttemptsErr, "collector_unresponsive_max_attempts",
			deps.Attempts(maxAttempts))
	} else {
		s.logger.Info("collector_unresponsive_reset_repeated",
			deps.Attempts(maxAttempts),
			deps.Int("resets_in_run", resetsBefore+1),
			deps.Duration("next_wait", collectorResetWait(resetsBefore+1)))
	}

	if shutdownErr := s.requestShutdown(ctx, workerID, "collector_unresponsive"); shutdownErr != nil {
		s.logger.SentryError(deps.FeatureForWorker(s.workerType), hierarchyPath, shutdownErr, "shutdown_request_failed")
	}
}

// tickWorker performs one FSM tick for a specific worker.
func (s *Supervisor[TObserved, TDesired]) tickWorker(ctx context.Context, workerID string) error {
	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "mutex_lock_acquire"),
		deps.String("mutex_name", "supervisor.mu"),
		deps.String("lock_type", "read"))

	s.mu.RLock()

	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "mutex_lock_acquired"),
		deps.String("mutex_name", "supervisor.mu"))

	workerCtx, exists := s.workers[workerID]
	s.mu.RUnlock()

	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "mutex_unlock"),
		deps.String("mutex_name", "supervisor.mu"))

	if !exists {
		// Worker was removed via SignalNeedsRemoval during concurrent tick.
		// This race can happen during:
		// 1. Shutdown() (s.started == false)
		// 2. RequestShutdown() from reconcileChildren (s.started == true)
		// WorkerIDs are always obtained from iterating s.workers, so
		// "not found" is only possible due to this benign race condition.
		s.logger.Debug("tick_worker_skip",
			deps.Reason("worker_removed_during_shutdown"),
			deps.HierarchyPath(s.GetHierarchyPathUnlocked()),
			deps.String("target_worker_id", workerID))

		return nil
	}

	// Skip if tick already in progress
	if !workerCtx.tickInProgress.CompareAndSwap(false, true) {
		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "tick_skip"),
			deps.Reason("previous_tick_in_progress"))

		return nil
	}
	defer workerCtx.tickInProgress.Store(false)

	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "tick_start"))

	workerCtx.mu.RLock()

	currentStateStr := "nil"
	if workerCtx.currentState != nil {
		currentStateStr = workerCtx.currentState.String()
	}

	s.logTrace("tick_worker",
		deps.String("current_state", currentStateStr))
	workerCtx.mu.RUnlock()

	s.logTrace("loading_snapshot",
		deps.String("stage", "data_freshness"))

	storageSnapshot, err := s.store.LoadSnapshot(ctx, s.workerType, workerID)
	if err != nil {
		s.logger.SentryError(deps.FeatureFSMv2, workerCtx.identity.HierarchyPath, err, "snapshot_load_failed")

		return fmt.Errorf("failed to load snapshot: %w", err)
	}

	// I16: Validate ObservedState is not nil from storage
	if storageSnapshot.Observed == nil {
		panic("Invariant I16 violated: storage returned nil ObservedState for worker " + workerID)
	}

	var observed TObserved

	err = s.store.LoadObservedTyped(ctx, s.workerType, workerID, &observed)
	if err != nil {
		s.logger.SentryError(deps.FeatureFSMv2, workerCtx.identity.HierarchyPath, err, "observed_state_load_failed")

		return fmt.Errorf("failed to load typed observed state: %w", err)
	}

	var desired TDesired

	err = s.store.LoadDesiredTyped(ctx, s.workerType, workerID, &desired)
	if err != nil {
		s.logger.SentryError(deps.FeatureFSMv2, workerCtx.identity.HierarchyPath, err, "desired_state_load_failed")

		return fmt.Errorf("failed to load typed desired state: %w", err)
	}

	// The config-error path saves no desired state, so the parent's stop is also set on the loaded copy.
	if s.isStopRequestedByParent() {
		if requestable, ok := shutdownRequestable(&desired); ok {
			requestable.SetShutdownRequested(true)
		}
	}

	// The config-error path saves no desired state, so the deletion mark is also set on the loaded copy.
	if s.isMarkedDeleted() {
		if marked, ok := deletable(&desired); ok {
			marked.SetDeleted(true)
		}
	}

	workerCtx.mu.Lock()
	workerCtx.lastTickSawShutdownRequested = desired.IsShutdownRequested()
	workerCtx.lastTickSawDisabled = desired.IsDisabled()
	workerCtx.mu.Unlock()

	snapshot := &fsmv2.Snapshot{
		Identity: deps.Identity{
			ID:            workerID,
			Name:          getString(storageSnapshot.Identity, FieldName, workerID),
			WorkerType:    workerCtx.identity.WorkerType,
			HierarchyPath: workerCtx.identity.HierarchyPath,
		},
		Observed: observed,
		Desired:  desired,
	}

	observationTimestamp := observed.GetTimestamp()

	// Cache for IsObservationStale() - called by parent supervisor when building ChildInfo
	workerCtx.mu.Lock()
	workerCtx.lastObservationCollectedAt = observationTimestamp
	workerCtx.mu.Unlock()

	s.logTrace("observation_timestamp_loaded",
		deps.String("stage", "data_freshness"),
		deps.String("timestamp", observationTimestamp.Format(time.RFC3339Nano)))

	// Cache observed state name for GetObservedStateName() - used by parent for lifecycle-based health checks
	// State implements LifecyclePhase(), construct name from phase + state.String()
	workerCtx.mu.RLock()
	currentStateForPhase := workerCtx.currentState
	workerCtx.mu.RUnlock()

	if currentStateForPhase != nil {
		phase := currentStateForPhase.LifecyclePhase()

		workerCtx.mu.Lock()
		workerCtx.lastObservedStateName = buildObservedStateName(phase, currentStateForPhase)
		workerCtx.lastLifecyclePhase = phase
		workerCtx.mu.Unlock()
	}

	isShutdownRequested := desired.IsShutdownRequested()

	// I3: Check data freshness BEFORE calling state.Next()
	// This is the trust boundary: states assume data is always fresh.
	// No reset can happen during the exit drain, so a worker asked to stop then skips it; a running worker stays paused.
	stopsDuringExitDrain := s.exitDraining.Load() && isShutdownRequested

	freshnessChecked := !stopsDuringExitDrain
	if freshnessChecked && !s.checkDataFreshness(observationTimestamp, workerCtx.identity.HierarchyPath) {
		if s.freshnessChecker.IsTimeout(observationTimestamp) {
			// I4: Check if we've exhausted restart attempts
			// Acquire lock to read mutable collectorHealth fields (restartCount)
			// Note: maxRestartAttempts is immutable (set in constructor), no lock needed
			s.mu.RLock()
			restartCount := s.collectorHealth.restartCount
			s.mu.RUnlock()

			if restartCount >= s.collectorHealth.maxRestartAttempts {
				// Max attempts reached - escalate to a reset of the worker (Layer 3), once the backoff allows it
				resetsBefore, resetDue := s.takeCollectorReset(workerID)
				// The reset is not returned as an error: the caller would send every reset of the run to Sentry.
				if resetDue {
					s.requestCollectorReset(ctx, workerID, workerCtx.identity.HierarchyPath, resetsBefore)

					return nil
				}
			} else if err := s.restartCollector(ctx, workerID); err != nil {
				// I4: Safe to restart (restartCount < maxRestartAttempts)
				// RestartCollector will panic if invariant violated (defensive check)
				s.mu.RLock()
				restartAttempt := s.collectorHealth.restartCount
				maxAttempts := s.collectorHealth.maxRestartAttempts
				s.mu.RUnlock()

				s.logger.SentryError(deps.FeatureForWorker(s.workerType), workerCtx.identity.HierarchyPath, err, "collector_restart_failed",
					deps.Int("restart_attempt", restartAttempt),
					deps.Int("max_attempts", maxAttempts))

				return fmt.Errorf("failed to restart collector: %w", err)
			}
		}

		s.logger.Debug("Pausing FSM due to stale/timeout data")

		return nil
	}

	// Check and reset restartCount under lock to prevent data races
	s.mu.Lock()

	restartCount := s.collectorHealth.restartCount
	if restartCount > 0 {
		s.collectorHealth.restartCount = 0
	}

	// The exit drain skipped the freshness check, so only a checked observation ends the run of resets.
	resetsInRun := 0
	if freshnessChecked {
		resetsInRun = s.collectorHealth.resetsInRun
		s.collectorHealth.resetsInRun = 0
	}

	s.mu.Unlock()

	if restartCount > 0 {
		s.logger.Info("collector_recovered",
			deps.Attempts(restartCount))
	}

	if resetsInRun > 0 {
		s.logger.Info("collector_reset_run_ended",
			deps.Int("resets_in_run", resetsInRun))
	}

	// Action-observation gating: wait for fresh observation after action enqueued.
	// This prevents duplicate action execution when ticker fires faster than collector.
	workerCtx.mu.RLock()
	actionPending := workerCtx.actionPending
	lastActionObsTime := workerCtx.lastActionObsTime
	workerCtx.mu.RUnlock()

	if actionPending && !isShutdownRequested {
		// Observation must be NEWER than last action to unlock gating
		currentObsTime := observed.GetTimestamp()

		if currentObsTime.After(lastActionObsTime) {
			workerCtx.mu.Lock()
			blockedCount := workerCtx.gatingBlockedCount
			workerCtx.actionPending = false
			workerCtx.lastActionObsTime = time.Time{}
			workerCtx.gatingExplainedOnce = false
			workerCtx.gatingBlockedCount = 0
			workerCtx.mu.Unlock()

			s.logger.Debug("action_gating_cleared",
				deps.Int64("waited_ticks", blockedCount),
				deps.String("last_action_time", lastActionObsTime.Format(time.RFC3339Nano)),
				deps.String("new_observation_time", currentObsTime.Format(time.RFC3339Nano)))
		} else {
			workerCtx.mu.Lock()
			explained := workerCtx.gatingExplainedOnce
			workerCtx.gatingBlockedCount++

			blockedCount := workerCtx.gatingBlockedCount
			if !explained {
				workerCtx.gatingExplainedOnce = true
			}

			workerCtx.mu.Unlock()

			if !explained {
				s.logger.Debug("fsm_progression_paused",
					deps.Reason("waiting_for_fresh_observation"),
					deps.String("explanation", "FSM waits for fresh observation after action to prevent duplicate execution. "+
						"This log appears once per gating cycle."))
			}

			s.logTrace("action_gating_blocked",
				deps.Int64("blocked_count", blockedCount),
				deps.String("last_action_time", lastActionObsTime.Format(time.RFC3339Nano)),
				deps.String("current_observation_time", currentObsTime.Format(time.RFC3339Nano)))

			return nil
		}
	}

	workerCtx.mu.RLock()
	currentState := workerCtx.currentState
	workerCtx.mu.RUnlock()

	if currentState == nil {
		if _, alreadyLogged := s.noStateMachineLoggedOnce.LoadOrStore(workerID, true); !alreadyLogged {
			s.logger.Info("worker_has_no_state_machine",
				deps.String("info", "This worker manages child workers without its own FSM"))
		}

		return nil
	}

	result := currentState.Next(*snapshot)

	// Stash children unconditionally so tick() can read the most recent rendered set.
	// Must happen before any early returns to satisfy the every-tick invariant.
	workerCtx.mu.Lock()
	workerCtx.lastRenderedChildren = result.Children
	workerCtx.mu.Unlock()

	hasAction := result.Action != nil
	// Per-tick log moved to TRACE for scalability
	s.logTrace("state_evaluation",
		deps.String("next_state", result.State.String()),
		deps.Int("signal", int(result.Signal)),
		deps.Bool("has_action", hasAction))

	// FSM invariant: state transition and action emission are mutually exclusive
	if result.State != currentState && result.Action != nil {
		panic(fmt.Sprintf("invalid state transition: state %s tried to switch to %s AND emit action %s",
			currentState.String(), result.State.String(), result.Action.Name()))
	}

	if result.Action != nil {
		actionID := result.Action.Name()

		if workerCtx.executor.HasActionInProgress(actionID) {
			s.logTrace("action_skipped",
				deps.String("action_id", actionID),
				deps.Reason("already_in_progress"))

			return nil
		}

		// Get dependencies from worker if it implements DependencyProvider
		var workerDeps any
		if provider, ok := workerCtx.worker.(fsmv2.DependencyProvider); ok {
			workerDeps = provider.GetDependenciesAny()
		}

		// Action enqueued at DEBUG - low signal for operators
		s.logger.Debug("action_enqueued",
			deps.String("action_id", actionID))

		if err := workerCtx.executor.EnqueueAction(actionID, result.Action, workerDeps); err != nil {
			s.logger.SentryError(deps.FeatureForWorker(s.workerType), workerCtx.identity.HierarchyPath, err, "action_enqueue_failed",
				deps.String("action_id", actionID))

			return fmt.Errorf("failed to enqueue action: %w", err)
		}

		// Block FSM progression until fresh observation confirms action effect
		workerCtx.mu.Lock()
		workerCtx.actionPending = true

		currentObsTime := observed.GetTimestamp()

		workerCtx.lastActionObsTime = currentObsTime
		workerCtx.mu.Unlock()

		s.logger.Debug("action_gating_pending",
			deps.String("action_id", actionID),
			deps.String("observation_time", currentObsTime.Format(time.RFC3339Nano)))
	}

	// Even if the state hasn't changed, the reason might have (e.g.,
	// "auth backoff: 42 errors (cloudflare_challenge), delay 60s" — the
	// error count and delay grow each tick). So write currentStateReason
	// on every reconcile. On state changes, the write goes inside the
	// same lock as the state update so readers never see the new reason
	// paired with the old state. See ENG-4991.
	if result.State != currentState {
		fromState := currentState.String()
		toState := result.State.String()
		now := time.Now()

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "state_transition"),
			deps.String("from_state", fromState),
			deps.String("to_state", toState),
			deps.Reason(result.Reason))

		s.logger.Info("state_transition",
			deps.String("from_state", fromState),
			deps.String("to_state", toState),
			deps.Reason(result.Reason))

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "mutex_lock_acquire"),
			deps.String("mutex_name", "workerCtx.mu"),
			deps.String("lock_type", "write"))

		workerCtx.mu.Lock()

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "mutex_lock_acquired"),
			deps.String("mutex_name", "workerCtx.mu"))

		if !workerCtx.stateEnteredAt.IsZero() {
			timeInState := now.Sub(workerCtx.stateEnteredAt)
			workerCtx.stateDurations[fromState] += timeInState
		}

		workerCtx.stateTransitions[toState]++
		workerCtx.totalTransitions++
		workerCtx.currentState = result.State
		workerCtx.currentStateReason = result.Reason
		workerCtx.stateEnteredAt = now

		// Update cached lifecycle phase and observed state name AFTER state transition.
		// CRITICAL: This must happen AFTER currentState is updated, not before.
		// Parent supervisors call GetLifecyclePhase() which returns lastLifecyclePhase.
		// If we update this before the transition, parent sees stale health status.
		newPhase := result.State.LifecyclePhase()
		workerCtx.lastObservedStateName = buildObservedStateName(newPhase, result.State)
		workerCtx.lastLifecyclePhase = newPhase

		workerCtx.mu.Unlock()

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "mutex_unlock"),
			deps.String("mutex_name", "workerCtx.mu"))

		// Record Prometheus metric AFTER lock release
		metrics.RecordStateTransition(workerCtx.identity.HierarchyPath, fromState, toState)
		metrics.CleanupStateDuration(workerCtx.identity.HierarchyPath, fromState)
	} else {
		workerCtx.mu.Lock()
		workerCtx.currentStateReason = result.Reason
		workerCtx.mu.Unlock()

		s.logTrace("state_unchanged",
			deps.String("state", currentState.String()))
	}

	workerCtx.mu.RLock()

	if workerCtx.currentState != nil && !workerCtx.stateEnteredAt.IsZero() {
		metrics.RecordStateDuration(
			workerCtx.identity.HierarchyPath,
			workerCtx.currentState.String(),
			time.Since(workerCtx.stateEnteredAt),
		)
	}

	// Capture final state while holding lock for logging after processSignal
	finalState := "nil"
	if workerCtx.currentState != nil {
		finalState = workerCtx.currentState.String()
	}

	workerCtx.mu.RUnlock()

	if err := s.processSignal(ctx, workerID, result.Signal); err != nil {
		var cfgErr *config.ConfigError
		if errors.As(err, &cfgErr) {
			// A config error is the user's mistake: the restart path already
			// logged it at Info, and it stays out of Sentry. See "Config errors"
			// in the package doc.
			return fmt.Errorf("signal processing failed: %w", err)
		}

		s.logger.SentryError(deps.FeatureFSMv2, workerCtx.identity.HierarchyPath, err, "signal_processing_failed",
			deps.Int("signal", int(result.Signal)))

		return fmt.Errorf("signal processing failed: %w", err)
	}

	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "tick_complete"),
		deps.String("final_state", finalState))

	return nil
}

// Tick performs one supervisor tick cycle, integrating all FSMv2 phases.
//
// ARCHITECTURE: This method executes four phases in priority order:
//
// PHASE 1: Infrastructure Supervision (from Phase 1)
//   - Verify child consistency via InfrastructureHealthChecker
//   - Circuit breaker pattern: opens on failure, skips rest of tick
//   - Child restart handled with exponential backoff (managed by health checker)
//   - Non-blocking: health check completes in <1ms
//
// PHASE 0.5: Variable Injection (from Phase 0.5)
//   - Global variables from management system (configuration)
//   - Internal variables (supervisorID, createdAt, bridgedBy)
//   - User variables from UserSpec (preserved, not overwritten)
//   - Variables available for template expansion in DeriveDesiredState
//
// PHASE 0: Hierarchical Composition (from Phase 0)
//   - DeriveDesiredState from worker implementation
//   - Reconcile children to match ChildrenSpecs (create/delete supervisors)
//   - Apply state mapping (parent state influences child state)
//   - Recursively tick all children (errors logged, not propagated)
//
// PHASE 2: Async Action Execution
//   - State machine evaluates transitions and enqueues actions when needed
//   - Actions execute in global worker pool (non-blocking)
//   - Timeouts enforced by ActionExecutor; retries via tick-based re-evaluation
//
// PERFORMANCE: The complete tick loop is non-blocking and completes in <10ms,
// making it safe to call at high frequency (100Hz+) without impacting system performance.
func (s *Supervisor[TObserved, TDesired]) tick(ctx context.Context) (err error) {
	// The panic handler below must not take s.mu: the panic may have left it
	// held. So it uses these paths, read before anything in this tick can panic.
	s.mu.RLock()
	workerPaths := s.workerPathsLocked()
	s.mu.RUnlock()

	// The path of the worker this tick picks below; empty until then.
	var firstWorkerPath string

	defer func() {
		if r := recover(); r != nil {
			defer func() {
				if r2 := recover(); r2 != nil {
					err = fmt.Errorf("tick panic (recovery handler also panicked: %v): %v", r2, r)

					s.panicCircuitOpen.Store(true)
					func() {
						defer func() { _ = recover() }()

						s.logger.SentryError(deps.FeatureFSMv2, "unknown", err, "tick_double_panic",
							deps.String("stack", string(debug.Stack())))
					}()
				}
			}()

			panicType, panicErr := panicutil.ClassifyPanic(r)
			err = fmt.Errorf("tick panic: %w", panicErr)

			hierarchyPath := s.GetHierarchyPathUnlocked()

			panicPaths := workerPaths
			if firstWorkerPath != "" {
				panicPaths = []string{firstWorkerPath}
			}

			for _, path := range panicPaths {
				metrics.RecordPanicRecovery(path, panicType)
			}

			s.logger.SentryError(deps.FeatureFSMv2, hierarchyPath, err, "tick_panic",
				deps.WorkerType(s.workerType),
				deps.Field{Key: "panic_type", Value: panicType},
				deps.Field{Key: "stack_trace", Value: string(debug.Stack())})

			if s.panicTracker.RecordPanic() {
				s.panicCircuitOpen.Store(true)
				panicCount := s.panicTracker.PanicCount()
				s.logger.SentryWarn(deps.FeatureFSMv2, hierarchyPath, "panic_circuit_open",
					deps.WorkerType(s.workerType),
					deps.Field{Key: "panic_count", Value: panicCount})
			}
		}
	}()

	// tick() is called from a single goroutine (tickLoop or parent's tick). No concurrent ticks occur.
	if s.panicCircuitOpen.Load() {
		if s.panicTracker.PanicCount() == 0 {
			s.panicCircuitOpen.Store(false)
			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "panic_circuit_auto_reset",
				deps.WorkerType(s.workerType))
		} else {
			s.logger.Debug("tick_suppressed_panic_circuit_open",
				deps.HierarchyPath(s.GetHierarchyPathUnlocked()))

			return ErrPanicCircuitOpen
		}
	}

	tickCount := atomic.AddUint64(&s.tickCount, 1)
	if tickCount%heartbeatTickInterval == 0 {
		s.logHeartbeat()
	}

	s.checkRestartTimeouts(ctx)

	// PHASE 1: Infrastructure health check
	s.mu.RLock()

	childrenCopy := make(map[string]SupervisorInterface, len(s.children))
	for k, v := range s.children {
		childrenCopy[k] = v
	}

	s.mu.RUnlock()

	// Shutdown bypass: skip infrastructure-health gating once shutdown is
	// requested (s.started.Load() == false; Shutdown() clears it at entry, see
	// lifecycle.go). This is the third pre-Next() gate to gain the bypass, after
	// the stale-data freshness gate and the action-observation gate above. An
	// unhealthy subtree at SIGTERM otherwise opens the circuit and returns
	// ErrInfraCircuitOpen before the worker is ticked, so the worker never
	// reaches Next(), never honors IsShutdownRequested, never emits
	// SignalNeedsRemoval, and the drain rides its full budget to a
	// graceful_shutdown_timeout warn. The whole section is gated (not just the
	// failure return) so the recovery branch never logs a false
	// circuit_breaker_closed / infrastructure_recovered during shutdown — infra
	// did not recover, it is simply no longer being gated.
	if s.started.Load() {
		if err := s.healthChecker.CheckChildConsistency(childrenCopy); err != nil {
			wasOpen := s.circuitOpen.Load()
			s.circuitOpen.Store(true)

			// Extract child error info early for logging context.
			var childErr *ChildHealthError
			errors.As(err, &childErr)

			if !wasOpen {
				// Build fields with failed_child info if available.
				logFields := []deps.Field{
					deps.String("error_scope", "infrastructure"),
					deps.String("impact", "all_workers"),
				}
				if childErr != nil {
					logFields = append(logFields, deps.String("failed_child", childErr.ChildName))
				}

				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), err, "circuit_breaker_opened",
					logFields...)
			}

			s.mu.RLock()
			openPaths := s.workerPathsLocked()
			s.mu.RUnlock()

			for _, path := range openPaths {
				metrics.RecordCircuitOpen(path, true)
			}

			if childErr != nil {
				attempts := s.healthChecker.backoff.GetAttempts()
				nextDelay := s.healthChecker.backoff.NextDelay()

				s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "circuit_breaker_retry_scheduled",
					deps.String("failed_child", childErr.ChildName),
					deps.Attempts(attempts),
					deps.Int("max_attempts", s.healthChecker.maxAttempts),
					deps.String("elapsed_downtime", s.healthChecker.backoff.GetTotalDowntime().String()),
					deps.String("next_retry_in", nextDelay.String()),
					deps.String("recovery_status", s.getRecoveryStatus()))

				if attempts == 4 {
					s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "escalation_warning_one_retry_remaining",
						deps.String("child_name", childErr.ChildName),
						deps.Int("attempts_remaining", 1),
						deps.String("total_downtime", s.healthChecker.backoff.GetTotalDowntime().String()))
				}

				if attempts >= 5 {
					s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), childErr, "escalation_required",
						deps.String("child_name", childErr.ChildName),
						deps.Int("max_attempts", 5),
						deps.String("total_downtime", s.healthChecker.backoff.GetTotalDowntime().String()),
						deps.String("runbook_url", "https://docs.umh.app/runbooks/supervisor-escalation"),
						deps.String("manual_steps", s.getEscalationSteps(childErr.ChildName)))
				}
			}

			return ErrInfraCircuitOpen
		}

		if s.circuitOpen.Load() {
			downtime := time.Since(s.healthChecker.backoff.GetStartTime())
			s.logger.Info("circuit_breaker_closed",
				deps.Reason("infrastructure_recovered"),
				deps.String("total_downtime", downtime.String()))

			s.mu.RLock()
			recoveredPaths := s.workerPathsLocked()
			s.mu.RUnlock()

			for _, path := range recoveredPaths {
				metrics.RecordCircuitOpen(path, false)
				metrics.RecordInfrastructureRecovery(path, downtime)
			}
		}

		s.circuitOpen.Store(false)
	}

	// For backwards compatibility, tick the first worker
	s.mu.RLock()

	var (
		firstWorkerID string
		worker        fsmv2.Worker
	)

	for id, workerEntry := range s.workers {
		if workerEntry != nil && workerEntry.worker != nil {
			firstWorkerID = id
			worker = workerEntry.worker
			firstWorkerPath = workerEntry.identity.HierarchyPath

			break
		}
	}

	s.mu.RUnlock()

	if firstWorkerID == "" {
		if !s.started.Load() {
			return nil
		}

		// A restart whose re-add failed leaves zero workers and a pending
		// re-add. Retry it on every tick until the add succeeds.
		if s.retryPendingReAdds(ctx) {
			return nil
		}

		// Zero workers on a started supervisor: a restart is in progress, or its
		// re-add failed and is pending. The tick returns here, so the children are
		// not reconciled or ticked until a worker is back, which after a config
		// error lasts until the config is fixed (ENG-6527).
		// Log at Info, not Warn/Error, to avoid Sentry noise.
		if s.noWorkersWarnedOnce.CompareAndSwap(false, true) {
			s.logger.Info("tick_skipped_no_workers",
				deps.HierarchyPath(s.GetHierarchyPathUnlocked()))
		}

		return nil
	}

	if worker == nil {
		return errors.New("worker is nil")
	}

	// PHASE 0.5: Variable Injection
	// Inject variables BEFORE DeriveDesiredState() so they're available for template expansion
	// Use getUserSpec() to avoid race with parent calling updateUserSpec()
	userSpecWithVars := s.getUserSpec()

	if userSpecWithVars.Variables.User == nil {
		userSpecWithVars.Variables.User = make(map[string]any)
	}

	// Deep copy globalVars to prevent race with SetGlobalVariables().
	// The map reference could be replaced while we use it for template expansion.
	s.mu.RLock()

	globalVarsCopy := make(map[string]any, len(s.globalVars))
	for k, v := range s.globalVars {
		globalVarsCopy[k] = v
	}

	globalVarCount := len(globalVarsCopy)

	s.mu.RUnlock()

	userSpecWithVars.Variables.Global = globalVarsCopy

	userSpecWithVars.Variables.Internal = map[string]any{
		FieldID:                firstWorkerID,
		storage.FieldCreatedAt: s.createdAt,
		FieldParentID:          s.parentID,
	}

	userVarCount := len(userSpecWithVars.Variables.User)
	// Per-tick log moved to TRACE for scalability
	s.logTrace("variables_propagated",
		deps.Int("user_vars", userVarCount),
		deps.Int("global_vars", globalVarCount))
	metrics.RecordVariablePropagation(firstWorkerPath)

	// PHASE 0: Hierarchical Composition
	// 1. DeriveDesiredState (with caching)
	desired, deriveConfigErr, deriveErr := s.deriveDesiredStateCached(worker, userSpecWithVars, firstWorkerPath)
	if deriveErr != nil {
		return deriveErr
	}

	// desiredDoc holds the lifecycle flags that the shutdown check further
	// down reads.
	var desiredDoc persistence.Document

	if deriveConfigErr == nil {
		// Save before tickWorker, which loads the freshest desired state from snapshot
		var saveErr error

		desiredDoc, saveErr = s.saveDerivedDesiredState(ctx, desired, firstWorkerID, userSpecWithVars)
		if saveErr != nil {
			return saveErr
		}
	} else {
		// The worker runs on the desired state already stored for it, so the
		// flags come from that stored document. Nothing is saved on this
		// path, so the broken config never reaches the store.
		desiredDoc = s.loadStoredLifecycleFlags(ctx, firstWorkerID)
	}

	// Read before the tick: the tick that ends a restart clears pendingRestart, while desiredDoc still holds its stop.
	restarting := s.restartPending(firstWorkerID)

	// Tick the worker first so its state machine progresses before child reconciliation.
	if err := s.tickWorker(ctx, firstWorkerID); err != nil {
		return fmt.Errorf("failed to tick worker: %w", err)
	}

	// Select the children source after the tick so the latest rendered set is available.
	// nil rendered set → fall back to GetChildrenSpecs().
	// Non-nil (even empty) means use rendered directly.
	var childrenSpecs []config.ChildSpec

	s.mu.RLock()
	renderedCtx, renderedExists := s.workers[firstWorkerID]
	s.mu.RUnlock()

	workerSawShutdownRequested := false
	workerSawDisabled := false
	renderedByWorker := false
	awaitingRender := false

	if renderedExists {
		renderedCtx.mu.RLock()
		rendered := renderedCtx.lastRenderedChildren
		workerSawShutdownRequested = renderedCtx.lastTickSawShutdownRequested
		workerSawDisabled = renderedCtx.lastTickSawDisabled
		renderedCtx.mu.RUnlock()

		awaitingRender = rendered == nil

		if rendered != nil {
			childrenSpecs = rendered
			renderedByWorker = true
		} else if provider, ok := desired.(config.ChildSpecProvider); ok {
			childrenSpecs = provider.GetChildrenSpecs()
		}
	} else if s.reAddPending(firstWorkerID) {
		// A restart removed the worker and its re-add failed. This tick still
		// reconciles the children from the cached specs. Later ticks return at the
		// zero-worker check until the re-add succeeds (ENG-6527).
		if provider, ok := desired.(config.ChildSpecProvider); ok {
			childrenSpecs = provider.GetChildrenSpecs()
		}
	}
	// Otherwise this tick removed the worker for good, and the removal shut
	// its children down. childrenSpecs stays nil, so they are not created
	// again. The shutdown check below cannot catch this case: desiredDoc was
	// read before the tick, and RequestShutdown can land in between.

	// Validate only changed/new ChildrenSpecs before reconciliation (incremental validation)
	if len(childrenSpecs) > 0 {
		registry := &factoryRegistryAdapter{}
		specsToValidate := make([]config.ChildSpec, 0)

		for _, spec := range childrenSpecs {
			hash, err := spec.Hash()
			if err != nil {
				// If hashing fails, always validate to be safe
				s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "spec_hash_failed",
					deps.Err(err),
					deps.String("spec", spec.Name))
				specsToValidate = append(specsToValidate, spec)

				continue
			}

			if cachedHash, exists := s.validatedSpecHashes[spec.Name]; !exists || cachedHash != hash {
				specsToValidate = append(specsToValidate, spec)
			}
		}

		if len(specsToValidate) > 0 {
			if err := config.ValidateChildSpecs(specsToValidate, registry); err != nil {
				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), err, "child_spec_validation_failed")

				return fmt.Errorf("invalid child specifications: %w", err)
			}

			// Update cache for validated specs
			for _, spec := range specsToValidate {
				hash, err := spec.Hash()
				if err != nil {
					// Skip caching if hash fails - will revalidate next time
					s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "spec_hash_cache_failed",
						deps.Err(err),
						deps.String("spec", spec.Name))

					continue
				}

				s.validatedSpecHashes[spec.Name] = hash
			}

			s.logTrace("child_specs_validated",
				deps.Int("validated_count", len(specsToValidate)),
				deps.Int("total_count", len(childrenSpecs)))
		}

		// Clean up removed specs from cache
		currentNames := make(map[string]bool)
		for _, spec := range childrenSpecs {
			currentNames[spec.Name] = true
		}

		for name := range s.validatedSpecHashes {
			if !currentNames[name] {
				delete(s.validatedSpecHashes, name)
			}
		}
	}

	// desiredDoc was read before the tick, so an exit or a disable requested during the tick shows only in what the worker saw
	workerStopping := desiredDoc[FieldShutdownRequested] == true || workerSawShutdownRequested
	workerDisabled := desiredDoc[FieldDisabled] == true || workerSawDisabled

	children := workerChildren{
		specs:            childrenSpecs,
		renderedByWorker: renderedByWorker,
		awaitingRender:   awaitingRender,
		restarting:       restarting,
		stopping:         workerStopping,
		disabled:         workerDisabled,
	}

	if err := s.reconcileChildrenForWorker(children, firstWorkerPath); err != nil {
		return fmt.Errorf("failed to reconcile children: %w", err)
	}

	// Tick children; errors logged but don't fail parent
	s.mu.RLock()

	childrenToTick := make([]SupervisorInterface, 0, len(s.children))
	for _, child := range s.children {
		childrenToTick = append(childrenToTick, child)
	}

	s.mu.RUnlock()

	for _, child := range childrenToTick {
		if err := child.tick(ctx); err != nil {
			// A child's config error was logged at Info by the child and stays
			// out of Sentry.
			var cfgErr *config.ConfigError
			if !errors.As(err, &cfgErr) {
				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), err, "child_tick_failed")
			}
			// Continue with other children
		}
	}

	// The tick ran on the last good config; the caller still gets the config error.
	if deriveConfigErr != nil {
		return fmt.Errorf("failed to derive desired state: %w", deriveConfigErr)
	}

	return nil
}

// deriveDesiredStateCached returns the worker's desired state for userSpec,
// reusing the cached result while the spec hash is unchanged. When the derive
// fails with a config error and a cached state exists, it returns the cached
// state with the error as configErr, and the tick runs on that last good
// config. Any other derive failure is returned as err.
func (s *Supervisor[TObserved, TDesired]) deriveDesiredStateCached(
	worker fsmv2.Worker,
	userSpec config.UserSpec,
	workerPath string,
) (desired fsmv2.DesiredState, configErr error, err error) {
	currentHash := config.ComputeUserSpecHash(userSpec)

	s.mu.RLock()
	lastHash := s.lastUserSpecHash
	cachedState := s.cachedDesiredState
	s.mu.RUnlock()

	if lastHash == currentHash && cachedState != nil {
		// Cache hit - reuse previous result
		desired = cachedState

		s.logTrace("derive_desired_state_cached",
			deps.String("hash", currentHash[:8]+"..."))
	} else {
		// Cache miss - call DeriveDesiredState
		templateStart := time.Now()

		var deriveErr error

		desired, deriveErr = worker.DeriveDesiredState(userSpec)
		templateDuration := time.Since(templateStart)

		if deriveErr != nil {
			var cfgErr *config.ConfigError

			isConfigErr := errors.As(deriveErr, &cfgErr)

			// A config error is the user's mistake: log it once at Info and keep
			// it out of Sentry. See "Config errors" in the package doc.
			if isConfigErr {
				s.logConfigErrorOnce(cfgErr)
			} else {
				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), deriveErr, "derive_desired_state_failed",
					deps.DurationMs(templateDuration.Milliseconds()))
			}

			metrics.RecordTemplateRenderingDuration(workerPath, "error", templateDuration)
			metrics.RecordTemplateRenderingError(workerPath, "derivation_failed")

			if !isConfigErr || cachedState == nil {
				// Only a config error with a cached state lets the tick go on.
				// Errors are not cached, so the next tick derives again.
				return nil, nil, fmt.Errorf("failed to derive desired state: %w", deriveErr)
			}

			// Keep running on the last good config.
			desired = cachedState
			configErr = deriveErr
		}

		if configErr == nil {
			// Update cache
			s.mu.Lock()
			s.lastUserSpecHash = currentHash
			s.cachedDesiredState = desired
			s.mu.Unlock()

			s.logTrace("derive_desired_state_computed",
				deps.String("hash", currentHash[:8]+"..."),
				deps.DurationMs(templateDuration.Milliseconds()))
			metrics.RecordTemplateRenderingDuration(workerPath, "success", templateDuration)
		}
	}

	if configErr == nil {
		// A good derive clears lastConfigErrorLogged, so a config error that
		// comes back later is logged again, even with the same message.
		s.mu.Lock()
		s.lastConfigErrorLogged = ""
		s.mu.Unlock()
	}

	return desired, configErr, nil
}

// saveDerivedDesiredState saves desired as the stored desired state of
// workerID and returns the document it built. The document also carries the
// merged user spec and the lifecycle flags already stored. Only a failed
// conversion to a document returns an error. A failed read of the stored
// flags skips the save for this tick, and is logged like a failed save.
func (s *Supervisor[TObserved, TDesired]) saveDerivedDesiredState(
	ctx context.Context,
	desired fsmv2.DesiredState,
	workerID string,
	userSpec config.UserSpec,
) (persistence.Document, error) {
	desiredDoc, err := s.toDocument(desired, workerID, "", documentConversion{
		what: "derived desired state",
	})
	if err != nil {
		return nil, err
	}

	// Store the merged user spec as originalUserSpec so observers can verify variable inheritance.
	if userSpec.Config != "" || len(userSpec.Variables.User) > 0 {
		userSpecBytes, marshalErr := json.Marshal(userSpec)
		if marshalErr != nil {
			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "original_user_spec_marshal_failed",
				deps.Err(marshalErr))
		} else {
			var userSpecMap map[string]any
			if unmarshalErr := json.Unmarshal(userSpecBytes, &userSpecMap); unmarshalErr != nil {
				s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "original_user_spec_unmarshal_failed",
					deps.Err(unmarshalErr))
			} else {
				desiredDoc["originalUserSpec"] = userSpecMap
			}
		}
	}

	// Preserve ShutdownRequested and Disabled: both are supervisor operations
	// (shutdown request and the disable-mapping pass) that override DeriveDesiredState.
	// Workers always re-derive these as false, so the persisted value must be carried
	// forward or the disable bit would be clobbered every tick.
	//
	// The store full-replaces on write, so this load-and-rewrite races the
	// explicit setters (requestShutdown / clearShutdownRequested / setDisabled).
	// lifecycleFlagMu serializes them: held across the load and the save, a setter
	// that commits in between is observed by the load on the next tick instead of
	// being overwritten by a stale value (ENG-4971).
	s.lifecycleFlagMu.Lock()

	shutdown, disabled, flagErr := s.storedLifecycleFlags(ctx, workerID)
	if flagErr != nil {
		s.lifecycleFlagMu.Unlock()

		// A failed read must not let the save store a document without
		// the flags, or a pending shutdown request would be wiped. Skip
		// the save for this tick; the next tick retries it.
		s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "stored_desired_state_load_failed",
			deps.Err(flagErr),
			deps.String("worker_id", workerID))

		return desiredDoc, nil
	}

	// The parent's stop comes from the supervisor, not from the stored document, which a restart clears.
	if shutdown || s.isStopRequestedByParent() {
		desiredDoc[FieldShutdownRequested] = true
	}

	// The mark comes from the supervisor, not from the stored document, which AddWorker replaces on a reset.
	if s.isMarkedDeleted() {
		desiredDoc[FieldShutdownRequested] = true
		desiredDoc[FieldDeleted] = true
	}

	if disabled {
		desiredDoc[FieldDisabled] = true
	}

	_, err = s.store.SaveDesired(ctx, s.workerType, workerID, desiredDoc)

	s.lifecycleFlagMu.Unlock()

	if err != nil {
		// Log the error but continue with the tick - the system can recover on the next tick
		// The tickWorker will use the previously saved desired state
		s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "derived_desired_state_save_failed",
			deps.Err(err))
	} else {
		// Per-tick log moved to TRACE for scalability
		s.logTrace("derived_desired_state_saved")
	}

	return desiredDoc, nil
}

// TickAll performs one FSM tick for all workers in the registry.
// Each worker is ticked independently. Errors from one worker do not stop others.
// Returns an aggregated error containing all individual worker errors.
func (s *Supervisor[TObserved, TDesired]) tickAll(ctx context.Context) error {
	s.mu.RLock()

	workerIDs := make([]string, 0, len(s.workers))
	for id := range s.workers {
		workerIDs = append(workerIDs, id)
	}

	s.mu.RUnlock()

	if len(workerIDs) == 0 {
		return nil
	}

	var errs []error

	for _, workerID := range workerIDs {
		if err := s.tickWorker(ctx, workerID); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

// processSignal handles signals from states.
func (s *Supervisor[TObserved, TDesired]) processSignal(ctx context.Context, workerID string, signal fsmv2.Signal) error {
	s.logTrace("lifecycle",
		deps.String("lifecycle_event", "signal_processing"),
		deps.Int("signal", int(signal)))

	switch signal {
	case fsmv2.SignalNone:
		// Normal operation
		return nil
	case fsmv2.SignalNeedsRemoval:
		s.logger.Debug("worker_removal_signaled")

		// During shutdown, demote a pending restart to plain removal so the
		// shutdown sequence can complete. The lock here ensures that a
		// concurrent Shutdown() setting started=false is fully visible before
		// shouldRestart is evaluated.
		s.mu.Lock()

		shouldRestart := s.started.Load() && s.pendingRestart[workerID]
		if s.pendingRestart[workerID] {
			// Clean up maps unconditionally so no stale entries remain during drain.
			delete(s.pendingRestart, workerID)
			delete(s.restartRequestedAt, workerID)
		}

		s.mu.Unlock()

		if shouldRestart {
			s.logger.Debug("worker_restarting",
				deps.HierarchyPath(s.GetHierarchyPathUnlocked()),
				deps.String("target_worker_id", workerID),
				deps.Reason("restart requested after graceful shutdown"))

			return s.handleWorkerRestart(ctx, workerID)
		}

		if s.removalWaitsForChildren(workerID) {
			return nil
		}

		// Original removal flow continues below...
		s.mu.Lock()

		workerCtx, exists := s.workers[workerID]
		if !exists {
			s.mu.Unlock()

			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "worker_removal_not_found",
				deps.String("target_worker_id", workerID))

			return errors.New("worker not found in registry")
		}

		// Diagnostic logging: show children before removal
		childCount := len(s.children)

		childrenToCleanup := make(map[string]SupervisorInterface)
		if childCount > 0 {
			childNames := make([]string, 0, childCount)
			for name, child := range s.children {
				childNames = append(childNames, name)
				childrenToCleanup[name] = child // Capture children for cleanup outside lock
			}

			s.logger.Debug("worker_removal_has_children",
				deps.Int("child_count", childCount),
				deps.Any("children", childNames))
		}

		// Tombstone while s.mu is held and the id is still in s.workers.
		// AddWorker refuses an id in s.workers, so a worker added again with
		// this id clears the tombstone only after this write.
		s.tombstoneWorker(ctx, workerID, workerCtx.identity.HierarchyPath)

		removalDone := make(chan struct{})
		s.removing[workerID] = removalDone
		s.mu.Unlock()

		// Clean up children outside parent lock to avoid deadlock with GetChildren/calculateHierarchySize.
		for name, child := range childrenToCleanup {
			s.logger.Debug("child_supervisor_shutdown",
				deps.String("child_name", name),
				deps.String("context", "post_graceful_cleanup"))

			// child.Shutdown() is idempotent and synchronous (see lifecycle.go Shutdown's
			// started-flag guard). Subsequent removal-cascade calls to the same child early-return.
			child.Shutdown()

			// Remove from parent's children map (requires lock)
			s.mu.Lock()
			delete(s.children, name)
			s.mu.Unlock()
		}

		// Capture terminal state (e.g., "Stopped") before shutdown
		if workerCtx.collector.IsRunning() {
			collectCtx, cancel := context.WithTimeout(ctx, s.collectorHealth.observationTimeout)

			if err := workerCtx.collector.CollectFinalObservation(collectCtx); err != nil {
				s.logger.Debug("final_observation_failed",
					deps.Err(err),
					deps.HierarchyPath(workerCtx.identity.HierarchyPath))
			}

			cancel()
		}

		s.stopWorker(ctx, workerCtx)

		// Shutdown's drain ends when no workers remain and then cancels the
		// context the collector runs on. The worker therefore leaves s.workers
		// only after its final observation, so that cancel cannot skip it.
		s.mu.Lock()
		delete(s.workers, workerID)
		delete(s.removing, workerID)
		delete(s.removalWaitSince, workerID)
		// Once the lock is released, an AddWorker can register a worker and
		// replace s.logger, so read it while the lock is held.
		logger := s.logger
		s.mu.Unlock()
		close(removalDone)

		logger.Debug("worker_removed_successfully",
			deps.Int("children_cleaned", childCount))

		return nil
	case fsmv2.SignalNeedsRestart:
		s.logger.Info("worker_restart_requested",
			deps.HierarchyPath(s.GetHierarchyPathUnlocked()),
			deps.String("target_worker_id", workerID),
			deps.Reason("worker signaled unrecoverable error"))

		// Mark for restart (will be checked when SignalNeedsRemoval is received)
		s.mu.Lock()
		s.pendingRestart[workerID] = true
		s.restartRequestedAt[workerID] = time.Now()
		s.mu.Unlock()

		// Request graceful shutdown - worker will go through cleanup states
		if err := s.requestShutdown(ctx, workerID, "restart_requested"); err != nil {
			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "restart_shutdown_request_failed",
				deps.Err(err),
				deps.String("target_worker_id", workerID))
			// Continue anyway - we want to restart even if request fails
		}

		return nil
	default:
		unknownSignalErr := fmt.Errorf("unknown signal: %d", signal)
		s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), unknownSignalErr, "unknown_signal_received",
			deps.String("target_worker_id", workerID),
			deps.Int("signal", int(signal)))

		return unknownSignalErr
	}
}

// A child supervisor has no tick loop, so a Shutdown() inside this tick would end the children without running their stop states.
func (s *Supervisor[TObserved, TDesired]) removalWaitsForChildren(workerID string) bool {
	// Each level below waits up to childShutdownTimeout for its own children, so the wait covers every level.
	levelsBelow := s.calculateSubtreeHeight() - 1
	waitLimit := s.childShutdownTimeout * time.Duration(levelsBelow)

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.children) == 0 {
		return false
	}

	// During Shutdown() the children were already shut down before the drain, and a child whose drain timed out still lists its workers.
	if !s.started.Load() {
		return false
	}

	waitSince, waiting := s.removalWaitSince[workerID]
	if !waiting {
		s.removalWaitSince[workerID] = time.Now()
		s.logger.Debug("worker_removal_waits_for_children",
			deps.Int("child_count", len(s.children)))

		return true
	}

	waited := time.Since(waitSince)
	if waited < waitLimit {
		return true
	}

	// A deleted child's re-add wait can start after this wait, so the reconciliation that reaps the child ends it.
	if s.childAwaitsReAddLocked() {
		return true
	}

	s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "worker_removal_children_timeout",
		deps.Int("child_count", len(s.children)),
		deps.Duration("waited", waited))

	return false
}

// tombstoneTimeout bounds Tombstone, which runs under s.mu.
const tombstoneTimeout = 5 * time.Second

// tombstoneWorker tombstones a removed worker's documents. Nothing retries a
// failed Tombstone, so the documents then stay as if the worker still ran
// (ENG-6348).
func (s *Supervisor[TObserved, TDesired]) tombstoneWorker(ctx context.Context, workerID string, hierarchyPath string) {
	// Shutdown may already have cancelled ctx, and the tombstone must still be
	// written. A store may honour cancellation, so the write runs on a context
	// detached from ctx, bounded by tombstoneTimeout.
	markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tombstoneTimeout)
	defer cancel()

	if err := s.store.Tombstone(markCtx, s.workerType, workerID, "supervisor"); err != nil {
		s.logger.SentryWarn(deps.FeatureFSMv2, hierarchyPath, "worker_removal_tombstone_failed",
			deps.Err(err),
			deps.String("target_worker_id", workerID))
	}
}

// checkRestartTimeouts recreates workers whose graceful restart took longer than DefaultGracefulRestartTimeout.
func (s *Supervisor[TObserved, TDesired]) checkRestartTimeouts(ctx context.Context) {
	for _, workerID := range s.takeTimedOutRestarts() {
		s.logger.Info("worker_restart_force_reset",
			deps.HierarchyPath(s.GetHierarchyPathUnlocked()),
			deps.String("target_worker_id", workerID))

		if err := s.handleWorkerRestart(ctx, workerID); err != nil {
			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "restart_force_reset_failed",
				deps.Err(err),
				deps.String("target_worker_id", workerID))
		}
	}
}

// takeTimedOutRestarts removes the timed-out pending restarts and returns the workers to recreate; during shutdown it returns none.
func (s *Supervisor[TObserved, TDesired]) takeTimedOutRestarts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	var timedOut []string

	for workerID := range s.pendingRestart {
		requestedAt, exists := s.restartRequestedAt[workerID]
		if !exists {
			continue
		}

		waited := time.Since(requestedAt)
		if waited <= DefaultGracefulRestartTimeout {
			continue
		}

		s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "restart_graceful_timeout",
			deps.String("target_worker_id", workerID),
			deps.Duration("timeout", DefaultGracefulRestartTimeout),
			deps.Duration("waited", waited))

		delete(s.pendingRestart, workerID)
		delete(s.restartRequestedAt, workerID)

		if _, workerExists := s.workers[workerID]; !workerExists || !s.started.Load() {
			continue
		}

		timedOut = append(timedOut, workerID)
	}

	return timedOut
}

// buildObservedStateName constructs the observed state name from a lifecycle phase and state string.
// Format: phase.Prefix() + lowercase(state.String()), except PhaseStopped which has no suffix.
func buildObservedStateName(phase config.LifecyclePhase, state fsmv2.State[any, any]) string {
	prefix := phase.Prefix()
	if phase == config.PhaseStopped {
		return prefix
	}

	return prefix + strings.ToLower(state.String())
}

// getString extracts a string value from a document map with a default fallback.
func getString(doc interface{}, key string, defaultValue string) string {
	if doc == nil {
		return defaultValue
	}

	docMap, ok := doc.(map[string]interface{})
	if !ok {
		return defaultValue
	}

	val, ok := docMap[key]
	if !ok {
		return defaultValue
	}

	str, ok := val.(string)
	if !ok {
		return defaultValue
	}

	return str
}

func (s *Supervisor[TObserved, TDesired]) restartCollector(ctx context.Context, workerID string) error {
	// Acquire lock to access mutable collectorHealth fields (restartCount, lastRestart)
	// Note: maxRestartAttempts is immutable (set in constructor), no lock needed for read
	s.mu.Lock()

	if s.collectorHealth.restartCount >= s.collectorHealth.maxRestartAttempts {
		// Capture values before unlocking to avoid data race in panic message
		restartCount := s.collectorHealth.restartCount
		maxRestartAttempts := s.collectorHealth.maxRestartAttempts
		s.mu.Unlock()
		panic(fmt.Sprintf("supervisor bug: RestartCollector called with restartCount=%d >= maxRestartAttempts=%d (should have escalated to shutdown)",
			restartCount, maxRestartAttempts))
	}

	// Non-blocking backoff: check if sufficient time has elapsed since last restart.
	// This allows the tick loop to complete quickly (<100ms) instead of blocking.
	// The backoff increases with each restart attempt: 2s, 4s, 6s, etc.
	backoff := time.Duration((s.collectorHealth.restartCount+1)*2) * time.Second

	// If this is not the first restart, check if backoff period has elapsed
	if !s.collectorHealth.lastRestart.IsZero() {
		elapsed := time.Since(s.collectorHealth.lastRestart)
		if elapsed < backoff {
			restartCount := s.collectorHealth.restartCount
			s.mu.Unlock()

			// Backoff not yet elapsed - skip this restart attempt (non-blocking)
			s.logger.Debug("collector_restart_backoff",
				deps.Int("restart_attempt", restartCount),
				deps.Duration("backoff_remaining", backoff-elapsed))

			return nil
		}
	}

	// Proceed with restart
	s.collectorHealth.restartCount++
	s.collectorHealth.lastRestart = time.Now()

	// Capture values for logging after unlock
	restartCount := s.collectorHealth.restartCount
	maxRestartAttempts := s.collectorHealth.maxRestartAttempts
	s.mu.Unlock()

	// Tiered escalation: use SentryError when 50%+ of max attempts used
	if restartCount >= maxRestartAttempts/2 {
		escalationRisk := "high"
		if restartCount == maxRestartAttempts-1 {
			escalationRisk = "imminent"
		}

		s.logger.SentryWarn(deps.FeatureForWorker(s.workerType), s.GetHierarchyPathUnlocked(), "collector_restarting",
			deps.Err(fmt.Errorf("collector restart attempt %d of %d", restartCount, maxRestartAttempts)),
			deps.Int("restart_attempt", restartCount),
			deps.Int("max_attempts", maxRestartAttempts),
			deps.Duration("backoff", backoff),
			deps.String("escalation_risk", escalationRisk))
	} else {
		s.logger.SentryWarn(deps.FeatureForWorker(s.workerType), s.GetHierarchyPathUnlocked(), "collector_restarting",
			deps.Int("restart_attempt", restartCount),
			deps.Int("max_attempts", maxRestartAttempts),
			deps.Duration("backoff", backoff))
	}

	s.mu.RLock()
	workerCtx, exists := s.workers[workerID]
	s.mu.RUnlock()

	if !exists {
		notFoundErr := errors.New("worker not found")
		s.logger.SentryError(deps.FeatureForWorker(s.workerType), s.GetHierarchyPathUnlocked(), notFoundErr, "collector_restart_worker_not_found",
			deps.String("target_worker_id", workerID))

		return notFoundErr
	}

	workerCtx.mu.Lock()
	workerCtx.collectorRestarts++
	workerCtx.mu.Unlock()

	if workerCtx.collector != nil {
		workerCtx.collector.Restart()
	}

	return nil
}

func (s *Supervisor[TObserved, TDesired]) checkDataFreshness(observedAt time.Time, hierarchyPath string) bool {
	age := time.Since(observedAt)

	// During shutdown, log at DEBUG instead of WARN to avoid noisy logs
	// when collectors are already stopped and data is expected to be stale.
	isShuttingDown := !s.started.Load()

	if s.freshnessChecker.IsTimeout(observedAt) {
		s.logFreshnessWarning(isShuttingDown, hierarchyPath, "data_timeout", age, s.collectorHealth.timeout)

		return false
	}

	if !s.freshnessChecker.Check(observedAt) {
		s.logFreshnessWarning(isShuttingDown, hierarchyPath, "data_stale", age, s.collectorHealth.staleThreshold)

		return false
	}

	return true
}

// logFreshnessWarning logs a data freshness issue at DEBUG during shutdown (expected) or SentryWarn otherwise.
func (s *Supervisor[TObserved, TDesired]) logFreshnessWarning(isShuttingDown bool, hierarchyPath, msg string, age, threshold time.Duration) {
	if isShuttingDown {
		s.logger.Debug(msg+"_during_shutdown",
			deps.Duration("age", age),
			deps.Duration("threshold", threshold))
	} else {
		s.logger.SentryWarn(deps.FeatureForWorker(s.workerType), hierarchyPath, msg,
			deps.Duration("age", age),
			deps.Duration("threshold", threshold))
	}
}

func (s *Supervisor[TObserved, TDesired]) logHeartbeat() {
	s.mu.RLock()
	workerCount := len(s.workers)
	childCount := len(s.children)

	workerStates := make(map[string]string, workerCount)
	workerReasons := make(map[string]string, workerCount)

	for id, workerCtx := range s.workers {
		workerCtx.mu.RLock()

		if workerCtx.currentState != nil {
			workerStates[id] = workerCtx.currentState.String()
		} else {
			workerStates[id] = "no_state_machine"
		}

		if workerCtx.currentStateReason != "" {
			workerReasons[id] = workerCtx.currentStateReason
		}

		workerCtx.mu.RUnlock()
	}

	s.mu.RUnlock()

	s.logger.Debug("supervisor_heartbeat",
		deps.HierarchyPath(s.GetHierarchyPathUnlocked()),
		deps.Any("tick", atomic.LoadUint64(&s.tickCount)),
		deps.Int("workers", workerCount),
		deps.Int("children", childCount),
		deps.Any("worker_states", workerStates),
		deps.Any("worker_reasons", workerReasons),
		deps.Int("active_actions", s.actionExecutor.GetActiveActionCount()))
}

func (s *Supervisor[TObserved, TDesired]) getRecoveryStatus() string {
	attempts := s.healthChecker.backoff.GetAttempts()
	if attempts < 3 {
		return "attempting_recovery"
	} else if attempts < 5 {
		return "persistent_failure"
	}

	return "escalation_imminent"
}

func (s *Supervisor[TObserved, TDesired]) getEscalationSteps(childName string) string {
	steps := map[string]string{
		"dfc_read": "1) Check Redpanda logs 2) Verify network connectivity 3) Restart Redpanda manually",
		"benthos":  "1) Check Benthos logs 2) Verify OPC UA server reachable 3) Restart Benthos manually",
	}
	if step, ok := steps[childName]; ok {
		return step
	}

	return "1) Check component logs 2) Verify network connectivity 3) Restart component manually"
}

// workerPath is the hierarchy path of the worker whose children these are:
// the worker whose lastRenderedChildren the caller's tick used. A child that
// is not in specs is marked deleted when deleteMissing is true; otherwise it
// is only requested to shut down.
func (s *Supervisor[TObserved, TDesired]) reconcileChildren(specs []config.ChildSpec, workerPath string, deleteMissing bool) error {
	startTime := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	var addedCount, updatedCount, removedCount int

	specNames := make(map[string]bool)
	for _, spec := range specs {
		specNames[spec.Name] = true

		if child, exists := s.children[spec.Name]; exists {
			s.logTrace("lifecycle",
				deps.String("lifecycle_event", "child_update"),
				deps.String("child_name", spec.Name),
				deps.String("parent_worker_type", s.workerType))

			// A name listed again while its child is removed waits: the child is created again once the old one is reaped.
			if s.pendingRemoval[spec.Name] {
				s.logger.Info("child_relisted_waits_for_removal",
					deps.String("child_name", spec.Name))

				continue
			}

			// Merge parent User variables with child's (child overrides parent)
			// Direct access is safe here - reconcileChildren holds s.mu.Lock()
			childUserSpec := spec.UserSpec
			childUserSpec.Variables = config.Merge(s.userSpec.Variables, spec.UserSpec.Variables)
			child.updateUserSpec(childUserSpec)

			updatedCount++
		} else {
			s.logTrace("lifecycle",
				deps.String("lifecycle_event", "child_add_start"),
				deps.String("child_name", spec.Name),
				deps.String("child_worker_type", spec.WorkerType),
				deps.String("parent_worker_type", s.workerType))

			s.logger.Debug("child_adding",
				deps.String("child_name", spec.Name),
				deps.String("child_worker_type", spec.WorkerType))

			addedCount++

			// Merge parent dependencies with child's (child overrides parent)
			mergedDeps := config.MergeDependencies(s.deps, spec.Dependencies)

			s.logTrace("lifecycle",
				deps.String("lifecycle_event", "dependencies_merged"),
				deps.String("child_name", spec.Name),
				deps.Int("parent_dep_count", len(s.deps)),
				deps.Int("child_dep_count", len(spec.Dependencies)),
				deps.Int("merged_dep_count", len(mergedDeps)))

			childConfig := Config{
				WorkerType:              spec.WorkerType,
				Store:                   s.store,
				Logger:                  s.baseLogger, // Important: Use un-enriched logger to prevent duplicate "worker" fields
				TickInterval:            s.tickInterval,
				GracefulShutdownTimeout: s.gracefulShutdownTimeout,
				ChildShutdownTimeout:    s.childShutdownTimeout,
				EnableTraceLogging:      s.enableTraceLogging,
				Dependencies:            mergedDeps,
				// Share the same forceExit channel across the hierarchy so a single
				// close (from cmd/main.go on a second SIGTERM) breaks every level's
				// drain simultaneously.
				ForceExit: s.forceExit,
			}

			// Use factory to create child supervisor with proper type
			rawSupervisor, err := factory.NewSupervisorByType(spec.WorkerType, childConfig)
			if err != nil {
				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), err, "child_supervisor_creation_failed",
					deps.String("child_name", spec.Name))

				continue
			}

			childSupervisor, ok := rawSupervisor.(SupervisorInterface)
			if !ok {
				typeErr := fmt.Errorf("factory returned %T (expected SupervisorInterface)", rawSupervisor)
				s.logger.SentryError(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), typeErr, "factory_invalid_supervisor_type",
					deps.String("child_name", spec.Name))

				continue
			}

			// Merge parent User variables with child's (child overrides parent)
			// Direct access is safe here - reconcileChildren holds s.mu.Lock()
			childUserSpec := spec.UserSpec
			childUserSpec.Variables = config.Merge(s.userSpec.Variables, spec.UserSpec.Variables)
			childSupervisor.updateUserSpec(childUserSpec)
			childSupervisor.setParent(s, s.workerType)

			// Compute child's hierarchy path: parent path + child segment
			// Format: "parentID(parentType)/childID(childType)"
			childID := spec.Name + "-001"

			// Get parent's full hierarchy path from first worker's stored identity
			// (uses stored identity for consistency with how paths are assigned)
			var parentPath string

			for _, wCtx := range s.workers {
				if wCtx.identity.HierarchyPath != "" {
					parentPath = wCtx.identity.HierarchyPath

					break
				}
			}

			childPath := fmt.Sprintf("%s/%s(%s)", parentPath, childID, spec.WorkerType)

			// Create worker identity with hierarchy path for logging context
			childIdentity := deps.Identity{
				ID:            childID,
				Name:          spec.Name,
				WorkerType:    spec.WorkerType,
				HierarchyPath: childPath,
			}

			// Use factory to create worker instance with un-enriched logger
			// Important: Pass baseLogger to prevent duplicate "worker" fields
			// Use mergedDeps to include both parent and child-specific dependencies
			childWorker, err := factory.NewWorkerByType(spec.WorkerType, childIdentity, s.baseLogger, s.store, mergedDeps)
			if err != nil {
				s.logger.SentryError(deps.FeatureFSMv2, childPath, err, "child_worker_creation_failed",
					deps.String("child_name", spec.Name),
					deps.WorkerType(spec.WorkerType))

				continue
			}

			// Add worker to child supervisor
			if err := childSupervisor.AddWorker(childIdentity, childWorker); err != nil {
				// A config error holds the child back and is logged once at
				// Info, outside Sentry. See "Config errors" in the package doc.
				var cfgErr *config.ConfigError
				if errors.As(err, &cfgErr) {
					s.markChildCreateConfigError(spec.Name)
					s.logChildConfigErrorOnce(spec.Name, cfgErr)
				} else {
					// Only the latest attempt decides whether the child is held
					// back, so a failure for another reason ends the hold.
					s.clearChildCreateConfigError(spec.Name)
					s.logger.SentryError(deps.FeatureFSMv2, childPath, err, "child_supervisor_add_worker_failed",
						deps.String("child_name", spec.Name))
				}

				continue
			}

			// Save initial desired state for child (empty document to avoid nil on first tick)
			childDesiredCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

			desiredDoc := persistence.Document{
				FieldID:                childIdentity.ID,
				FieldShutdownRequested: false,
			}
			if _, err := s.store.SaveDesired(childDesiredCtx, spec.WorkerType, childIdentity.ID, desiredDoc); err != nil {
				s.logger.SentryWarn(deps.FeatureFSMv2, childPath, "child_initial_desired_state_save_failed",
					deps.Err(err),
					deps.String("child_name", spec.Name))
			}

			cancel()

			s.children[spec.Name] = childSupervisor
			// The child was created: a later config error for it is logged
			// again, and if it goes missing the reducer warns again.
			// reconcileChildren holds s.mu, so the maps are already protected.
			delete(s.childConfigErrorLogged, spec.Name)
			s.clearChildCreateConfigError(spec.Name)

			s.logTrace("lifecycle",
				deps.String("lifecycle_event", "child_add_complete"),
				deps.String("child_name", spec.Name),
				deps.String("parent_worker_type", s.workerType))

			// Start child supervisor if parent is already started.
			// Use StartAsChild() instead of Start() - children don't have their own tick loop.
			// The parent ticks children synchronously during its own tick().
			if childCtx, started := s.getStartedContext(); started {
				if childCtx.Err() == nil {
					childSupervisor.StartAsChild(childCtx)
				} else {
					s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "child_start_skipped_context_cancelled",
						deps.String("child_name", spec.Name))
				}
			}
		}
	}

	// applyDisableMapping propagates ChildSpec.Enabled into each child's IsDisabled bit.
	// Runs inside reconcileChildren, after the per-spec exists-check and before despawn.
	// Nil specs are a no-op: leaf workers legitimately return nil from GetChildrenSpecs.
	if specs != nil {
		s.applyDisableMapping(context.Background(), specs)
	}

	// Phase 1: delete or stop the children not in specs. Each one stays until its workers signal removal.
	for name, child := range s.children {
		if specNames[name] || child == nil {
			continue
		}

		if deleteMissing {
			child.MarkDeleted()
		}

		if s.pendingRemoval[name] {
			continue
		}

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "child_shutdown_requested"),
			deps.String("child_name", name),
			deps.String("parent_worker_type", s.workerType))

		s.pendingRemoval[name] = true

		if deleteMissing {
			continue
		}

		if err := child.RequestShutdown(context.Background(), "parent_stopping"); err != nil {
			s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "child_shutdown_request_failed",
				deps.Err(err),
				deps.String("child_name", name))
		}
	}

	// Phase 2: Complete removal of children that have finished shutdown.
	//
	// First pass: collect the children that are ready to reap. This runs under
	// parent.mu so the s.pendingRemoval / s.children reads are race-free.
	type childToReap struct {
		child SupervisorInterface
		name  string
	}

	var reapList []childToReap

	for name := range s.pendingRemoval {
		child := s.children[name]
		if child == nil {
			delete(s.pendingRemoval, name)

			continue
		}

		// Check if child has no more workers (all emitted SignalNeedsRemoval)
		if len(child.ListWorkers()) != 0 {
			continue
		}

		if s.childReAddStillAwaited(name, child) {
			continue
		}

		s.logTrace("lifecycle",
			deps.String("lifecycle_event", "child_remove_start"),
			deps.String("child_name", name),
			deps.String("parent_worker_type", s.workerType))

		s.logger.Debug("child_shutdown_complete",
			deps.String("child_name", name))

		reapList = append(reapList, childToReap{name: name, child: child})
	}

	// Second pass: release parent.mu around child.Shutdown(). Each Shutdown can
	// block up to the child's cascaded drain budget (gracefulShutdownTimeout ×
	// the child's subtree height — ~5s per level by default), and
	// holding parent.mu through it would stall this supervisor's tickLoop on
	// any runtime spec-change that removes a child. The captured references stay
	// valid: child.Shutdown() is idempotent, so concurrent callers are benign,
	// and we re-acquire the lock to delete from the parent's maps below.
	if len(reapList) > 0 {
		s.mu.Unlock()

		for _, item := range reapList {
			item.child.Shutdown()
		}

		s.mu.Lock()

		// Third pass: under lock again, finalize bookkeeping.
		for _, item := range reapList {
			delete(s.children, item.name)
			delete(s.pendingRemoval, item.name)

			s.logTrace("lifecycle",
				deps.String("lifecycle_event", "child_remove_complete"),
				deps.String("child_name", item.name),
				deps.String("parent_worker_type", s.workerType))

			removedCount++
		}
	}

	duration := time.Since(startTime)
	// Log at DEBUG for all reconciliation completions
	if addedCount > 0 || removedCount > 0 {
		// Topology changed
		s.logger.Debug("child_reconciliation_completed",
			deps.Int("added", addedCount),
			deps.Int("updated", updatedCount),
			deps.Int("removed", removedCount),
			deps.DurationMs(duration.Milliseconds()))
	} else if updatedCount > 0 {
		// Updates only - DEBUG level (per-tick noise)
		s.logger.Debug("child_reconciliation_completed",
			deps.Int("updated", updatedCount),
			deps.DurationMs(duration.Milliseconds()))
	}

	metrics.RecordReconciliation(workerPath, "success", duration)

	return nil
}

// applyDisableMapping propagates ChildSpec.Enabled into each child's IsDisabled bit.
// Called inside reconcileChildren (parent.mu held). Acquires per-child locks internally.
// Nil specs are a no-op: leaf workers return nil from GetChildrenSpecs every tick.
//
// Precedence:
//   - IsShutdownRequested=true → terminal removal (wins over IsDisabled)
//   - IsDisabled=true          → stay resident in Stopped, do not resume
//   - both false               → normal, resume when desired
func (s *Supervisor[TObserved, TDesired]) applyDisableMapping(ctx context.Context, specs []config.ChildSpec) {
	if specs == nil {
		return
	}

	for _, spec := range specs {
		// capture for closure

		// Per-iteration panic recovery: one misbehaving child must not stop all reductions.
		func() {
			defer func() {
				if r := recover(); r != nil {
					err := fmt.Errorf("panic: %v\n%s", r, debug.Stack())
					s.handleDisableMappingError(spec, err)
				}
			}()

			child, exists := s.children[spec.Name]
			if !exists {
				if spec.Enabled && s.childHeldBackByConfigError(spec.Name) {
					// The child is missing because its config error holds it
					// back. That error was already logged, so this stays out of
					// Sentry.
					s.logger.Debug("reducer_child_not_found_config_error",
						deps.String("child_name", spec.Name))

					return
				}

				if spec.Enabled {
					// Enabled=true + not found = unexpected (WARN).
					s.handleDisableMappingError(spec, persistence.ErrNotFound)
				}

				// Enabled=false + not found = expected during teardown (DEBUG).
				return
			}

			if err := child.SetDisabled(ctx, !spec.Enabled); err != nil {
				s.handleDisableMappingError(spec, err)
			}
		}()
	}
}

// handleDisableMappingError logs with per-(childName,errorClass) flood suppression.
// ErrNotFound + Enabled=true → WARN + CaptureEvent (unexpected).
// ErrNotFound + Enabled=false → DEBUG (expected during teardown).
func (s *Supervisor[TObserved, TDesired]) handleDisableMappingError(spec config.ChildSpec, err error) {
	errClass := s.classifyDisableMappingError(err)
	key := disableMappingSuppressKey{childName: spec.Name, errorClass: errClass}

	entry := s.disableMappingErrors[key]
	entry.count++

	now := time.Now()
	if now.Sub(entry.lastSeen) < disableMappingErrorSuppressionWindow {
		s.disableMappingErrors[key] = entry

		return
	}

	entry.lastSeen = now
	s.disableMappingErrors[key] = entry

	isErrNotFound := errors.Is(err, persistence.ErrNotFound)

	if isErrNotFound && !spec.Enabled {
		// Disabled child not found during teardown: expected, debug-level.
		// Log key intentionally retains the historical "reducer" name to keep
		// Sentry/log issue grouping stable across the applyDisableMapping rename.
		s.logger.Debug("reducer_child_not_found_disabled",
			deps.String("child_name", spec.Name),
			deps.Int("suppressed_count", entry.count))

		return
	}

	// Sentry key intentionally retains the historical "reducer" name to keep
	// issue grouping stable across the applyDisableMapping rename.
	s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "reducer_error",
		deps.String("child_name", spec.Name),
		deps.String("error_class", errClass),
		deps.Err(err),
		deps.Int("suppressed_count", entry.count))
}

// classifyDisableMappingError maps an error to a stable string class for suppression keying.
func (s *Supervisor[TObserved, TDesired]) classifyDisableMappingError(err error) string {
	if errors.Is(err, persistence.ErrNotFound) {
		return "not_found"
	}

	return "other"
}

// childReAddWaited returns how long a deleted child has waited for its
// retryable re-add, counted from the deletion mark or from when the re-add
// became pending, whichever is later. It returns false when the child does
// not wait for a re-add.
func childReAddWaited(child SupervisorInterface) (time.Duration, bool) {
	markedAt, marked := child.DeletionMarkedAt()
	if !marked {
		return 0, false
	}

	reAddSince, retryable := child.RetryableReAddSince()
	if !retryable {
		return 0, false
	}

	waitStart := markedAt
	if reAddSince.After(waitStart) {
		waitStart = reAddSince
	}

	return time.Since(waitStart), true
}

// childAwaitsReAddLocked reports whether a child still waits for its re-add,
// or its wait is over and this tick's reconciliation reaps it. The caller holds s.mu.
func (s *Supervisor[TObserved, TDesired]) childAwaitsReAddLocked() bool {
	for name, child := range s.children {
		waited, waiting := childReAddWaited(child)
		if !waiting {
			continue
		}

		if waited < DefaultPendingReAddRemovalWait {
			return true
		}

		if s.pendingRemoval[name] && len(child.ListWorkers()) == 0 {
			return true
		}
	}

	return false
}

// childReAddStillAwaited reports whether a deleted child without workers still gets time to re-add the worker that cleans up after it.
func (s *Supervisor[TObserved, TDesired]) childReAddStillAwaited(name string, child SupervisorInterface) bool {
	waited, waiting := childReAddWaited(child)
	if !waiting {
		return false
	}

	if waited < DefaultPendingReAddRemovalWait {
		return true
	}

	s.logger.SentryWarn(deps.FeatureFSMv2, s.GetHierarchyPathUnlocked(), "child_removed_with_pending_re_add",
		deps.String("child_name", name),
		deps.Duration("waited", waited))

	return false
}
