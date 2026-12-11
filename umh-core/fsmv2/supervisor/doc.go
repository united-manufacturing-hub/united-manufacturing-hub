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

// Package supervisor provides the orchestration layer for FSMv2 workers.
//
// # Overview
//
// The Supervisor manages the complete lifecycle of FSMv2 workers through a
// deterministic tick loop. It coordinates observation collection, desired state
// derivation, state machine evaluation, and asynchronous action execution.
//
// For the core FSMv2 interfaces (Worker, State, Action), see ../api.go.
// For the Triangle Model and architecture overview, see ../doc.go.
//
// # Supervisor responsibilities
//
// The Supervisor handles:
//   - Worker lifecycle management (add, remove, restart)
//   - Observation collection via Collector (separate goroutine)
//   - Desired state derivation and template expansion
//   - State machine evaluation and transition logic
//   - Asynchronous action execution via ActionExecutor
//   - Hierarchical composition (parent-child worker trees)
//   - Infrastructure health monitoring with circuit breaker
//   - Data freshness validation with collector restart
//   - Graceful shutdown coordination
//
// The Supervisor does not:
//   - Execute actions synchronously (delegated to ActionExecutor)
//   - Implement business logic (delegated to Worker and State)
//   - Manage state transitions (delegated to State.Next())
//
// # Tick loop
//
// The tick() method executes four phases in priority order. Each tick completes
// in under 10ms, supporting high frequency calls (100Hz+).
//
// ## Phase 1: Infrastructure supervision
//
// Verifies child consistency via InfrastructureHealthChecker.
//
// Circuit breaker pattern:
//   - Opens on failure, skips rest of tick
//   - Child restart handled with exponential backoff
//   - Max 5 attempts in 5-minute window (DefaultMaxInfraRecoveryAttempts)
//   - Escalates to manual intervention after exhausting attempts
//
// Completes in under 1ms without blocking.
//
// See infrastructure_health.go for implementation details.
//
// ## Phase 0.5: Variable injection
//
// Injects variables into UserSpec before template expansion:
//
// Global variables:
//   - From management system (fleet-wide configuration)
//   - Available as {{ .global.key }} in templates
//
// Internal variables:
//   - supervisorID: Supervisor's worker ID
//   - createdAt: Worker creation timestamp
//   - bridgedBy: Parent worker ID (if applicable)
//   - Available as {{ .internal.key }} in templates
//
// User variables:
//   - From UserSpec.Variables.User (preserved, not overwritten)
//   - Available as {{ .key }} in templates (flattened namespace)
//
// Variables are available for template expansion in DeriveDesiredState().
//
// See config/variables.go for the VariableBundle struct definition.
//
// ## Phase 0: Hierarchical composition
//
// Derives desired state and reconciles the worker hierarchy.
//
// DeriveDesiredState:
//   - Worker implementation returns DesiredState with ChildrenSpecs
//   - Template expansion using injected variables
//   - Result cached based on UserSpec hash
//   - Cache invalidated when UserSpec changes
//
// When the derive fails with a config error, a running worker keeps ticking
// on the desired state of its last good config. The "Config errors" section
// below explains how the supervisor handles config errors.
//
// Reconcile children:
//   - Creates child supervisors for new ChildrenSpecs
//   - Updates existing children with new UserSpec
//   - Requests graceful shutdown for removed children
//   - Removes children after workers complete shutdown
//   - Propagates errors (halts reconciliation on failure)
//
// Apply disable mapping:
//   - ChildSpec.Enabled determines whether each child should run
//   - Enabled=false leaves the child resident in Stopped (not despawned)
//
// Recursively tick children:
//   - Ticks all children in hierarchy order
//   - Logs errors but does not propagate them (isolation)
//
// See config/childspec.go for ChildSpec definition and reconciliation logic.
//
// ## Phase 2: Async action execution
//
// Evaluates state machine and executes actions asynchronously.
//
// State machine evaluation:
//   - Loads fresh snapshot from database
//   - Calls state.Next() with snapshot
//   - Returns next state, signal, and optional action
//
// Action execution:
//   - Actions execute in global worker pool (non-blocking)
//   - Default timeout: 30 seconds per action attempt
//   - Retry handled by tick-based re-evaluation (no exponential backoff)
//   - Action-observation gating prevents duplicate actions
//
// See internal/execution/doc.go for ActionExecutor details.
//
// # Per-worker tick steps
//
// The tickWorker() method processes a single worker through these steps:
//
// 1. Load snapshot from database
//
// Loads the freshest Identity, ObservedState, and DesiredState from database.
// The snapshot provides an immutable view of the worker's state.
//
// Invariant I16: ObservedState must never be nil.
//
// 2. Check data freshness (Invariant I3)
//
// Verifies observation timestamp is recent:
//   - Stale threshold: Data older than expected but not yet timeout
//   - Timeout threshold: Data old enough to indicate collector failure
//
// The check also runs while a worker stops or is deleted, because cleanup
// acts on what the observation reports. Only a worker asked to stop during the
// exit drain skips it, because no reset can happen then; a running worker keeps
// the check during the exit drain as well. The exit drain starts when the root
// supervisor shuts down; a child that its parent shuts down while umh-core
// runs keeps the check.
//
// On timeout:
//   - Restarts collector with linear backoff
//   - Max restart attempts: 3 (DefaultMaxRestartAttempts)
//   - Escalates to a reset of the worker if max attempts exhausted. The first reset of a
//     run goes to Sentry at once; each further reset waits CollectorResetBackoffInitial,
//     doubled per reset up to CollectorResetBackoffMax. A fresh observation ends the run.
//   - Requests the reset once: while a restart is pending, whether the worker
//     signalled it or the collector caused it, no second one is requested, and
//     the worker stays paused until its observation is fresh again or the
//     restart timeout recreates it. The collector restarts above still run.
//   - Requests no reset during Shutdown(), because no restart runs then: a child
//     that its parent shuts down stays paused until its drain budget ends
//
// States assume data is fresh, except a stopping worker's states during the exit drain.
//
// 3. Action-observation gating
//
// State.Next() runs only on an observation whose collection started after the
// worker's last action finished:
//   - The action's finish time is recorded in one step with the executor's
//     completion result, and a collection takes its start time in one step with
//     the recorded results, so the result appears exactly once, in the first
//     observation whose collection started after the action finished; a result
//     of another action does not count
//   - An action the executor drops after three times its timeout counts as finished
//   - The gate also holds while the worker stops, including a child its parent
//     shuts down while umh-core runs
//   - During the exit drain, for a worker asked to stop, once the gate has blocked for two observation
//     timeouts or half of GracefulShutdownTimeout, whichever is shorter (1s in
//     umh-core, where a leaf level's drain budget is 2s), State.Next() runs on the older
//     observation and the supervisor sends the Sentry warning
//     action_gate_shutdown_escape. The wait adds up the time the gate blocked
//     the worker across its actions, so a later action of the worker during the
//     exit does not wait the full limit again
//
// The action's effect is observed before re-evaluation.
//
// 4. Call state.Next() with snapshot
//
// State machine evaluates transitions:
//   - Returns next state (may be same as current)
//   - Returns signal (None, NeedsRemoval, NeedsRestart)
//   - Returns optional action (mutually exclusive with state change)
//
// Validation: Cannot switch state and emit action simultaneously (supervisor panics).
//
// 5. Execute action if returned
//
// If action is returned:
//   - Checks if action already in progress (skip duplicate)
//   - Gets dependencies from worker via DependencyProvider
//   - Arms the action gate, then enqueues the action via executor.EnqueueAction()
//
// Actions execute asynchronously in worker pool. Errors handled via retry.
//
// 6. Transition state if changed
//
// If next state differs from current state:
//   - Logs state transition with reason
//   - Updates workerCtx.currentState under lock
//
// State transitions are logged at INFO level.
//
// 7. Process signal
//
// Signals coordinate worker lifecycle:
//
// SignalNone:
//   - Normal operation, continue
//
// SignalNeedsRemoval:
//   - Checks if worker should restart instead (pendingRestart flag)
//   - If restart: recreates the worker with a fresh desired state and a new collector
//   - If removal while children remain: waits, while the child reconciliation stops or deletes them;
//     after ChildShutdownTimeout for each level of children below it, it shuts them down. During Shutdown() it does not wait,
//     because Shutdown() has already shut the children down
//   - If removal: collects final observation, stops collector, removes the worker
//
// SignalNeedsRestart:
//   - Marks for restart (pendingRestart flag)
//   - Requests graceful shutdown via requestShutdown()
//   - Worker goes through shutdown states, emits SignalNeedsRemoval
//   - On SignalNeedsRemoval: restarts instead of removes
//
// Restart timeout: 30 seconds (DefaultGracefulRestartTimeout). If exceeded,
// the worker is recreated as for a graceful restart.
//
// # Deletion
//
// A parent marks a child supervisor deleted when the child leaves its specs
// (MarkDeleted). The mark is never cleared. Every tick writes it into the
// desired state of the child's current worker (Deleted, together with
// ShutdownRequested), so a worker created by a reset or a retried re-add sees
// it too. A deleted supervisor deletes its children. A worker that stops for a
// restart stops the children it no longer renders and leaves the others to the
// new worker; a worker that renders no list leaves all of them. One that stops
// for any other reason stops them without deleting them, and so does a
// disabled worker for the children it does not render. A name the parent lists again while
// its child is removed waits until the old child is reaped, and is then
// created again with the config listed at that time.
//
// A deleted child whose restart left a re-add pending has no worker to clean
// up. The parent keeps it for up to DefaultPendingReAddRemovalWait (30
// seconds), counted from the deletion mark or from when the re-add became
// pending, whichever is later. A removal of the parent's own worker waits as
// long, also past ChildShutdownTimeout, because that wait can start after the
// parent's. A re-add that failed on a config error does not hold the parent,
// because a deleted child never gets its config fixed.
//
// See processSignal() in reconciliation.go for implementation.
//
// # Graceful shutdown budget
//
// Each supervisor has a base drain timeout (Config.GracefulShutdownTimeout,
// default DefaultGracefulShutdownTimeout). Shutdown() samples its subtree
// height once, at entry, and arms one drain budget of base × height. It then
// shuts its children down one after another. Each child drains synchronously
// on its own budget, and that time is spent from the parent's budget. The
// parent's own workers drain on what remains.
//
// A chain of depth N therefore drains within N × base. A wide tree can take
// longer: sibling subtrees drain in sequence, so their budgets add up. When
// child drains spend the whole budget, the parent warns
// graceful_shutdown_budget_exhausted and stops waiting for its own workers.
// graceful_shutdown_timeout means the level's own workers used up a budget
// they actually had. A level that runs out of budget always warns and moves
// on, so shutdown never waits forever.
//
// These bounds assume the tree does not grow during shutdown. A child that
// the tick loop starts after Shutdown() sampled the height is not counted,
// and its drain spends the parent's remaining budget. ENG-5141 tracks this
// and the wide-tree case.
//
// The process's SIGTERM grace period must cover the whole Shutdown(). For a
// chain that is base × height. In a wider tree, sibling subtrees drain one
// after another, so add up their budgets, plus a short teardown per
// supervisor. cmd/main.go sets the base for production. A second SIGTERM closes
// Config.ForceExit for an immediate exit. A shutdown test with a parent and a
// child supervisor needs an Eventually timeout above 2 × base.
//
// # Config errors
//
// A config error (*config.ConfigError) is a mistake in the user's config,
// such as YAML that does not parse or an unknown desired state value. It is
// the user's mistake, not a fault in the code. The supervisor handles it as
// follows:
//
//   - A worker or child whose config has an error does not start. A running
//     worker does not take the broken config. It keeps ticking on the desired
//     state derived from its last good config, so shutdown, removal and its
//     children keep working. A shutdown or disable requested meanwhile is
//     read from the stored desired state, and the parent's stop or deletion
//     from the supervisor (loadStoredLifecycleFlags).
//   - The error is logged once at Info as "config_error" and is never sent to
//     Sentry. The same message is logged again only after a recovery: a
//     successful derive, or a successful child create.
//   - Later ticks retry. The derive runs again on every tick, a failed child
//     create is retried on every reconcile, and a worker re-add a restart
//     left pending is retried on every tick (retryPendingReAdds). The first
//     attempt that succeeds applies the new config.
//
// A worker whose first derive fails has no last good config, so it is not
// ticked. When its supervisor shuts down, its children are dropped rather
// than recreated from cached specs.
//
// Sentry is for faults in the code that engineering can fix. A config error
// is fixed by the user, and the config_error log line tells them what to
// change.
//
// # Thread safety
//
// The Supervisor manages concurrency through lock coordination.
//
// ## Supervisor-level locking
//
// s.mu (RWMutex) protects:
//   - workers map (workerID -> WorkerContext)
//   - children map (childName -> SupervisorInterface)
//   - userSpec, globalVars, cachedDesiredState
//   - pendingRemoval, pendingRestart, restartRequestedAt, removalWaitSince, removing, parentDirective
//
// Read lock: Accessing workers/children without modification
// Write lock: Adding/removing workers/children, updating configuration
//
// ## Worker-level locking
//
// workerCtx.mu (RWMutex) protects:
//   - currentState (FSM state)
//   - pendingActionID, actionFinishedAt, actionGateExitBlockedSince, actionGateExitBlockedEarlier (action-observation gating)
//
// Read lock: Reading state for logging/queries
// Write lock: State transitions, setting action gating
//
// ## Lock-free operations
//
// tickInProgress (atomic.Bool):
//   - Prevents concurrent tick operations on same worker
//   - CompareAndSwap ensures only one tick in flight
//
// circuitOpen (atomic.Bool):
//   - Circuit breaker state (infrastructure health)
//   - Auto-clears when health checks pass
//   - No mutex needed for single boolean flag
//
// panicCircuitOpen (atomic.Bool):
//   - Circuit breaker state (code bug detection)
//   - Opens after repeated tick panics within the sliding window
//   - Auto-resets when the sliding window drains (panics older than the window are forgotten)
//   - No mutex needed for single boolean flag
//
// tickCount (atomic.Uint64):
//   - Tick counter for heartbeat logging
//   - Incremented atomically to handle parent tick() calling child tick()
//
// ## Concurrent operations
//
// CollectObservedState():
//   - Runs in separate goroutine per worker
//   - Timeout: fsmv2.DefaultObservationTimeout (2.2s)
//   - Saves observation to database (database handles concurrency)
//   - Does not modify supervisor state directly
//
// State.Next():
//   - Runs in main goroutine (tick loop)
//   - Receives snapshot by value (immutable)
//   - Does not modify supervisor state directly
//   - Returns state (supervisor updates workerCtx.currentState under lock)
//
// Action.Execute():
//   - Runs asynchronously in ActionExecutor worker pool
//   - Modifies external system state (not supervisor state)
//   - Completion logged, no supervisor state update
//
// ## Deadlock prevention
//
// Hierarchy lock order:
//   - Acquire parent lock before child lock
//   - Do not call child.GetHierarchyPath() while holding parent lock
//     (child would try to acquire parent lock, causing deadlock)
//
// Lock release before blocking:
//   - Release s.mu before calling child.Shutdown() (blocks until child stops)
//   - Release s.mu before waiting on child done channels
//
// Minimal lock duration:
//   - Hold locks only for data structure access
//   - Release before I/O operations (database, network)
//   - Release before calling child methods
//
// ## Race condition patterns
//
// Worker removal race:
//   - Parent tick() obtains workerIDs list under lock
//   - Child tick() tries to access worker
//   - Worker may have been removed between list capture and access
//   - Solution: Check if worker exists, skip if missing (benign race)
//
// Child reconciliation race:
//   - Parent calls reconcileChildren() under lock
//   - Parent calls child.tick() outside lock
//   - Child may be removed between reconciliation and tick
//   - Solution: Copy children map before releasing lock, handle missing children
//
// See lockmanager/doc.go for lock debugging and deadlock detection.
//
// # Action execution
//
// Actions represent idempotent side effects that modify external system state.
// The Supervisor coordinates action execution without blocking the tick loop.
//
// ## Execution flow
//
// Enqueue:
//   - State.Next() returns action
//   - Supervisor checks if action already in progress (skip duplicate)
//   - Supervisor enqueues action via executor.EnqueueAction()
//   - Non-blocking: if queue full, enqueue fails
//
// Execute:
//   - ActionExecutor worker picks action from queue
//   - Creates context with timeout (default: 30 seconds)
//   - Calls action.Execute(ctx, deps)
//   - Logs completion or error
//   - Clears in-progress flag
//
// Retry:
//   - On failure, in-progress flag cleared
//   - Next tick: state.Next() re-evaluated with fresh observation
//   - If conditions unchanged: state.Next() returns same action
//   - Action enqueued again (tick-based retry)
//
// ## Async execution
//
// Actions execute asynchronously for the following reasons:
//
// Non-blocking tick loop: Actions may take seconds (network calls, process
// starts). Synchronous execution would stall the tick loop.
//
// Timeout protection: Actions have per-operation timeouts. If an action
// hangs (network partition), context is cancelled and action fails.
//
// Isolation: Action failures don't bring down the supervisor or affect
// other workers. Each action runs in its own goroutine.
//
// Predictable performance: Tick loop completes in under 10ms regardless of
// action complexity, enabling high-frequency ticking (100Hz+).
//
// ## Idempotency requirement
//
// All actions must be idempotent (safe to call multiple times):
//
// Retry after timeout: Action may time out but partially complete. The
// supervisor retries, so action must check if work already done.
//
// Network partitions: Action may execute but completion ack lost. The
// supervisor retries, so action must handle "already done" gracefully.
//
// Tick-based retry: Supervisor retries by re-evaluating state.Next(). Each
// retry must be safe.
//
// Example idempotent action:
//
//	func (a *StartProcessAction) Execute(ctx context.Context, deps any) error {
//	    // Check if already done (idempotency)
//	    if processIsRunning(a.ProcessPath) {
//	        return nil  // Already started
//	    }
//	    return startProcess(ctx, a.ProcessPath)
//	}
//
// ## Action-observation gating
//
// The gate prevents a decision on an observation that does not show the
// worker's last action. An observation newer than the one the action was
// decided on is not enough: it can be collected while the action still runs.
//
// Without gating (incorrect):
//   - Tick 1: Enqueue ConnectAction, observation timestamp 10:00:00
//   - Tick 2: state.Next() re-evaluated, returns ConnectAction again (duplicate)
//   - Result: Two concurrent connect attempts
//
// With gating (correct):
//   - Tick 1: Enqueue ConnectAction (it takes 2s), pendingActionID set
//   - Ticks 2-n: observations collected from 10:00:00.5 to 10:00:02 arrive, gate blocks
//   - 10:00:02: ConnectAction finishes, actionFinishedAt 10:00:02, collector triggered
//   - Next tick: observation collected from 10:00:02.01 opens the gate
//   - state.Next() re-evaluated on an observation that shows the connection
//
// Action effects are observed before re-evaluation.
//
// ## Worker pool architecture
//
// ActionExecutor uses a fixed worker pool (default: 10 workers):
//
// Bounded concurrency: Prevents resource exhaustion. In production, thousands
// of actions could be enqueued simultaneously.
//
// Queue backpressure: Buffered channel (2x worker count) provides
// backpressure. If queue full, enqueue returns error.
//
// Predictable resources: Fixed pool means predictable memory/CPU usage
// regardless of action volume.
//
// See internal/execution/doc.go for ActionExecutor details.
//
// # Testing
//
// Test supervisors by:
//  1. Creating a supervisor with test worker
//  2. Calling tick() to progress FSM
//  3. Verifying state transitions via GetCurrentState()
//  4. Checking children via GetChildren()
//  5. Verifying observations in database
//
// See supervisor_test.go for complete examples.
//
// # Best practices
//
//   - Check ShouldStop() as first condition in state.Next()
//   - Make all actions idempotent (check if work already done)
//   - Use ChildSpec.Enabled to coordinate child lifecycle (not data passing)
//   - Pass data to children via VariableBundle, not direct method calls
//   - Release locks before calling child methods (prevent deadlock)
//   - Handle context cancellation in all async operations
//   - Log state transitions at INFO level
//   - Test action idempotency with VerifyActionIdempotency helper
package supervisor
