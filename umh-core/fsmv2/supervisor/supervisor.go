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

// Package supervisor provides a generic finite state machine supervisor for managing
// worker lifecycles with compile-time type safety.
//
// The Supervisor[TObserved, TDesired] type uses generics to ensure all workers managed
// by a supervisor have consistent ObservedState and DesiredState types.
//
// # Type Safety with Generics
//
// Example usage:
//
//	supervisor := NewSupervisor[fsmv2.Observation[ExampleparentStatus], *fsmv2.WrappedDesiredState[ExampleparentConfig]](config)
//	supervisor.AddWorker(identity, worker)
//
// Worker type names are derived from the inner status type of the
// fsmv2.Observation[T] wrapper (e.g., fsmv2.Observation[ExampleparentStatus]
// → "exampleparent" by stripping the "Status" suffix and lowercasing). The
// type pair is registered in the CSE TypeRegistry for serialization:
//   - exampleparent: Observation[ExampleparentStatus] / *WrappedDesiredState[ExampleparentConfig]
//   - container:     Observation[ContainerStatus]     / *WrappedDesiredState[ContainerConfig]
//
// # Architecture Constraints
//
// Storage Abstraction: The supervisor MUST interact with storage exclusively through
// the TriangularStore adapter interface. Tests may use direct storage access for
// setup and verification.
//
// # LOCK ORDER
//
// To prevent deadlocks, locks must be acquired in this order:
//
// 1. MANDATORY: Supervisor.mu → WorkerContext.mu (violation = immediate deadlock)
// 2. ADVISORY: Supervisor.mu → Supervisor.ctxMu (ctxMu is independent and can be acquired alone)
// 3. CRITICAL: Never hold Supervisor.mu while calling child/worker methods
// 4. WorkerContext.mu locks are independent (enables parallel worker processing)
// 5. MANDATORY: WorkerContext.mu → the action history's lock (recordActionResult and startCollection)
package supervisor

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/execution"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/health"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/lockmanager"
)

// =============================================================================
// SUPERVISOR INVARIANTS
// =============================================================================
//
// The supervisor maintains the following invariants to ensure correct operation.
// Violations indicate programming errors (bugs in supervisor logic or incorrect usage).
//
// I1: restartCount range
//     MUST: 0 <= restartCount <= maxRestartAttempts
//     WHY:  Prevents infinite restart loops and ensures bounded recovery
//     ENFORCED: RestartCollector() panics if called when count >= max
//
// I2: threshold ordering
//     MUST: 0 < staleThreshold < timeout
//     WHY:  Stale detection must occur before timeout triggers collector restart
//     ENFORCED: NewSupervisor() panics if configuration violates this
//
// I3: trust boundary (data freshness)
//     MUST: state.Next() only called when CheckDataFreshness() returns true
//     WHY:  States assume observation data is always fresh (supervisor's responsibility)
//     ENFORCED: tick() checks freshness and pauses FSM if data is stale
//
// I4: bounded retry (escalation)
//     MUST: RestartCollector() not called when restartCount >= maxRestartAttempts
//     WHY:  Must escalate to shutdown after max attempts, not retry forever
//     ENFORCED: tick() logic ensures this + RestartCollector() panics if violated
//
// I7: timeout ordering validation
//     MUST: ObservationTimeout < StaleThreshold < CollectorTimeout
//     WHY:  Observation failures must not trigger stale detection, and stale detection
//           must occur before collector restart
//     ENFORCED: NewSupervisor() panics if configuration violates this ordering
//
// I16: type safety (ObservedState type validation)
//     MUST: Worker returns consistent ObservedState type matching initial discovery
//     WHY:  Type mismatches indicate programming errors (wrong state type wiring)
//           States assume snapshot.Observed has correct concrete type for assertions
//           Catching this at supervisor boundary prevents invalid type assertions in states
//     ENFORCED: AddWorker() discovers expected type via CollectObservedState()
//               tickWorker() validates type before calling state.Next() (Layer 3.5)
//               Panics with clear message showing worker type and actual/expected types
//     LAYER: Defense Layer 3.5 (between freshness check and state logic)
//
// =============================================================================

