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

// Package fsmv2 provides a type-safe finite state machine framework for managing
// worker lifecycle in the United Manufacturing Hub.
//
// # Overview
//
// For background on FSMv2 and its relation to Kubernetes/PLC control loop patterns,
// see README.md. The Triangle Model defines the data architecture: Identity (who),
// Desired (want), Observed (actual).
//
// A tick is one iteration of the supervisor's control loop: collect observation,
// derive desired state, evaluate the state machine, and execute any returned action.
//
// FSMv2 separates concerns into three layers:
//   - Worker: Business logic (what the worker does)
//   - State: Decision logic (when to transition, what actions to take)
//   - Supervisor: Orchestration (tick loop, action execution, child management)
//
// # Quick Start
//
// For complete working examples, see:
//   - workers/example/examplechild/worker.go - Child worker implementation
//   - workers/example/examplechild/state/ - State definitions and transitions
//   - workers/example/examplechild/action/ - Idempotent actions
//   - workers/example/exampleparent/worker.go - Parent with child management
//   - scenarios/cascade.go - Runnable scenario: a parent whose children fail and reconnect
//
// # Key Concepts
//
// For the Triangle Model and Tick Loop diagram, see README.md.
//
// ## States as structs
//
// States are concrete Go types implementing the State interface, providing
// compile-time type safety, explicit transitions, and encapsulated logic.
// See workers/example/examplechild/state/ for implementations.
//
// ## Immutability
//
// The supervisor passes snapshots by value to State.Next(). Go's pass-by-value
// semantics prevent states from modifying the supervisor's data.
// See ConvertWorkerSnapshot for typed snapshot access.
//
// The State interface uses generics (State[TSnapshot, TDeps]), but implementations
// use State[any, any] because Go lacks covariance support. Access typed data via
// fsmv2.ConvertWorkerSnapshot[TConfig, TStatus](snapAny).
//
// ## Actions
//
// Actions are idempotent side effects that modify external system state.
// They do not cause state transitions directly.
//
// Key requirements:
//   - Actions are empty structs. Dependencies are injected via Execute(ctx, depsAny).
//   - Check ctx.Done() first for cancellation.
//   - Check if work is already done before performing it (idempotency).
//
// See workers/example/examplechild/action/connect.go for a complete example.
//
// When an action fails, the state remains unchanged. On the next tick,
// the supervisor calls state.Next() again, which may return the same action.
//
// ## Error Handling
//
// An action returns an error for transient failures that the framework should retry:
//   - Network timeouts or connection refusals.
//   - Retriable conditions like pool exhaustion or rate limiting.
//
// Avoid returning errors for these situations:
//   - Validation failures: Validate in state.Next() before emitting the action.
//   - Permanent failures: Return SignalNeedsRestart from state.Next() instead.
//   - Expected conditions: For example, "already connected" is success.
//
// For Sentry error reporting, use [deps.FSMLogger.SentryError] and
// [deps.FSMLogger.SentryWarn] which enforce required parameters at compile time.
//
// ## Observation errors
//
// CollectObservedState reports a failure of the outside world, such as a closed
// port or a disk read that does not return, as a field of the observed state and
// returns a nil error. A state reads the field in Next() and decides, for example
// by moving to a degraded state.
//
// An error means the collection itself cannot complete, for example because the
// worker shuts down (context.Canceled). The supervisor reports every failed
// collection to Sentry and saves no observation. Once the last saved observation
// is older than StaleThreshold (default 10s), the supervisor pauses the worker.
// Once it is older than CollectorTimeout (default 20s), the supervisor restarts
// the collector, and after DefaultMaxRestartAttempts (3) restarts it requests the
// worker's shutdown. None of this helps against an outside failure.
//
// Each collection runs under ObservationTimeout (default 2.2s). An outside call
// that can hang needs its own time limit, shorter than ObservationTimeout so that
// the observation can still be saved, and reports the hang as a field too. A
// deadline is a hang, not a shutdown: do not return context.DeadlineExceeded.
//
// The simple framework applies the first rule for its workers: an error from
// Poll becomes a degraded observation with a nil error.
//
// ## DesiredState constraints
//
// DesiredState never contains Dependencies because Dependencies are runtime
// interfaces (connections, pools) that cannot be serialized.
//
// To check a runtime condition (like IsConnected()):
//  1. Collector reads it from dependencies
//  2. Collector writes to ObservedState field (e.g., ConnectionHealth)
//  3. State.Next() checks ObservedState, not dependencies
//
// See workers/example/examplechild/worker.go for the pattern.
//
// ## Retry mechanism
//
// FSMv2 retries failed actions through tick-based state re-evaluation, not automatic backoff.
//
// Tick-based re-evaluation:
//   - Action fails → state remains unchanged → inProgress flag cleared
//   - Next tick → state.Next() called again with fresh observation
//   - If conditions unchanged → state.Next() returns same action → action enqueued again
//   - Retry rate governed by tick interval (not exponential backoff)
//   - Retries continue until the action succeeds or the supervisor shuts down
//
// Action-observation gating:
//   - After enqueueing an action, the supervisor sets the actionPending flag
//   - The actionPending flag blocks the FSM tick until a fresh observation arrives
//   - Observation timestamp must be newer than action enqueue time to proceed
//
// Action execution:
//   - Default timeout: 30 seconds per action attempt
//   - Executed asynchronously in worker pool (non-blocking tick loop)
//   - No automatic retry within a single execution; failure clears the inProgress flag
//   - Retries happen via tick-based re-evaluation
//
// Infrastructure health circuit breaker:
//   - Max attempts: 5 (DefaultMaxInfraRecoveryAttempts)
//   - Attempt window: 5 minutes (DefaultRecoveryAttemptWindow)
//   - Backoff range: 1s to 60s (exponential)
//   - Escalation after 5 failed attempts (logs manual intervention required)
//
// Example retry flow:
//
//	Tick 1: state.Next() returns ConnectAction → action enqueued
//	        Action fails → inProgress cleared
//	Tick 2: actionPending blocks until fresh observation (gating)
//	Tick 3: state.Next() re-evaluates → conditions unchanged → ConnectAction returned
//	        Action enqueued again → retries naturally via tick loop
//
// Circuit breaker escalation flow:
//
//	Attempts 1-3: Log warnings with retry countdown
//	Attempt 4: "Warning: One retry attempt remaining before escalation"
//	Attempt 5: "Escalation required: Manual intervention needed"
//	Runbook: See supervisor/infrastructure_health.go
//
// Implementation details in:
//   - supervisor/internal/execution/action_executor.go (async execution, timeout)
//   - supervisor/internal/execution/backoff.go (ExponentialBackoff for circuit breaker)
//   - supervisor/infrastructure_health.go (circuit breaker constants)
//   - supervisor/reconciliation.go (tick loop, action gating, re-evaluation)
//
// ## Validation layers
//
// FSMv2 validates data at multiple layers:
//   - Layer 1: API entry (supervisor.AddWorker) - Fast fail on invalid input
//   - Layer 2: Reconciliation (reconcileChildren) - Runtime consistency checks
//   - Layer 3: Factory (WorkerFactory) - Registry validation
//   - Layer 4: Worker constructor (NewMyWorker) - Business logic validation
//
// See factory/README.md for worker type derivation and registration patterns.
//
// ## Variable namespaces
//
// VariableBundle provides three namespaces:
//   - User: Top-level template access (flattened, e.g., {{ .IP }})
//   - Global: Fleet-wide settings (nested, e.g., {{ .global.cluster_id }})
//   - Internal: Runtime metadata (nested), not serialized
//
// See config/variables.go for the VariableBundle struct definition.
//
// ## Parent-child workers
//
// Parents declare children via a package-level RenderChildren function,
// called from each state's Next(). RenderChildren returns the slice of
// ChildSpec that should currently exist; the supervisor reconciles spawn,
// update, and despawn from that slice.
//
// Lifecycle:
//
//   - Include a child in the slice: the supervisor creates it if absent,
//     otherwise leaves it running.
//   - Omit a child from the slice: the supervisor despawns it. Absence is
//     the despawn signal; there is no separate remove-child call.
//   - Include a child with Enabled=false: the child stays resident in its
//     Stopped state without resuming, preserving dependency state (e.g.,
//     the transport push worker's buffer).
//
// Per-child variables (e.g., DEVICE_ID, INDEX) are passed via UserSpec.Variables;
// see VariableBundle. See config/childspec.go for the field-level definitions
// of ChildSpec, Enabled, IsShutdownRequested, and IsDisabled.
//
// See workers/example/exampleparent/children.go for the despawn variant
// (children are stateless, so the empty slice is correct in stop states).
// See workers/transport/snapshot/children.go for the resident-disable
// variant (children hold buffers, so Enabled=false keeps them in Stopped).
// The matching child-side logic is in workers/example/examplechild/state/state_stopped.go.
//
// ## Helper functions
//
// The config package provides helpers to reduce boilerplate in DeriveDesiredState():
//
//	// ParseUserSpec[T] - type-safe parsing of UserSpec.Config
//	parsed, err := config.ParseUserSpec[MyConfig](spec)
//	if err != nil { return config.DesiredState{}, err }
//
// See config/helpers.go for documentation.
//
// ## Factory registration
//
// Workers register in their package's init() function with one
// register.Worker call:
//
//	func init() {
//	    register.Worker[MyConfig, MyStatus, *MyDependencies]("myworker",
//	        func(id deps.Identity, logger deps.FSMLogger, sr deps.StateReader) (fsmv2.Worker, error) {
//	            return NewMyWorker(id, logger, sr)
//	        })
//	}
//
// The call registers the worker factory, the supervisor factory and the
// storage types under the worker type "myworker". The worker type is the
// name used in config YAML and storage. Use the worker's folder name, as
// workers/example/examplechild/worker.go does. See the register package for
// workers without dependencies (register.NoDeps) and for dependencies a
// parent passes to its children.
//
// ## Parent-child visibility
//
// Parent workers observe children's health via setter methods on their ObservedState.
// The supervisor calls these setters during observation collection.
//
// Two patterns are supported:
//
// Pattern 1: Simple counts (recommended for basic health tracking)
//
//	func (o MyObservedState) SetChildrenCounts(healthy, unhealthy int) fsmv2.ObservedState {
//	    o.ChildrenHealthy = healthy
//	    o.ChildrenUnhealthy = unhealthy
//	    return o
//	}
//
// Pattern 2: Full visibility (for inspecting individual children)
//
//	func (o MyObservedState) SetChildrenView(view config.ChildrenView) fsmv2.ObservedState {
//	    o.ChildrenHealthy = view.HealthyCount
//	    o.ChildrenUnhealthy = view.UnhealthyCount
//	    // Can also use: view.Children, view.AllHealthy
//	    return o
//	}
//
// ChildrenView is a value-type struct with pre-computed aggregate fields:
//   - Children []ChildInfo: all children with state info
//   - HealthyCount, UnhealthyCount int: per-tick aggregate counts (stopped children excluded from unhealthy)
//   - AllHealthy, AllOperational, AllStopped bool: aggregate predicates derived from each child's lifecycle phase
//
// ChildInfo provides read-only info about each child:
//   - Name, WorkerType, StateName, StateReason, IsHealthy, IsOperational, IsStopped, ErrorMsg, HierarchyPath
//
// StateName is display-only (raw form like "Connected" or "TryingToConnect").
// IsHealthy, IsOperational, and IsStopped are the canonical predicate fields; they are
// populated from the child's cached lifecycle phase and are what
// config.NewChildrenView reads to derive HealthyCount, UnhealthyCount, and the
// AllHealthy / AllOperational / AllStopped flags. Do NOT recompute predicates
// from StateName; the prefix-only ParseLifecyclePhase parser cannot classify
// production raw state names and would silently mis-aggregate.
//
// See observation.go (Observation.SetChildrenCounts / ChildrenHealthy /
// ChildrenUnhealthy) for the canonical counts hook supplied by the framework.
// See config/childspec.go for ChildrenView and ChildInfo definitions.
//
// # Architecture documentation
//
// For detailed architecture explanations, see:
//   - architecture_test.go - Patterns enforced by tests (run with -v for rationale explanations)
//   - api.go - Core interfaces (Worker, State, Action)
//   - helpers/ - Convenience helpers (base state types: RunningHealthyBase, DegradedBase, etc.)
//   - supervisor/supervisor.go - Orchestration and lifecycle management
//   - config/childspec.go - Hierarchical composition
//   - config/variables.go - Variable namespaces
//
// # Architecture validation
//
// Run architecture tests to validate patterns:
//
//	ginkgo run --focus="Architecture" -v ./pkg/fsmv2/
//
// Tests enforce immutability, shutdown handling, state naming, and idempotency.
//
// # Common patterns
//
// ## State naming conventions
//
// States are classified by lifecycle phase and activity level (MECE framework).
// For the complete framework and naming rules, see config/state.go.
//
// Quick reference:
//   - Active states use "-ing" suffix (ConnectingState, SyncingState)
//   - Stable states use "-ed" suffix (ConnectedState, DisconnectedState)
//   - Degraded active states use "Re-" prefix (RecoveringState, ReconnectingState)
//
// The supervisor constructs observed state names:
//
//	observed_state = LifecyclePhase.Prefix() + lowercase(State.String())
//
// Use phase-specific base types (helpers/base_states.go) to ensure
// compile-time phase safety.
//
// ### Lifecycle transition vocabulary
//
// Two naming conventions are canonical for transition states. Pick based on
// what the worker actually does in that state, not by feel or precedent.
//
//   - Use "Xing" (Stopping, Starting, Connecting) when the state runs
//     active cleanup or setup: the worker drives the work, optionally
//     gated by an observation confirming completion.
//     Examples: transport.StoppingState (drains connections), transport.StartingState
//     (runs auth with backoff).
//
//   - Use "TryingToX" (TryingToStop, TryingToStart, TryingToConnect) when
//     the state emits a signal or action and waits for an external observation
//     to confirm X completed. The state itself is passive; it observes.
//     Examples: examplechild.TryingToStopState (emits despawn, observes health).
//
// Forbidden synonyms: "ShuttingDown" (use "Stopping"), "RunningDegraded" (use
// "Degraded"). Synonyms cause lexical drift that confuses cross-worker readers.
//
// ### One-way stop trajectory
//
// TryingToStop and Stopping states are ONE-WAY. They do NOT check
// ShouldStop() to abort cleanup mid-flight. Once a worker enters a stop
// state it runs the full trajectory to Stopped before any resume can begin.
//
// At Stopped, the worker checks ShouldStop() and either stays stopped or
// re-enters TryingToStart.
//
// If you are writing a new stop state and feel tempted to add a
// "if !ShouldStop() { return GoTo{Running} }" branch - don't. That is the
// bug this rule prevents.
//
// At Stopped, ShouldStop() returns true while IsDisabled is set on the
// desired state. The worker stays resident in Stopped rather than resuming.
// This is how parents pause children without despawning. See
// workers/example/examplechild/state/state_stopped.go for the three-way
// branch (IsShutdownRequested wins removal, IsDisabled stays resident,
// otherwise observe the parent and resume when it is Running).
//
// ## Shutdown handling
//
// Active states check snap.ShouldStop() as the first conditional in Next().
// ShouldStop() is true when shutdown is requested and when the parent disabled
// the worker. Stopped states check snap.IsShutdownRequested first and return
// SignalNeedsRemoval, then check snap.IsDisabled and stay stopped. The
// architecture test rejects an active state whose first conditional is not
// snap.ShouldStop() or snap.IsShutdownRequested || snap.IsDisabled. It also
// rejects a Stopped state that can leave Stopped before its snap.IsDisabled
// branch, or whose snap.IsDisabled branch does not stay in Stopped.
// See workers/example/examplechild/state/ for examples.
//
// ## Type-safe dependencies
//
// Embed fsmv2.WorkerBase[TConfig, TStatus, TDeps] for type-safe dependency access.
// See workers/example/examplechild/dependencies.go for the pattern.
// See DEPENDENCIES.md for comprehensive documentation including dependency
// inventory, custom dependencies, global variables, StateReader, metrics,
// and parent-child sharing patterns.
//
// # Testing
//
// Test FSM workers by creating test states and actions, calling Next() with
// test snapshots, and verifying the returned state, signal, and action.
// Use VerifyActionIdempotency helper for action tests.
//
// See workers/example/examplechild/state/*_test.go for state transition tests.
// See workers/example/examplechild/action/*_test.go for action idempotency tests.
//
// # Thread safety
//
// The supervisor manages concurrency:
//   - CollectObservedState() runs in a separate goroutine with timeout
//   - State.Next() runs in the supervisor's main goroutine (single-threaded)
//   - Action.Execute() runs asynchronously in a worker pool
//
// Workers do not need to implement locking.
//
// # Best practices
//
//   - Keep Next() pure (no side effects)
//   - Make actions idempotent (check if work already done)
//   - Check snap.ShouldStop() first in active states, IsShutdownRequested first in stopped states
//   - Use type-safe state structs, not strings
//   - Return action or transition, not both (the supervisor panics if both are returned)
//   - Handle context cancellation in all async operations
//   - Test action idempotency with VerifyActionIdempotency helper
//
// # Glossary
//
// Tick: One iteration of the supervisor's control loop (collect observation,
// derive desired state, evaluate state machine, execute action).
//
// State (Go type): A struct implementing the State interface, representing a
// node in the FSM with its Next() method defining transitions.
//
// State (FSM state): The FSM's position, represented by a Go State struct
// (e.g., RunningState, TryingToConnectState).
//
// State (string): Observation.State holds State.String() (e.g., "Connected").
// The collector writes it into every observation for debugging and logging.
// The observed state name is a second string: LifecyclePhase.Prefix() +
// lowercase(State.String()) (e.g., "running_healthy_connected"; a stopped
// worker is "stopped"). Parent supervisors read it via GetObservedStateName().
//
// DesiredState: What the system should be. Derived from user configuration.
// Does not contain runtime dependencies.
//
// ObservedState: What the system is. Collected via CollectObservedState().
// Contains timestamps for freshness checking.
//
// Signal: Communication from state to supervisor (SignalNone, SignalNeedsRemoval,
// SignalNeedsRestart).
//
// Action: An idempotent side effect executed asynchronously after state.Next()
// returns it. Must handle context cancellation.
//
// Snapshot: Point-in-time view containing Identity, Observed, and Desired.
// Passed by value to State.Next().
//
// Worker: Business logic implementation providing CollectObservedState(),
// DeriveDesiredState(), and GetInitialState().
//
// Supervisor: Orchestrates the tick loop, executes actions, and manages children.
// See supervisor/doc.go for details.
//
// actionPending: Internal gating flag that blocks FSM tick until fresh
// observation arrives, preventing duplicate action execution.
package fsmv2
