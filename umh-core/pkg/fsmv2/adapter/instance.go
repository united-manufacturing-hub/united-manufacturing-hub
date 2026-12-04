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

package adapter

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	publicfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/serviceregistry"
)

const (
	// storeReadTimeout bounds how long getFreshStatus blocks on a CSE store read.
	// The StateReader non-blocking contract requires a deadline-bounded context.
	storeReadTimeout = 100 * time.Millisecond

	// unregisteredStaleFallback is the staleAfter window applied when the worker
	// type has no registered observation interval. Hardcoded (rather than reading
	// the supervisor's DefaultObservationInterval) to keep the adapter cycle-free.
	unregisteredStaleFallback = 1 * time.Second
)

// HealthReporter is the verdict-reading seam the adapter owns. The stored status
// type (TStatus) satisfies it structurally when it carries a health verdict
// (e.g. simple.Status[T]). The adapter imports nothing from simple: it reads the
// verdict off the stored status via a type assertion to this interface.
type HealthReporter interface {
	HealthVerdict() (degraded bool, reason string)
}

// AdaptedInstance wraps an fsmv2 child worker observed via the global
// FSMv2Client and satisfies publicfsm.FSMInstance.
//
// All lifecycle methods (CreateInstance, RemoveInstance, etc.) are no-ops: an
// fsmv2 worker manages its own lifecycle through the shared global runtime. The
// instance reads state via GetFresh and resolves it through a fixed
// framework-owned resolution; the developer supplies only mapFresh (the Fresh +
// healthy leaf) and mapObserved (the full ObservedState).
//
// TConfig is the domain config type flowing through the fsmv1 control loop.
// TStatus is the worker's stored status type (e.g. simple.Status[Raw]).
type AdaptedInstance[TConfig, TStatus any] struct {
	mapFresh    func(cfg TConfig, status TStatus) string
	mapObserved func(cfg TConfig, status TStatus) publicfsm.ObservedState
	log         deps.FSMLogger

	// states carries the worker's declared fsmv1 state words for the
	// adapter-decided exits (bootstrap, unknown, degraded verdict, stale). It
	// comes from WorkerManagerSpec.States; every field it uses is required there,
	// so the worker always declares the words a consuming fsmv1 FSM recognizes.
	// The isDisabled exit (returns desiredState) and the Fresh+healthy leaf
	// (returns mapFresh) are developer-owned and deliberately outside this
	// vocabulary.
	states StateVocabulary

	cfg TConfig

	ref          dynamicchildren.Ref
	desiredState string

	minRequiredTime time.Duration
	// staleAfter is the observation-age threshold for Stale classification:
	// fsmv2.MaxObservationAge of the worker type's registered interval, or the 1s fallback
	// when unregistered. Framework-owned, not a developer knob.
	staleAfter time.Duration

	// holdLastStatusOnUnknown turns on the hold-and-re-map rule of
	// GetLastObservedState; see WorkerManagerSpec.HoldLastStatusOnUnknown.
	holdLastStatusOnUnknown bool

	// isDisabled is set when the worker is deliberately disabled (not running).
	// GetCurrentFSMState returns desiredState directly so the fsmv1 control loop
	// sees current==desired and does not wait for a state transition.
	isDisabled bool

	// mu guards the fields below it. The fsmv1 control loop may call
	// GetCurrentFSMState and GetLastObservedState concurrently.
	mu sync.Mutex

	// lastState is the most recently resolved state, held on an Unknown read
	// so a single read hiccup does not flap a healthy worker.
	lastState string

	// lastStatus is the status of the last read that was not Unknown, held on
	// an Unknown read when holdLastStatusOnUnknown is set. haveLastStatus
	// reports whether such a read has happened.
	lastStatus     TStatus
	haveLastStatus bool
}