const (
	lockNameSupervisorMu    = "Supervisor.mu"
	lockNameSupervisorCtxMu = "Supervisor.ctxMu"
	lockNameWorkerContextMu = "WorkerContext.mu"
)

const heartbeatTickInterval = 100 // ticks between heartbeat logs

// Lock levels for ordering (lower = acquired first).
const (
	lockLevelSupervisorMu    = 1
	lockLevelSupervisorCtxMu = 2
	lockLevelWorkerContextMu = 3
)

// Supervisor manages worker lifecycles via two goroutines: observation loop and tick loop.
//
// 4-layer defense for data freshness:
//   - Layer 1: Pause FSM when data is stale (>10s)
//   - Layer 2: Restart collector when data times out (>20s)
//   - Layer 3: Reset the worker after max restart attempts, with a growing wait between resets
//   - Layer 4: Logging and metrics
//
// Single-node coordination only; distributed deployments require a different storage backend.
type Supervisor[TObserved fsmv2.ObservedState, TDesired fsmv2.DesiredState] struct {
	createdAt           time.Time
	store               storage.TriangularStoreInterface
	parent              SupervisorInterface
	ctx                 context.Context
	cachedDesiredState  fsmv2.DesiredState
	cachedFirstWorkerID atomic.Value // string - cached for GetHierarchyPathUnlocked()
	logger              deps.FSMLogger
	baseLogger          deps.FSMLogger // Un-enriched logger for child supervisors
	workers             map[string]*WorkerContext[TObserved, TDesired]
	// mu Protects access to workers map, children, and globalVars.
	//
	// This is a lockmanager.Lock wrapping sync.RWMutex to allow concurrent reads from multiple goroutines
	// (e.g., GetWorker, ListWorkers) while ensuring exclusive writes when modifying
	// worker registry state (e.g., AddWorker, RemoveWorkerForRestart).
	//
	// Lock Order: Must be acquired BEFORE WorkerContext.mu when both are needed.
	// See package-level LOCK ORDER section for details.
	mu                 *lockmanager.Lock
	lockManager        *lockmanager.LockManager
	freshnessChecker   *health.FreshnessChecker
	children           map[string]SupervisorInterface
	pendingRemoval     map[string]bool
	pendingRestart     map[string]bool
	restartRequestedAt map[string]time.Time
	removalWaitSince   map[string]time.Time
	globalVars         map[string]any
	pendingReAdds      map[string]pendingReAdd
	// pendingReAddSentrySent holds the worker IDs whose pending re-add has
	// already sent its one Sentry error. Later retries log at Debug.
	pendingReAddSentrySent map[string]bool
	stopRequestedByParent  bool
	deletionMarkedAt       time.Time
	// removing holds, per worker id, a channel that is closed when the
	// removal of that worker finishes. The worker stays in workers until its
	// final observation, and AddWorker waits on this channel for the same id.
	removing       map[string]chan struct{}
	healthChecker  *InfrastructureHealthChecker
	panicTracker   *panicRecovery
	actionExecutor *execution.ActionExecutor
	ctxCancel      context.CancelFunc
	// tickLoopDone is closed when the tickLoop goroutine exits. Stored here so
	// Shutdown() can wait for tickLoop to fully exit in Phase 4 after ctxCancel().
	// Nil when Start() has not been called (StartAsChild supervisors have no tickLoop).
	tickLoopDone <-chan struct{}
	// ctxMu Protects ctx and ctxCancel to prevent TOCTOU races during shutdown.
	//
	// Without this lock, a goroutine could check ctx.Err() (finding it non-cancelled),
	// then another goroutine calls ctxCancel(), then the first goroutine uses ctx
	// assuming it's still valid. This lock ensures atomic read-check-use patterns.
	//
	// This lock is independent from Supervisor.mu and can be acquired separately.
	// It can be acquired alone when checking context status, or after Supervisor.mu
	// if both are needed (advisory order).
	ctxMu                *lockmanager.Lock
	deps                 map[string]any
	validatedSpecHashes  map[string]string                                      // name -> hash of last validated spec
	disableMappingErrors map[disableMappingSuppressKey]disableMappingErrorEntry // log-flood suppression for disable-mapping errors
	// forceExit, when non-nil, breaks Phase 3 drain in lifecycle.go. Closed
	// upstream by cmd/main.go on a second SIGTERM. Propagated to children via
	// Config so all supervisors observe the same close. See types.go Config.ForceExit.
	forceExit                <-chan struct{}
	noStateMachineLoggedOnce sync.Map
	// lastConfigErrorLogged is the last "config_error" message logged for
	// this supervisor's own worker. A successful derive clears it.
	lastConfigErrorLogged string
	// childConfigErrorLogged maps a child name to the last "config_error"
	// message logged for it. Creating the child clears its entry.
	childConfigErrorLogged map[string]string
	// childCreateConfigError holds the name of every child whose latest
	// create attempt failed with a *config.ConfigError. A later successful
	// create, or a later failure for another reason, removes the name.
	// Guarded by s.mu.
	childCreateConfigError  map[string]struct{}
	userSpec                config.UserSpec
	workerType              string
	parentID                string
	lastUserSpecHash        string
	collectorHealth         CollectorHealth
	metricsWg               sync.WaitGroup
	tickInterval            time.Duration
	tickCount               uint64
	gracefulShutdownTimeout time.Duration
	metricsReportInterval   time.Duration
	childShutdownTimeout    time.Duration
	// lifecycleFlagMu serializes the read-modify-write of the lifecycle flags
	// (ShutdownRequested, Disabled) in the desired-state document. The per-tick
	// derive carries these flags forward across re-derivation by loading the
	// stored value and re-saving it; requestShutdown / clearShutdownRequested /
	// setDisabled are the explicit setters. The store full-replaces on write, so
	// without serialization a derive that loads the pre-shutdown value races a
	// setter's commit and saves the stale value back over it (ENG-4971). Holding
	// this mutex across each load-modify-save makes the sequences mutually
	// exclusive so the explicit setters solely own the flag values.
	lifecycleFlagMu     sync.Mutex
	circuitOpen         atomic.Bool
	panicCircuitOpen    atomic.Bool
	started             atomic.Bool
	noWorkersWarnedOnce atomic.Bool
	drainTimedOut       atomic.Bool
	enableTraceLogging  bool
	// Shared with the whole tree through setParent; only the root's Shutdown() sets it.
	exitDraining *atomic.Bool
}

