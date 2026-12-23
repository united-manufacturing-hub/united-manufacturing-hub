# FSMv2

Type-safe state machine framework for managing worker lifecycles with compile-time safety.

> **Implementation details**: For Go idiom patterns, code examples, and API contracts, see `doc.go`.

## Quick Start

**Start here:** The [`workers/example/helloworld/`](../pkg/fsmv2/workers/example/helloworld/) directory contains a minimal working example with extensive comments. See its [README](../pkg/fsmv2/workers/example/helloworld/README.md) for step-by-step instructions.

```bash
# Run the existing examples
go run pkg/fsmv2/cmd/runner/main.go --list          # List all scenarios
go run pkg/fsmv2/cmd/runner/main.go --scenario=helloworld  # Runs the helloworld worker against a mock filesystem
go run pkg/fsmv2/cmd/runner/main.go --scenario=simple --duration=5s      # Parent with 2 children
```

### Creating a New Worker

Start from the example whose shape matches yours. If your worker has children, start from `workers/example/exampleparent/`. If it does not, start from `workers/example/helloworld/`.

```bash
# 1. Copy the template structure
workers/myworker/
├── worker.go           # Worker interface (3 methods) + init() for registration
├── userspec.go         # User configuration schema
├── dependencies.go     # External dependencies
├── snapshot/
│   └── snapshot.go     # ObservedState (embeds DesiredState with json:",inline")
├── state/
│   ├── stopped.go      # Initial state
│   └── running.go      # Target state
└── action/
    └── start.go        # I/O operation (idempotent)

# 2. CRITICAL: Name types correctly (folder "myworker" → types "MyworkerXxx")
# 3. Implement the 3 Worker methods in worker.go
# 4. Add init() function to register with factory
# 5. Test with local runner
```

