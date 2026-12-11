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
	"sync/atomic"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/execution"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/lockmanager"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

// CollectorHealth tracks the health and restart state of the observation collector.
// The collector runs in a separate goroutine and may fail due to network issues,
// blocked operations, or other infrastructure problems.
//
// This struct is internal to Supervisor and tracks runtime state.
// Configuration is provided via CollectorHealthConfig.
type CollectorHealth struct {
	lastRestart        time.Time     // Timestamp of last restart attempt
	observationTimeout time.Duration // Maximum time for single observation operation
	staleThreshold     time.Duration // Age when data considered stale (pause FSM)
	timeout            time.Duration // Age when collector considered broken (trigger restart)
	maxRestartAttempts int           // Maximum restart attempts before escalation
	restartCount       int           // Current restart attempt counter
	resetsInRun        int           // Worker resets the collector caused since the last fresh observation
	lastResetAt        time.Time     // When the last of those resets was requested
}

// SupervisorInterface provides a type-erased interface for hierarchical supervisor composition.
// A parent Supervisor[TObserved, TDesired] can manage children of different types.
type SupervisorInterface interface {
	Start(ctx context.Context) <-chan struct{}
	// StartAsChild starts the supervisor without a tick loop.
	// The parent supervisor will call tick() synchronously during its own tick.
	// Collectors and executors still run in goroutines (they handle async I/O).
	StartAsChild(ctx context.Context)
	Shutdown()
	RequestShutdown(ctx context.Context, reason string) error
	MarkDeleted()
	DeletionMarkedAt() (time.Time, bool)
	SetDisabled(ctx context.Context, disabled bool) error
	ListWorkers() []string
	RetryableReAddSince() (time.Time, bool)
	tick(ctx context.Context) error
	updateUserSpec(spec config.UserSpec)
	getUserSpec() config.UserSpec
	calculateHierarchySize() int
	calculateHierarchyDepth() int
	calculateSubtreeHeight() int
	GetChildren() map[string]SupervisorInterface
	AddWorker(identity deps.Identity, worker fsmv2.Worker) error
	setParent(parent SupervisorInterface, parentID string)
	exitDrainingFlag() *atomic.Bool
	// GetHierarchyPath returns the full hierarchy path from root to this supervisor.
	// Format: "workerID(workerType)/childID(childType)/..."
	// Example: "scenario123(application)/parent-123(parent)/child001(child)"
	GetHierarchyPath() string
	// GetHierarchyPathUnlocked returns the hierarchy path without acquiring locks.
	// Use this from within locked contexts to avoid deadlock.
	// Caller must hold s.mu.RLock() or s.mu.Lock().
	GetHierarchyPathUnlocked() string
	// GetCurrentStateName returns the current FSM state name for this supervisor's worker.
	// Returns "unknown" if no worker or state is set.
	GetCurrentStateName() string
	// GetCurrentStateNameAndReason returns the current FSM state name and reason.
	// Returns ("unknown", "") if no worker or state is set.
	// Used by ChildInfo to populate StateReason field.
	GetCurrentStateNameAndReason() (stateName string, reason string)
	// GetObservedStateName returns the observed state's State field (e.g., "running_healthy_connected").
	// Use config.ParseLifecyclePhase() to convert this to a LifecyclePhase for health checks.
	// Returns "unknown" if no observation has been collected yet.
	GetObservedStateName() string
	// GetLifecyclePhase returns the lifecycle phase of the current state.
	// Used by parent supervisors to classify child health via phase.IsHealthy().
	// Returns PhaseUnknown if no state is set.
	GetLifecyclePhase() config.LifecyclePhase
	// GetWorkerType returns the type of workers this supervisor manages.
	// Example: "examplechild", "exampleparent", "application"
	GetWorkerType() string
	// IsObservationStale returns true if the last observation is older than
	// fsmv2.MaxObservationAgeFor of the worker type, or than the stale threshold when shorter.
	// Used by ChildInfo to report infrastructure status to parents.
	IsObservationStale() bool
	// IsCircuitOpen returns true if the circuit breaker is open for this supervisor.
	// When open, it indicates infrastructure failure (child consistency check failed)
	// or repeated tick panics (code bug triggered the panic circuit breaker).
	// Used by ChildInfo to report infrastructure status to parents.
	IsCircuitOpen() bool
	// TestGetUserSpec returns the current userSpec for testing. DO NOT USE in production code.
	TestGetUserSpec() config.UserSpec
	// GetDebugInfo returns introspection data for debugging and monitoring.
	// The returned data provides a snapshot of the supervisor's state.
	// Returns interface{} to satisfy metrics.FSMv2DebugProvider interface.
	GetDebugInfo() interface{}
}