// pendingReAdd is a restart whose re-add failed.
type pendingReAdd struct {
	since    time.Time
	identity deps.Identity
	// configError: the last attempt failed on the user's config, which a deleted child never gets fixed.
	configError bool
}

func NewSupervisor[TObserved fsmv2.ObservedState, TDesired fsmv2.DesiredState](cfg Config) *Supervisor[TObserved, TDesired] {
	tickInterval := cfg.TickInterval
	if tickInterval == 0 {
		tickInterval = DefaultTickInterval
	}

	observationTimeout := cfg.CollectorHealth.ObservationTimeout
	if observationTimeout == 0 {
		observationTimeout = fsmv2.DefaultObservationTimeout
	}

	staleThreshold := cfg.CollectorHealth.StaleThreshold
	if staleThreshold == 0 {
		staleThreshold = DefaultStaleThreshold
	}

	timeout := cfg.CollectorHealth.Timeout
	if timeout == 0 {
		timeout = DefaultCollectorTimeout
	}

	maxRestartAttempts := cfg.CollectorHealth.MaxRestartAttempts
	if maxRestartAttempts == 0 {
		maxRestartAttempts = DefaultMaxRestartAttempts
	}

	if staleThreshold <= 0 {
		panic(fmt.Sprintf("supervisor config error: staleThreshold must be positive, got %v", staleThreshold))
	}

	if timeout <= staleThreshold {
		panic(fmt.Sprintf("supervisor config error: timeout (%v) must be greater than staleThreshold (%v)", timeout, staleThreshold))
	}

	if maxRestartAttempts <= 0 {
		panic(fmt.Sprintf("supervisor config error: maxRestartAttempts must be positive, got %d", maxRestartAttempts))
	}

	if observationTimeout >= staleThreshold {
		panic(fmt.Sprintf("supervisor config error: observationTimeout (%v) must be less than staleThreshold (%v)", observationTimeout, staleThreshold))
	}

	if staleThreshold >= timeout {
		panic(fmt.Sprintf("supervisor config error: staleThreshold (%v) must be less than collectorTimeout (%v)", staleThreshold, timeout))
	}

	cfg.Logger.Debug("timeout_configuration",
		deps.String("worker", cfg.WorkerType),
		deps.Duration("observation_timeout", observationTimeout),
		deps.Duration("stale_threshold", staleThreshold),
		deps.Duration("collector_timeout", timeout))

	freshnessChecker := health.NewFreshnessChecker(staleThreshold, timeout)

	lm := lockmanager.NewLockManager()

	gracefulShutdownTimeout := cfg.GracefulShutdownTimeout
	if gracefulShutdownTimeout == 0 {
		gracefulShutdownTimeout = DefaultGracefulShutdownTimeout
	}

	metricsReportInterval := cfg.MetricsReportInterval
	if metricsReportInterval == 0 {
		metricsReportInterval = DefaultMetricsReportInterval
	}

	childShutdownTimeout := cfg.ChildShutdownTimeout
	if childShutdownTimeout == 0 {
		childShutdownTimeout = DefaultChildShutdownTimeout
	}

	return &Supervisor[TObserved, TDesired]{
		workerType:             cfg.WorkerType,
		workers:                make(map[string]*WorkerContext[TObserved, TDesired]),
		lockManager:            lm,
		mu:                     lm.NewLock(lockNameSupervisorMu, lockLevelSupervisorMu),
		ctxMu:                  lm.NewLock(lockNameSupervisorCtxMu, lockLevelSupervisorCtxMu),
		store:                  cfg.Store,
		logger:                 cfg.Logger,
		baseLogger:             cfg.Logger,
		tickInterval:           tickInterval,
		freshnessChecker:       freshnessChecker,
		children:               make(map[string]SupervisorInterface),
		pendingRemoval:         make(map[string]bool),
		pendingRestart:         make(map[string]bool),
		restartRequestedAt:     make(map[string]time.Time),
		removalWaitSince:       make(map[string]time.Time),
		pendingReAdds:          make(map[string]pendingReAdd),
		pendingReAddSentrySent: make(map[string]bool),
		removing:               make(map[string]chan struct{}),
		createdAt:              time.Now(),
		parentID:               "",
		exitDraining:           &atomic.Bool{},
		healthChecker:          NewInfrastructureHealthChecker(DefaultMaxInfraRecoveryAttempts, DefaultRecoveryAttemptWindow),
		panicTracker:           newPanicRecovery(DefaultPanicEscalationWindow, DefaultMaxTickPanics),
		actionExecutor:         execution.NewActionExecutor(10, cfg.WorkerType, deps.Identity{WorkerType: cfg.WorkerType}, cfg.Logger),
		collectorHealth: CollectorHealth{
			observationTimeout: observationTimeout,
			staleThreshold:     staleThreshold,
			timeout:            timeout,
			maxRestartAttempts: maxRestartAttempts,
			restartCount:       0,
		},
		userSpec:                cfg.UserSpec,
		enableTraceLogging:      cfg.EnableTraceLogging,
		gracefulShutdownTimeout: gracefulShutdownTimeout,
		metricsReportInterval:   metricsReportInterval,
		childShutdownTimeout:    childShutdownTimeout,
		forceExit:               cfg.ForceExit,
		deps:                    ensureNonNilDeps(cfg.Dependencies),
		validatedSpecHashes:     make(map[string]string),
		disableMappingErrors:    make(map[disableMappingSuppressKey]disableMappingErrorEntry),
	}
}

// ensureNonNilDeps returns deps if non-nil, or an initialized empty map.
func ensureNonNilDeps(deps map[string]any) map[string]any {
	if deps == nil {
		return make(map[string]any)
	}

	return deps
}