// newAdaptedInstance builds an AdaptedInstance. ref must match the Ref used in
// Upsert/Delete so reads resolve to the correct child observation. states is the
// worker's declared vocabulary, required so the adapter-decided exits always have
// a word to return. Construction is unexported: the WorkerManager builds
// instances internally from a spec.
func newAdaptedInstance[TConfig, TStatus any](
	ref dynamicchildren.Ref,
	cfg TConfig,
	desiredState string,
	minRequiredTime time.Duration,
	mapFresh func(cfg TConfig, status TStatus) string,
	mapObserved func(cfg TConfig, status TStatus) publicfsm.ObservedState,
	isDisabled bool,
	log deps.FSMLogger,
	states StateVocabulary,
	holdLastStatusOnUnknown bool,
) *AdaptedInstance[TConfig, TStatus] {
	if log == nil {
		log = deps.NewNopFSMLogger()
	}

	return &AdaptedInstance[TConfig, TStatus]{
		ref:                     ref,
		cfg:                     cfg,
		desiredState:            desiredState,
		minRequiredTime:         minRequiredTime,
		staleAfter:              staleAfterFor(ref.WorkerType),
		mapFresh:                mapFresh,
		mapObserved:             mapObserved,
		isDisabled:              isDisabled,
		log:                     log,
		states:                  states,
		holdLastStatusOnUnknown: holdLastStatusOnUnknown,
	}
}

// staleAfterFor returns fsmv2.MaxObservationAge of the worker type's registered
// observation interval, falling back to unregisteredStaleFallback when the type
// has no registered interval.
func staleAfterFor(workerType string) time.Duration {
	if interval, ok := fsmv2.ObservationIntervalFor(workerType); ok {
		return fsmv2.MaxObservationAge(interval)
	}

	return unregisteredStaleFallback
}

// getFreshStatus reads the child status for ref, bounded by storeReadTimeout.
// A nil client (FF-off) or any read error maps to Unknown so the caller can hold
// the last known state instead of flapping.
func (i *AdaptedInstance[TConfig, TStatus]) getFreshStatus() (TStatus, fsmv2client.Freshness) {
	var zero TStatus

	c := fsmv2client.GetClient()
	if c == nil {
		return zero, fsmv2client.Unknown
	}

	ctx, cancel := context.WithTimeout(context.Background(), storeReadTimeout)
	defer cancel()

	obs, freshness, err := fsmv2client.GetFresh[TStatus](ctx, c, i.ref, i.staleAfter)
	if err != nil {
		return zero, fsmv2client.Unknown
	}

	return obs.Status, freshness
}

// --- publicfsm.FSMInstance implementation ---