// WorkerContext encapsulates the runtime state for a single worker
// managed by a multi-worker Supervisor. It groups the worker's identity,
// implementation, current FSM state, and observation collector.
//
// THREAD SAFETY: currentState is protected by mu. Always lock before accessing.
// tickInProgress prevents concurrent ticks for the same worker.
type WorkerContext[TObserved fsmv2.ObservedState, TDesired fsmv2.DesiredState] struct {
	actionFinishedAt time.Time
	// actionGateExitBlockedSince and actionGateExitBlockedEarlier add up the time the gate blocked a stopping worker during umh-core's exit.
	actionGateExitBlockedSince   time.Time
	actionGateExitBlockedEarlier time.Duration
	// Supervisor-internal state tracking (copied into FrameworkMetrics before State.Next()).
	// Workers read via FrameworkMetrics; MetricsRecorder handles worker-written metrics.
	stateEnteredAt time.Time // When current state was entered
	// lastObservationCollectedAt stores the CollectedAt timestamp from the most recent
	// observation loaded during tickWorker(). This is cached here (rather than re-fetched
	// from CSE) so that IsObservationStale() can be called by the PARENT supervisor
	// during its tick without blocking on CSE reads. The parent calls child.IsObservationStale()
	// when building ChildInfo for SetChildrenView().
	lastObservationCollectedAt time.Time

	// Interfaces (16 bytes each)
	worker       fsmv2.Worker
	currentState fsmv2.State[any, any]

	// Pointers (8 bytes each)
	// mu protects currentState and the action gate's fields. Uses RWMutex for frequent reads, rare writes.
	// Lock Order: Acquire AFTER Supervisor.mu when both needed, and BEFORE the action history's lock.
	// WorkerContext.mu locks are independent from each other (enables parallel worker processing).
	mu            *lockmanager.Lock
	collector     *collection.Collector[TObserved]
	executor      *execution.ActionExecutor
	actionHistory *deps.InMemoryActionHistoryRecorder // Supervisor-owned buffer for action results
	workerMetrics *metrics.WorkerMetricsHandle

	// Maps (8 bytes each - pointers internally)
	stateTransitions map[string]int64         // state_name → total times entered
	stateDurations   map[string]time.Duration // state_name → cumulative time spent

	// Structs
	identity deps.Identity

	// Strings (16 bytes each - pointer + length)
	// lastObservedStateName caches the constructed observed state name (e.g., "running_healthy_connected").
	// Constructed by supervisor as: phase.Prefix() + lowercase(state.String())
	// Used by parent supervisors via GetObservedStateName() for health checks.
	lastObservedStateName string
	currentStateReason    string // Human-readable reason for current state (from NextResult.Reason)
	pendingActionID       string

	// lastRenderedChildren is written unconditionally each tick by tickWorker (mu held).
	// nil → tick() falls back to GetChildrenSpecs().
	// Non-nil (even empty) → tick() uses this directly.
	lastRenderedChildren []config.ChildSpec

	// int64 fields (8 bytes each)
	totalTransitions   int64 // Sum of all stateTransitions values
	collectorRestarts  int64 // Per-worker collector restarts
	startupCount       int64 // PERSISTENT: Loaded from CSE, incremented on AddWorker()
	gatingBlockedCount int64 // Count of ticks blocked by action-observation gating

	// lastLifecyclePhase caches the lifecycle phase of the current state.
	// Used by parent supervisors via GetLifecyclePhase() to classify child health.
	// This is the source of truth for health classification (phase.IsHealthy()).
	lastLifecyclePhase config.LifecyclePhase

	// Smaller types at end
	tickInProgress      atomic.Bool
	gatingExplainedOnce bool // True after first DEBUG log for action-observation gating

	lastTickSawShutdownRequested bool
	lastTickSawDisabled          bool
}