**New to FSMv2?** Read [How it works](#how-it-works) below, then see [File structure](#file-structure-for-a-worker) for the full template.

---

## Modeling your worker

FSMv2 runs the same control loop as a PLC or a room thermostat: observe the process, compare to the desired state, actuate, repeat. Your worker maps to three parts of that loop.

### The control loop

- **`CollectObservedState` is the sensor.** Read the world: check if an action completed, query a service, measure a connection. Read-only I/O. Example: helloworld reads `deps.HasSaidHello()` to see if the greeting was logged (`worker.go:115`).
- **`State.Next()` is the controller.** Pure logic, no I/O. It compares observed state to desired state and decides: change state, or emit an action. Example: helloworld's `RunningState` checks shutdown, then checks the observed mood (`state/running.go:35`).
- **Actions are the actuator.** Change the world: write files, send HTTP requests, authenticate. Always idempotent. Example: helloworld's `SayHelloAction` logs a greeting and sets a flag; the communicator's `AuthenticateAction` gets a JWT token.

Sensor reads from Dependencies; actuator changes the external world and writes results back through Dependencies. The controller touches neither.

### Lifecycle phases

Each state embeds a base type that tells the supervisor which phase the control loop is in:

- `helpers.StoppedBase`: loop is off, no observation or actuation happening
- `helpers.StartingBase`: first observations arriving, actuator not yet confirmed working
- `helpers.RunningHealthyBase`: loop running, health checks passing
- `helpers.RunningDegradedBase`: loop running, but health checks failing (sensor sees a problem the actuator cannot fully fix)
- `helpers.StoppingBase`: actuator shutting down gracefully, loop winding down

See `helpers/base_states.go` for the source. Example: helloworld's `RunningState` embeds `helpers.RunningHealthyBase` (`state/running.go:26`).

Your states handle process deviations: is the port open? Is the sync working? Is the token expired? The supervisor handles instrumentation failures: stale observations, collector crashes, action panics, timeouts. You don't write states for those. In control loop terms, your controller handles the process. The supervisor is the watchdog that monitors the instruments.

---

## How it works

FSMv2 is a **state machine supervisor**:

1. **You define** States (decision logic) and Actions (I/O operations)
2. **Supervisor runs the control loop** [described above](#the-control-loop): observe, compare, actuate, repeat (~4µs per worker per tick)
3. **State transitions happen** when observations change, NOT when actions complete

```text
Config Change → DeriveDesiredState() → Supervisor compares → State.Next() decides → Action executes → CollectObservedState() → Loop
```

**What you implement**: 3 Worker methods + States + Actions. **What you don't**: retries, timeouts, metrics, lifecycle management.

## Motivation

FSMv2 solves problems from UMH Classic (Kubernetes-based) and FSMv1:

| Problem | FSMv2 Solution |
|---------|----------------|
| **2-3 days** to set up FSMv1 boilerplate | ~55% less code, focused on business logic |
| 30+ second pod creation in Kubernetes | Sub-100ms configuration changes |
| "Callback hell" - 6 channels, 4 goroutines in Communicator alone | Single-threaded tick loop, no async coordination |
| AI couldn't help (would "freestyle and break things") | Clean patterns AI can understand and generate |
| Pod states don't reflect actual health | Explicit states: `running`, `degraded` (with reason), `stopped` |

FSMv2 implements the same [observe → compare → actuate](#the-control-loop) pattern as Kubernetes controllers and PLCs.

### For FSMv1 developers

| FSMv1 Pattern | FSMv2 Equivalent |
|---------------|------------------|
| 8 files per FSM (machine.go, actions.go, reconcile.go, ...) | 3 Worker methods + states + actions |
| looplab FSM library with callbacks | Struct-based states with `Next()` method |
| State as string constants | State as Go types (compile-time safety) |
| Business logic mixed with boilerplate | Worker has business logic, Supervisor has boilerplate |
| `fsm_callbacks.go` (fail-free) | States are pure functions (no I/O) |
| `manager.go` lifecycle handling | Supervisor handles automatically |
| Observation snapshot via complex manager | `CollectObservedState()` - you implement |
| Desired via config parsing | `DeriveDesiredState()` - you implement |

**Key mindset shift**: You write business logic (states, actions). The supervisor handles everything else.

## Worker interface

### The 3 worker methods

```go
type Worker interface {
    // Query actual system state (runs in background goroutine, ~1s interval)
    // Must include timestamp for staleness detection
    CollectObservedState(ctx context.Context, desired DesiredState) (ObservedState, error)

    // Transform user config to desired state (called on config change)
    DeriveDesiredState(spec interface{}) (DesiredState, error)

    // Return the initial state for new workers (called once at startup)
    GetInitialState() State[any, any]
}
```

### States: pure functions with Next()

States are concrete Go types (not strings). Each state implements `Next()`, which returns a `NextResult` built with `fsmv2.Transition()`:

```go
// States embed a lifecycle base and implement Next()
type StoppedState struct{ helpers.StoppedBase }
type TryingToStartState struct{ helpers.StartingBase }
type RunningState struct{ helpers.RunningHealthyBase }

// Next() returns a NextResult containing: state, signal, action, reason, children
func (s *TryingToStartState) Next(snapAny any) fsmv2.NextResult[any, any] {
    snap := fsmv2.ConvertWorkerSnapshot[MyConfig, MyStatus](snapAny)

    // ALWAYS check shutdown first
    if snap.ShouldStop() {
        return fsmv2.Transition(&StoppedState{}, fsmv2.SignalNone, nil, "stop required: "+snap.StopReason(), nil)
    }
    // Check observation - did the process start?
    if snap.Status.IsRunning {
        return fsmv2.Transition(&RunningState{}, fsmv2.SignalNone, nil, "process is running", nil)
    }
    // Not running yet - emit action to start it.
    return fsmv2.Transition(s, fsmv2.SignalNone, &StartAction{}, "starting process", nil)
}
```

State files return through `fsmv2.Transition()`. The architecture test rejects `fsmv2.Result[...]` and `fsmv2.WrapAction[...]` calls in state files. The fifth argument is the set of children a parent worker wants. `nil` means no opinion: the supervisor uses the children from `DeriveDesiredState`, and deletes every child when that list is nil too. Only a worker that a restart or a collector reset created leaves the children unchanged until its first `Next`. See `NextResult.Children` in `api.go`.

### State transitions: observation-driven

State transitions happen when observed state changes, NOT when actions complete. Actions can fail, so the pattern is: emit action → observe result → then transition.

Return EITHER a state change OR an action from `Next()`, not both. See [State XOR action rule](#state-xor-action-rule).

### State names

Every state must implement `String()` for logging and metrics. Use `helpers.DeriveStateName()` to derive the name automatically; it strips the `State` suffix and preserves casing:

```go
func (s *TryingToStartState) String() string {
    return helpers.DeriveStateName(s)  // returns "TryingToStart"
}
```

**Naming convention**: `DeriveStateName` produces PascalCase names (`RunningState` → `"Running"`, `TryingToStartState` → `"TryingToStart"`, `StoppedState` → `"Stopped"`).

Reason strings are the 4th argument to `fsmv2.Transition()` in `Next()`, not a separate method. See the `Next()` example above.

### Signals

States return a signal alongside the next state and action:

| Signal | Meaning | When to Use |
|--------|---------|-------------|
| `SignalNone` | Normal operation | Default for most transitions |
| `SignalNeedsRemoval` | Ready to be removed | After cleanup complete, parent can delete this worker |
| `SignalNeedsRestart` | Needs full restart | Unrecoverable error: the supervisor replaces the worker with a new one at once, without its stop states |

### Actions: where I/O happens

All actions must be idempotent.

```go
type StartProcessAction struct{}  // Empty struct - no fields

func (a *StartProcessAction) Execute(ctx context.Context, deps any) error {
    // Type assertion is safe - supervisor guarantees correct dependency type per worker
    d := deps.(MyDependencies)

    // Check if already done (idempotency)
    if d.ProcessManager().IsRunning() {
        return nil  // Already started, safe to call again
    }
    return d.ProcessManager().Start(ctx)
}

func (a *StartProcessAction) Name() string { return "StartProcess" }
```

**Thread-safety note**: The tick loop is single-threaded (State.Next() is safe), but Actions execute in a parallel worker pool. Dependencies passed to `Execute()` must use mutexes/atomics for any shared state modified by actions.

### I/O isolation rule

| Component | I/O | Purpose |
|-----------|-----|---------|
| States | NO (pure functions) | Decide next state + action |
| Actions | WRITE (idempotent) | Change the world: HTTP, file, network I/O |
| Worker | READ (query system state) | Collect observations from dependencies and state store |

### State XOR action rule

`State.Next()` should return EITHER a state change OR an action, not both:

```go
// Correct: Action without state change
return currentState, SignalNone, &SomeAction{}

// Correct: State change without action
return NewState{}, SignalNone, nil

// Avoid: Both at once (supervisor will reject)
return NewState{}, SignalNone, &SomeAction{}  // Don't do this
```

## File structure for a worker

```text
workers/myworker/
├── worker.go           # Worker interface (3 methods)
├── userspec.go         # User configuration schema
├── dependencies.go     # External dependencies (HTTP client, etc.)
├── snapshot/
│   ├── observed.go     # What system actually is (the "core")
│   └── desired.go      # What user wants
├── state/
│   ├── stopped.go      # Initial state
│   ├── trying_to_start.go  # Transitional state
│   └── running.go      # Target state
└── action/
    ├── start.go        # I/O operation (idempotent)
    └── stop.go         # Cleanup action
```

## The triangle model

Every worker in FSMv2 is represented by three components:

```text
        IDENTITY
       (What it is)
           /\
          /  \
         /    \
        /      \
    DESIRED  OBSERVED
   (Want)     (Have)
       \      /
        \    /
      RECONCILIATION
      (Make have = want)
```

- **Identity**: Immutable worker identification (ID, name, type)
- **Desired**: Target state to achieve (derived from user intent via DeriveDesiredState)
- **Observed**: Actual system state (from CollectObservedState)

The supervisor runs a single-threaded reconciliation loop that makes observed state match desired state.

### Transformation pipeline

User configuration is **transformed**, not copied:

```text
UserSpec (user intent)      →  "I want it warm at 8am"
        ↓
    DeriveDesiredState()    →  parses, validates, computes
        ↓
DesiredState (technical)    →  { Temperature: 22°C, Humidity: 45%, Schedule: [...] }
```

Think of it like a smart thermostat: The user enters "I want it warm" (UserSpec). The thermostat derives the ideal humidity and temperature settings (DesiredState). The control loop then makes the actual room match those settings.

`DesiredState` may differ significantly from `UserSpec`. The `DeriveDesiredState()` function can parse YAML, validate input, compute derived fields, and apply defaults.

### Snapshots

The term comes from PLC control theory: PLCs read all input states and save them into a "processing image of inputs" - a frozen point-in-time view. The PLC runs its logic based on that snapshot for deterministic behavior. FSMv2 follows the same pattern.

## Example: Communicator worker

The old Communicator had "6 channels and 4 goroutines to send messages to REST API... impossible to debug."

FSMv2 Communicator is a clean state machine:

```text
Stopped → Syncing ↔ Recovering
   ↑         ↓          ↓
   └─────────┴──────────┘
```

**State machine flow**:
1. `StoppedState`: Initial state, transitions on startup
2. `SyncingState`: Orchestrates `TransportWorker` child (which runs `PushWorker`/`PullWorker`), monitors child health
3. `RecoveringState`: Error recovery with intelligent backoff by error type

Authentication, token expiry, and transport lifecycle are handled internally by `TransportWorker` and its children.

**Key design decisions**:
- I/O operations (HTTP) isolated in Actions, never in States
- Actions update shared state via Dependencies (thread-safe setters)
- CollectObservedState reads from Dependencies (thread-safe getters)

### Enabling FSMv2 Features

FSMv2 features are controlled via environment variables:

```bash
docker run -d \
  -e AUTH_TOKEN=your-auth-token \
  -e API_URL=https://management.umh.app \
  umh-core:latest
```

| Variable | Required | Description |
|----------|----------|-------------|
| `AUTH_TOKEN` | No | Authentication token from the Management Console. Without it and `API_URL`, umh-core runs without a Management Console connection |
| `API_URL` | No | Backend relay server URL, needed together with `AUTH_TOKEN` to connect to the Management Console (e.g., `https://management.umh.app`) |
| `USE_FSMV2_MEMORY_MONITOR` | No | FSMv2 container memory monitoring; defaults to `false` (legacy memory reading). Read once at startup, so changing it requires a restart. While no fresh reading is available, memory counts as degraded and bridges are held back. Temporary migration flag |

### Disabling FSMv2 Features

FSMv2 is the only bring-up path, so most features have no legacy runtime to
revert to. The FSMv2 memory monitor is off by default and is turned on with
`USE_FSMV2_MEMORY_MONITOR` (see the table above). The persistence worker's
memory cleanup runs unconditionally, and the `USE_FSMV2_MEMORY_CLEANUP` flag
that used to gate it no longer exists. The CPU health check is the only CPU
status, and the `USE_FSMV2_CPU` flag that used to turn it off no longer exists.

### Verifying FSMv2 Communicator

To verify that FSMv2 communicator is enabled and working:

#### Check Metrics

```bash
curl localhost:8080/metrics | grep fsmv2
```

You should see metrics like `umh_fsmv2_*` indicating the FSMv2 supervisor is running.

#### Watch Communicator Logs

```bash
cat /data/logs/umh-core/current | grep fsmv2
```

Or to follow logs in real-time:

```bash
tail -f /data/logs/umh-core/current | grep fsmv2
```

You should see log entries like `supervisor_heartbeat` with `hierarchy_path` containing `communicator` and `worker_states` showing the current state (e.g., `Syncing`).

#### Enable Debug Logging

For more detailed FSMv2 logs, set `LOGGING_LEVEL=DEBUG`:

```bash
# In Docker
docker run -e LOGGING_LEVEL=DEBUG ...

# In docker-compose.yml
services:
  umh-core:
    environment:
      - LOGGING_LEVEL=DEBUG
```

Then filter for FSMv2-specific logs:

```bash
tail -f /data/logs/umh-core/current | grep fsmv2
```

Debug output includes action completions, state changes, and observation updates:

```text
[DEBUG] action_completed - hierarchy_path=.../communicator-001(communicator), action_name=sync, duration_ms=122
[DEBUG] observed_changed - worker=.../communicator-001(communicator), changes=[{... CollectedAt modified}]
[INFO]  supervisor_heartbeat - hierarchy_path=.../communicator-001(communicator), tick=400, worker_states=map[communicator-001:Syncing]
```

## Supervisor responsibilities

Developers implement business logic; the supervisor handles:

| Feature | What You Don't Write | Default Behavior |
|---------|---------------------|------------------|
| **Observation** | Backoff on errors, stale detection | 10s stale → pause, 20s → restart collector |
| **Actions** | Worker pool, panic recovery, timeout | 10 workers, 30s timeout, auto-retry |
| **Metrics** | FrameworkMetrics auto-injected | TimeInCurrentStateMs, StateTransitionsTotal |
| **Persistence** | Delta checking (skips unchanged writes) | Automatic I/O reduction |
| **Deletion** | `IsShutdownRequested()` is true once the owner removes the worker | Stop states clean up, then the worker is removed |
| **Templates** | Variable expansion (User/Global/Internal) | Strict mode (fails on missing) |
| **Children** | Spawn, manage, reconcile child workers | Automatic lifecycle |

### Template variables

Three namespaces, flattened for templates:
- **User**: `{{ .IP }}`, `{{ .PORT }}` (from connection config)
- **Global**: `{{ .global.api_endpoint }}` (fleet-wide settings)
- **Internal**: `{{ .internal.id }}` (runtime-only, not persisted)
- **Location**: `{{ .location_path }}` (computed from ISA-95 hierarchy)

Strict mode: missing variables fail immediately (no silent omissions).

### Child worker management

Parents declare children via a package-level `RenderChildren(cfg, enabled bool)` function called from each state's `Next()`. The returned slice is the set of children that should exist on this tick:

```go
// children.go in your parent worker package
func RenderChildren(cfg MyParentConfig, enabled bool) ([]config.ChildSpec, error) {
    specs := make([]config.ChildSpec, 0, cfg.Count)
    for i := range cfg.Count {
        specs = append(specs, config.ChildSpec{
            Name:       fmt.Sprintf("child-%d", i),
            WorkerType: "mychildtype",
            UserSpec:   config.UserSpec{ /* ... */ },
            Enabled:    enabled,
        })
    }
    return specs, nil
}
```

In your states' `Next()`:

- Alive-trajectory states (Running, Degraded, TryingToStart) call `RenderChildren(cfg, true)` and pass the slice through.
- Stop-trajectory states (TryingToStop, Stopped) choose one of two patterns:
  - Children hold state that must survive the stop, such as the transport's push buffer: call `RenderChildren(cfg, false)`. The children stop and stay in Stopped. exampleparent does this.
  - Children hold no state: leave them out of the list. Each omitted child is deleted and cleans up what it owns. Flows on FSMv2 will do this when the user stops them (ENG-6597).

The supervisor reconciles from this slice. Omitting a child deletes it: the child sees `snap.IsShutdownRequested`, cleans up what it owns and is removed. An empty list deletes every child. A child listed with `Enabled=false` stops and stays.

Leave children out only while the parent's desired state is stopped (`UserSpec.State`), and read that from the desired state, not from the parent's current state. A new parent worker starts in Stopped, so a parent that left its children out because it is in Stopped would delete the children it should take over.

The supervisor applies the list as follows, first match wins:

- A deleted parent deletes every child.
- A parent worker that a restart or a collector reset created leaves them unchanged until it has run `Next`, whatever its `DeriveDesiredState` lists. A parent worker added for the first time uses the `DeriveDesiredState` list until its first `Next`.
- Otherwise the list applies as above, whatever state the parent is in.

A restart, a collector reset and umh-core's exit run no stop states and delete no worker. Only a deletion sets `IsShutdownRequested`. The only stops that keep a worker are `Enabled=false` from its parent and `state: stopped` in the user's config.

> **Note:** children are disabled by default. `Enabled` is a plain bool whose zero value is `false`, so a spec that never sets it produces a child that spawns but stays in Stopped — with no validation error. Set `Enabled` explicitly in every spec, or build specs via `config.NewChildSpec`, which requires it as a parameter.

`ChildSpec` in `config/childspec.go` has the fields `Name`, `WorkerType`, `UserSpec` (which holds the child's `Config` and `Variables`), `Enabled` and `Dependencies`. [`exampleparent/children.go`](../pkg/fsmv2/workers/example/exampleparent/children.go) shows the `Enabled=false` pattern. The transport worker in the Management Console repository uses it too, in `cryptolib/runtimes/umhcore/transport/snapshot/children.go`.

**Accessing children's state from the parent**: `snap.ChildrenView` holds one `config.ChildInfo` per child on every tick. Each entry has the child's `Name`, `StateName` and `StateReason`, and the flags `IsHealthy`, `IsOperational`, `IsStopped`, `IsStale` and `IsCircuitOpen`. A state reads it in `Next()`:

```go
func (s *RunningState) Next(snapAny any) fsmv2.NextResult[any, any] {
    snap := fsmv2.ConvertWorkerSnapshot[MyParentConfig, MyParentStatus](snapAny)
    // ... shutdown check, then render the children as in RenderChildren above

    for _, child := range snap.ChildrenView.Children {
        if !child.IsHealthy && !child.IsStopped {
            reason := fmt.Sprintf("child %s is %s: %s", child.Name, child.StateName, child.StateReason)
            return fsmv2.Transition(&DegradedState{}, fsmv2.SignalNone, nil, reason, children)
        }
    }

    return fsmv2.Transition(s, fsmv2.SignalNone, nil, "all children healthy", children)
}
```

`ChildrenView` also has aggregate fields, computed when the supervisor builds it: `HealthyCount` and `UnhealthyCount` (stopped children count as neither), and `AllHealthy`, `AllOperational` and `AllStopped`. The counts `snap.ChildrenHealthy` and `snap.ChildrenUnhealthy` are the legacy interface; new workers read `ChildrenView`.

A child's full observed state is not in `ChildrenView`. To read it, call `LoadObservedTyped()` on the `deps.StateReader` that `GetStateReader()` returns. Do this in `CollectObservedState()`, because `Next()` does no I/O.

### FrameworkMetrics (auto-injected)

Available via `snapshot.Observed.Metrics.Framework`:
- `TimeInCurrentStateMs` - how long in current state
- `StateTransitionsTotal` - total transition count
- `CollectorRestarts` - observation collector restart count
- `StartupCount` - persistent counter across restarts

### Data freshness protection

The supervisor handles stale observations:
1. Data older than 10s → FSM paused with clear logging
2. Data older than 20s → collector restarted with exponential backoff
3. Max 3 restart attempts → the worker is reset: a new worker replaces it, without its stop states. Resets back off from 1 to 5 minutes, and only the first reset of a run goes to Sentry
4. Circuit breaker state → observable via Prometheus

These steps also apply while a worker is deleted, because its cleanup acts on what the observation reports.

## Testing

### Local runner

Run FSM scenarios locally without deploying:

```bash
# List available scenarios
go run pkg/fsmv2/cmd/runner/main.go --list

# Run a scenario
go run pkg/fsmv2/cmd/runner/main.go --scenario=simple --duration=10s

# Debug mode with tracing
go run pkg/fsmv2/cmd/runner/main.go --scenario=communicator --log-level=debug
```

`--list` prints every scenario. Every scenario is registered in `Registry` or `LiveRegistry`.

### Unit tests

```bash
# Run all FSMv2 tests: the workers in umh-core, then the module
ginkgo -r ./pkg/fsmv2/
(cd fsmv2 && ginkgo -r)

# Run with race detection
ginkgo -r -race ./pkg/fsmv2/
(cd fsmv2 && ginkgo -r -race)

# Focus on specific patterns
ginkgo run --focus="State transitions" -v ./pkg/fsmv2/
```

### Architecture tests

Validate enforced patterns (lock ordering, immutability, state naming):

```bash
ginkgo run --focus="Architecture" -v ./pkg/fsmv2/
```

### Testing your worker

1. **State transitions**: Call `Next()` with test snapshots
2. **Action idempotency**: Verify actions are safe to call multiple times
3. **Shutdown handling**: Test the `snap.ShouldStop()` path in all states

**Example test pattern:**

```go
It("should transition to Running when process is observed", func() {
    snap := helpers.BuildTestSnapshot(
        MyObservedState{IsRunning: true},
        &MyDesiredState{},
    )
    state := &TryingToStartState{}
    result := state.Next(snap)

    Expect(result.State).To(BeAssignableToTypeOf(&RunningState{}))
    Expect(result.Signal).To(Equal(fsmv2.SignalNone))
    Expect(result.Action).To(BeNil())
})
```

## Troubleshooting

| Symptom | Check | Resolution |
|---------|-------|------------|
| Stuck in `TryingTo*` state | Action logs for errors | Fix action failure or external dependency |
| Running but not working | Observation timestamps | Verify `CollectObservedState()` queries actual system |
| Won't shut down | `snap.ShouldStop()` check | Ensure all states check shutdown first |
| Action runs multiple times | Action idempotency | Add "already done" check before work |
| Data considered stale | Circuit breaker metrics | Check observation collection errors |

**Performance baseline**: ~4µs per worker per tick, linear O(n) scaling (see benchmark tests).

## Further reading

- [Kubernetes Controllers](https://kubernetes.io/docs/concepts/architecture/controller/) - The control loop pattern
- [IT/OT Control Loops](https://learn.umh.app/lesson/introduction-into-it-ot-control-loop/) - Manufacturing context
- [UMH Core vs Classic](https://docs.umh.app/umh-core-vs-classic-faq) - Why we moved from Kubernetes
- [Why S6 exists](https://skarnet.org/software/s6/why.html) - Process supervision philosophy
- [The Docker Way](https://github.com/just-containers/s6-overlay?tab=readme-ov-file#the-docker-way) - Multi-process container rationale