// GetCurrentFSMState resolves the fsmv1 state via the framework-owned resolution.
// The isDisabled exit returns desiredState; the adapter-decided Starting and
// Degraded exits return the declared StateVocabulary words (required, so always
// set); and the Fresh+healthy leaf returns the developer's mapFresh output.
// Every resolved state (except the isDisabled shortcut) is cached into lastState.
func (i *AdaptedInstance[TConfig, TStatus]) GetCurrentFSMState() string {
	// Step 1: disabled → desired state directly, without reading the client.
	if i.isDisabled {
		return i.desiredState
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	status, freshness := i.getFreshStatus()
	resolved := i.resolve(status, freshness)
	i.lastState = resolved

	var reason string
	if hr, ok := any(status).(HealthReporter); ok {
		_, reason = hr.HealthVerdict()
	}

	i.log.Debug("adapter resolve",
		deps.String("workerType", i.ref.WorkerType), deps.String("name", i.ref.Name),
		deps.Any("freshness", freshness), deps.String("resolved", resolved), deps.String("reason", reason))

	return resolved
}

// resolve classifies a (status, freshness) pair into an fsmv1 state. mu is held by the caller.
func (i *AdaptedInstance[TConfig, TStatus]) resolve(status TStatus, freshness fsmv2client.Freshness) string {
	// Step 2: Unknown (nil client / read error) → hold last known state.
	if freshness == fsmv2client.Unknown {
		if i.lastState == "" {
			return i.states.Starting
		}

		return i.lastState
	}

	// Step 3: degraded verdict on the stored status → the declared Degraded word.
	if hr, ok := any(status).(HealthReporter); ok {
		if degraded, _ := hr.HealthVerdict(); degraded {
			return i.states.Degraded
		}
	}

	// Step 4: nothing to read → the declared Starting word. The consuming fsmv1
	// FSM reads this as "coming up" (e.g. nmap's IsStartingState).
	if freshness == fsmv2client.NotFound || freshness == fsmv2client.Deleted {
		return i.states.Starting
	}

	// Step 5: stale (missed polls) → the declared Degraded word.
	if freshness == fsmv2client.Stale {
		return i.states.Degraded
	}

	// Step 6: Fresh + not degraded → developer's Fresh-case mapping.
	return i.mapFresh(i.cfg, status)
}

// GetDesiredFSMState returns the configured desired state.
func (i *AdaptedInstance[TConfig, TStatus]) GetDesiredFSMState() string {
	return i.desiredState
}

// SetDesiredFSMState always errors: the desired state is driven by config, not
// set imperatively through the fsmv1 control loop.
func (i *AdaptedInstance[TConfig, TStatus]) SetDesiredFSMState(_ string) error {
	return errors.New("adapter: desired state is driven by config, not set imperatively")
}

// IsTransientStreakCounterMaxed always returns false: the adapter has no
// transient-streak concept.
func (i *AdaptedInstance[TConfig, TStatus]) IsTransientStreakCounterMaxed() bool {
	return false
}

// Reconcile is a no-op: the fsmv2 worker reconciles itself in its own runtime.
func (i *AdaptedInstance[TConfig, TStatus]) Reconcile(_ context.Context, _ publicfsm.SystemSnapshot, _ serviceregistry.Provider) (error, bool) {
	return nil, false
}

// Remove deletes the ref from the shared registry, despawning the fsmv2 child.
func (i *AdaptedInstance[TConfig, TStatus]) Remove(_ context.Context) error {
	if c := fsmv2client.GetClient(); c != nil {
		c.Delete(i.ref)
	}

	return nil
}

// GetLastObservedState maps the observation to the developer's ObservedState.
// It always delegates to mapObserved so the returned concrete type is the same
// on every tick: on a non-Fresh read getFreshStatus yields a zero status, so
// mapObserved receives a zero status and produces the developer's type with
// empty content rather than a foreign framework type a consumer's type
// assertion would trip on. mapObserved must tolerate a zero status.
//
// With HoldLastStatusOnUnknown on, an Unknown read instead re-maps the
// cached last status; see WorkerManagerSpec.HoldLastStatusOnUnknown.
func (i *AdaptedInstance[TConfig, TStatus]) GetLastObservedState() publicfsm.ObservedState {
	status, freshness := i.getFreshStatus()
	if i.holdLastStatusOnUnknown {
		status = i.holdLastStatus(status, freshness)
	}

	// mapObserved is developer code and may read this instance, so it runs
	// without mu.
	return i.mapObserved(i.cfg, status)
}

// holdLastStatus keeps status unless freshness is Unknown, and returns the
// kept status for an Unknown read.
func (i *AdaptedInstance[TConfig, TStatus]) holdLastStatus(status TStatus, freshness fsmv2client.Freshness) TStatus {
	i.mu.Lock()
	defer i.mu.Unlock()

	if freshness != fsmv2client.Unknown {
		i.lastStatus, i.haveLastStatus = status, true

		return status
	}

	if !i.haveLastStatus {
		return status
	}

	return i.lastStatus
}

// GetMinimumRequiredTime returns the configured minimum required time.
func (i *AdaptedInstance[TConfig, TStatus]) GetMinimumRequiredTime() time.Duration {
	return i.minRequiredTime
}

// --- publicfsm.FSMInstanceActions no-ops (monitor-only) ---

// CreateInstance is a no-op: the fsmv2 runtime owns instance creation.
func (i *AdaptedInstance[TConfig, TStatus]) CreateInstance(_ context.Context, _ filesystem.Service) error {
	return nil
}

// RemoveInstance is a no-op: removal is actuated by Remove.
func (i *AdaptedInstance[TConfig, TStatus]) RemoveInstance(_ context.Context, _ filesystem.Service) error {
	return nil
}

// StartInstance is a no-op: the fsmv2 runtime owns lifecycle.
func (i *AdaptedInstance[TConfig, TStatus]) StartInstance(_ context.Context, _ filesystem.Service) error {
	return nil
}

// StopInstance is a no-op: the fsmv2 runtime owns lifecycle.
func (i *AdaptedInstance[TConfig, TStatus]) StopInstance(_ context.Context, _ filesystem.Service) error {
	return nil
}

// UpdateObservedStateOfInstance is a no-op: observations are read on demand via
// getFreshStatus, not pushed by the control loop.
func (i *AdaptedInstance[TConfig, TStatus]) UpdateObservedStateOfInstance(_ context.Context, _ serviceregistry.Provider, _ publicfsm.SystemSnapshot) error {
	return nil
}

// CheckForCreation always returns true: the fsmv2 child is always eligible.
func (i *AdaptedInstance[TConfig, TStatus]) CheckForCreation(_ context.Context, _ filesystem.Service) bool {
	return true
}

var _ publicfsm.FSMInstance = (*AdaptedInstance[struct{}, struct{}])(nil)