// CollectorHealthConfig configures observation collector health monitoring.
// The collector runs in a separate goroutine and may fail due to network issues,
// blocked operations, or infrastructure problems. These settings control when to
// pause the FSM (stale data) and when to restart the collector (timeout).
type CollectorHealthConfig struct {
	// ObservationTimeout is the maximum time allowed for a single observation operation.
	// If an observation takes longer than this, it is cancelled and considered failed.
	// Must be less than StaleThreshold to ensure observation failures don't trigger stale detection.
	// Default: 2.2 seconds (see DefaultObservationTimeout in fsmv2/observation_interval.go)
	// fsmv2.MaxObservationAge assumes the default; a longer timeout makes a working monitor read stale after a slow check.
	ObservationTimeout time.Duration

	// StaleThreshold is how old observation data can be before FSM pauses.
	// When exceeded, supervisor stops calling state.Next() but does not restart collector.
	// Default: 10 seconds (see DefaultStaleThreshold in constants.go)
	StaleThreshold time.Duration

	// Timeout is how old observation data can be before collector is considered broken.
	// When exceeded, supervisor triggers collector restart with linear backoff.
	// Should be significantly larger than StaleThreshold to avoid restart thrashing.
	// Default: 20 seconds (see DefaultCollectorTimeout in constants.go)
	Timeout time.Duration

	// MaxRestartAttempts is the maximum number of collector restart attempts.
	// After this many failed restarts, supervisor escalates to graceful FSM shutdown.
	// Each restart uses linear backoff: attempt N waits (N+1)*2 seconds.
	// Default: 3 attempts (see DefaultMaxRestartAttempts in constants.go)
	MaxRestartAttempts int
}

// Config contains supervisor configuration.
// All fields except WorkerType and Store have sensible defaults.
type Config struct {

	// Store persists FSM state (identity, desired, observed) using triangular model.
	// Required - no default. Use storage.NewTriangularStore(basicStore, logger) or a mock.
	Store storage.TriangularStoreInterface

	// Logger for supervisor operations.
	// Required - no default (use deps.NewNopFSMLogger() for tests).
	Logger deps.FSMLogger

	// Dependencies is an optional map of named dependencies to inject into child workers.
	// Worker factories can access these via the deps parameter to avoid global state.
	// Example: deps["channelProvider"] could provide channels for the communicator worker.
	// Optional - defaults to nil.
	Dependencies map[string]any

	// ForceExit, when non-nil, lets operators short-circuit the Phase 3 worker drain.
	// Closing the channel signals every supervisor watching it (parent and children
	// share the same channel via Config propagation) to break out of the drain loop
	// and proceed to Phase 4 (ctx cancel). Intended use: cmd/main.go closes the
	// channel on a second SIGTERM/SIGINT, since Go's signal.NotifyContext is
	// single-shot and silently drops subsequent signals. Optional - nil means the
	// drain loop runs to gracefulShutdownTimeout as before (the select arm blocks
	// forever on a nil channel).
	ForceExit <-chan struct{}

	// UserSpec provides initial user configuration for the supervisor.
	// This is optional for supervisors created by parents (they receive config via updateUserSpec).
	// For root supervisors (like application supervisors), this provides the initial configuration.
	UserSpec config.UserSpec

	// WorkerType identifies the type of workers this supervisor manages.
	// Required - no default.
	WorkerType string

	// CollectorHealth configures observation collector monitoring.
	// Optional - all fields default to values in constants.go.
	CollectorHealth CollectorHealthConfig

	// TickInterval is how often supervisor evaluates FSM state transitions.
	// Optional - defaults to DefaultTickInterval (1 second).
	TickInterval time.Duration

	// GracefulShutdownTimeout is how long to wait for workers to complete graceful shutdown.
	// During shutdown, the supervisor requests graceful shutdown on all workers and waits
	// for them to be removed from the workers map (by emitting SignalNeedsRemoval).
	// If this timeout is reached, the supervisor proceeds with forced shutdown.
	// Optional - defaults to 5 seconds.
	GracefulShutdownTimeout time.Duration

	// MetricsReportInterval is how often hierarchy metrics are recorded.
	// Longer intervals reduce Prometheus cardinality at the cost of staler metrics.
	// Optional - defaults to 10 seconds (see DefaultMetricsReportInterval).
	MetricsReportInterval time.Duration

	// ChildShutdownTimeout is how long to wait for a child supervisor's done channel
	// to close after calling Shutdown(). If exceeded, the parent logs a warning and proceeds.
	// Optional - defaults to 30 seconds.
	ChildShutdownTimeout time.Duration

	// EnableTraceLogging enables verbose lifecycle event logging (mutex locks, tick events, etc.)
	// Optional - defaults to false. Set ENABLE_TRACE_LOGGING=true for deep debugging.
	// When false, these high-frequency internal logs are suppressed to improve signal-to-noise ratio.
	EnableTraceLogging bool
}
