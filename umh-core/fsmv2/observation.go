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

package fsmv2

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

// DetectFieldCollisions checks at init time whether T's JSON field names
// collide with reserved framework field names used by Observation.
// Called from tests to verify TStatus types do not clash with framework
// namespace. Exported so that external test packages can instantiate it with
// locally-defined status types; Go generics do not support an export_test.go
// bridge pattern for generic functions.
func DetectFieldCollisions[T any]() error {
	reserved := collectJSONFieldNames(reflect.TypeOf(observationFrameworkFields{}))

	var zero T

	tType := reflect.TypeOf(zero)
	if tType == nil {
		return errors.New("DetectFieldCollisions: T must be a concrete type, got nil (interface type)")
	}

	if tType.Kind() == reflect.Ptr {
		tType = tType.Elem()
	}

	if tType.Kind() != reflect.Struct {
		return fmt.Errorf("DetectFieldCollisions: T must be a struct, got %s", tType.Kind())
	}

	statusNames := collectJSONFieldNames(tType)

	var collisions []string

	for name := range statusNames {
		if reserved[name] {
			collisions = append(collisions, name)
		}
	}

	if len(collisions) > 0 {
		sort.Strings(collisions)

		return fmt.Errorf("DetectFieldCollisions: TStatus JSON field(s) %v collide with framework reserved field(s)", collisions)
	}

	return nil
}

// collectJSONFieldNames returns the set of JSON field names for a struct type,
// recursing into anonymous (embedded) structs that have no JSON tag.
func collectJSONFieldNames(t reflect.Type) map[string]bool {
	names := make(map[string]bool)

	for i := range t.NumField() {
		field := t.Field(i)
		tag := field.Tag.Get("json")

		if tag == "-" {
			continue
		}

		if tag == "" {
			if field.Anonymous {
				ft := field.Type
				if ft.Kind() == reflect.Ptr {
					ft = ft.Elem()
				}

				if ft.Kind() == reflect.Struct {
					for k := range collectJSONFieldNames(ft) {
						names[k] = true
					}
				}
			}

			continue
		}

		name, _, _ := strings.Cut(tag, ",")
		// Embedded structs with option-only tags (e.g., `json:",omitempty"`)
		// keep their inner fields promoted; recurse to surface real collisions
		// instead of recording the type name.
		if field.Anonymous && name == "" {
			ft := field.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}

			if ft.Kind() == reflect.Struct {
				for k := range collectJSONFieldNames(ft) {
					names[k] = true
				}
			}

			continue
		}

		if name == "" {
			name = field.Name
		}

		if name != "" {
			names[name] = true
		}
	}

	return names
}

// NewObservation wraps a developer's TStatus into an Observation
// ready for collector post-processing. The collector sets CollectedAt,
// framework metrics, action history, and accumulated worker metrics
// after CollectObservedState returns.
//
// Usage in CollectObservedState:
//
//	return fsmv2.NewObservation(MyStatus{
//	    Reachable: w.deps.CheckReachable(ctx, cfg),
//	}), nil
func NewObservation[TStatus any](status TStatus) ObservedState {
	return Observation[TStatus]{Status: status}
}

// Observation wraps a developer's TStatus into the full ObservedState
// required by the supervisor. Framework fields and TStatus fields are flattened
// to the same JSON level via custom MarshalJSON/UnmarshalJSON, preserving CSE
// delta sync granularity.
type Observation[TStatus any] struct {
	// CollectedAt is when the collection of this observation ended.
	CollectedAt time.Time `json:"collected_at"`
	// CollectionStartedAt is when the collection of this observation started.
	CollectionStartedAt time.Time `json:"collection_started_at"`
	// ChildrenView is the per-tick snapshot of children state for parent
	// workers. The value round-trips through CSE storage between the collector
	// goroutine and the reconciler goroutine, so the field MUST stay JSON-
	// serializable (see fsmv2/config/doc.go Design Intent §13). Do NOT add `omitempty`: the field
	// must serialise even for childless leaf workers so CSE round-trip stays
	// stable across ticks (a leaf that omits the key flips on/off in deltas
	// when later promoted to a parent). Adding json:"-" would break the
	// reconciler goroutine because it reads from CSE storage, not from
	// in-memory deps; see the two-goroutine architecture note in
	// supervisor/internal/collection/collector.go.
	ChildrenView config.ChildrenView `json:"childrenView"`
	// Status is the developer's business data. Flattened to top level via custom MarshalJSON.
	Status TStatus `json:"-"`
	// State is the current FSM state name (set by supervisor via SetState).
	State string `json:"state"`
	// LastActionResults contains action history (managed by supervisor).
	LastActionResults []deps.ActionResult `json:"last_action_results,omitempty"`
	// MetricsEmbedder provides framework and worker metrics (anonymous embed, inline in JSON).
	deps.MetricsEmbedder
	// ChildrenHealthy is the count of healthy children.
	ChildrenHealthy int `json:"children_healthy"`
	// ChildrenUnhealthy is the count of unhealthy children.
	ChildrenUnhealthy int `json:"children_unhealthy"`
	// ShutdownRequested mirrors the desired state's shutdown flag.
	ShutdownRequested bool `json:"ShutdownRequested"` //nolint:tagliatelle // Match existing API field name
	// DeletedAt is the stored _deleted_at (see storage.FieldDeletedAt). Only
	// the store sets it; a save drops any value a collector puts here. For an
	// observation that carries it, fsmv2client.Get returns ErrWorkerDeleted.
	DeletedAt *time.Time `json:"_deleted_at,omitempty"` //nolint:tagliatelle // CSE metadata field name
}

// observationFrameworkFields is the shared alias type used by MarshalJSON and UnmarshalJSON
// to serialize/deserialize framework fields without triggering recursive custom marshal.
//
// All Observation framework fields that participate in JSON serialization MUST
// be mirrored here. DetectFieldCollisions iterates this struct's JSON tags to
// reject TStatus types whose own JSON tags would collide with framework
// fields, so omitting an entry here would silently allow a collision.
type observationFrameworkFields struct {
	CollectedAt         time.Time           `json:"collected_at"`
	CollectionStartedAt time.Time           `json:"collection_started_at"`
	ChildrenView        config.ChildrenView `json:"childrenView"`
	State               string              `json:"state"`
	LastActionResults   []deps.ActionResult `json:"last_action_results,omitempty"`
	deps.MetricsEmbedder
	ChildrenHealthy   int        `json:"children_healthy"`
	ChildrenUnhealthy int        `json:"children_unhealthy"`
	ShutdownRequested bool       `json:"ShutdownRequested"`     //nolint:tagliatelle
	DeletedAt         *time.Time `json:"_deleted_at,omitempty"` //nolint:tagliatelle
}

// MarshalJSON produces flat JSON with framework fields and TStatus fields at the same level.
// This is required for CSE delta sync which does field-level comparison.
func (o Observation[TStatus]) MarshalJSON() ([]byte, error) {
	fw := observationFrameworkFields{
		CollectedAt:         o.CollectedAt,
		CollectionStartedAt: o.CollectionStartedAt,
		ChildrenView:        o.ChildrenView,
		State:               o.State,
		ShutdownRequested:   o.ShutdownRequested,
		LastActionResults:   o.LastActionResults,
		ChildrenHealthy:     o.ChildrenHealthy,
		ChildrenUnhealthy:   o.ChildrenUnhealthy,
		MetricsEmbedder:     o.MetricsEmbedder,
		DeletedAt:           o.DeletedAt,
	}

	fwBytes, err := json.Marshal(fw)
	if err != nil {
		return nil, fmt.Errorf("marshal framework fields: %w", err)
	}

	merged := make(map[string]json.RawMessage)
	if err := json.Unmarshal(fwBytes, &merged); err != nil {
		return nil, fmt.Errorf("unmarshal framework fields to map: %w", err)
	}

	statusBytes, err := json.Marshal(o.Status)
	if err != nil {
		return nil, fmt.Errorf("marshal status: %w", err)
	}

	var statusMap map[string]json.RawMessage
	if err := json.Unmarshal(statusBytes, &statusMap); err != nil {
		return nil, fmt.Errorf("Observation: TStatus must marshal to a JSON object, got: %s", string(statusBytes))
	}

	for k, v := range statusMap {
		if _, exists := merged[k]; exists {
			return nil, fmt.Errorf("Observation: TStatus field %q collides with framework field", k)
		}

		merged[k] = v
	}

	return json.Marshal(merged)
}

// UnmarshalJSON reverses the flat JSON back into framework fields and TStatus.
func (o *Observation[TStatus]) UnmarshalJSON(data []byte) error {
	var fw observationFrameworkFields
	if err := json.Unmarshal(data, &fw); err != nil {
		return fmt.Errorf("unmarshal framework fields: %w", err)
	}

	o.CollectedAt = fw.CollectedAt
	o.CollectionStartedAt = fw.CollectionStartedAt
	o.ChildrenView = fw.ChildrenView
	o.State = fw.State
	o.ShutdownRequested = fw.ShutdownRequested
	o.LastActionResults = fw.LastActionResults
	o.ChildrenHealthy = fw.ChildrenHealthy
	o.ChildrenUnhealthy = fw.ChildrenUnhealthy
	o.MetricsEmbedder = fw.MetricsEmbedder
	o.DeletedAt = fw.DeletedAt

	// TStatus fields coexist at the same level as framework fields;
	// json.Unmarshal ignores unknown keys for struct targets.
	var status TStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return fmt.Errorf("unmarshal status: %w", err)
	}

	o.Status = status

	return nil
}

// ---------------------------------------------------------------------------
// ObservedState interface methods
// ---------------------------------------------------------------------------

// GetTimestamp returns when the collection of this observation ended.
func (o Observation[TStatus]) GetTimestamp() time.Time {
	return o.CollectedAt
}

// GetCollectionStartedAt returns when the collection of this observation started.
func (o Observation[TStatus]) GetCollectionStartedAt() time.Time {
	return o.CollectionStartedAt
}

// LifecyclePhase classifies the observation's State string into one of the
// six canonical config.LifecyclePhase constants (PhaseUnknown, PhaseStopped,
// PhaseStarting, PhaseRunningHealthy, PhaseRunningDegraded, PhaseStopping).
// Convenience wrapper around config.ParseLifecyclePhase so state files can
// branch on the phase without reaching into the config package directly.
func (o Observation[TStatus]) LifecyclePhase() config.LifecyclePhase {
	return config.ParseLifecyclePhase(o.State)
}

// ---------------------------------------------------------------------------
// Collector duck-typed setters (value receivers returning ObservedState)
// ---------------------------------------------------------------------------

// SetState sets the FSM state name. Matches collector pattern:
//
//	interface{ SetState(string) fsmv2.ObservedState }
func (o Observation[TStatus]) SetState(s string) ObservedState {
	o.State = s

	return o
}

// SetShutdownRequested sets the shutdown requested flag. Matches collector pattern:
//
//	interface{ SetShutdownRequested(bool) fsmv2.ObservedState }
func (o Observation[TStatus]) SetShutdownRequested(v bool) ObservedState {
	o.ShutdownRequested = v

	return o
}

// SetChildrenCounts sets the healthy/unhealthy child counts. Matches collector pattern:
//
//	interface{ SetChildrenCounts(int, int) fsmv2.ObservedState }
func (o Observation[TStatus]) SetChildrenCounts(healthy, unhealthy int) ObservedState {
	o.ChildrenHealthy = healthy
	o.ChildrenUnhealthy = unhealthy

	return o
}

// SetChildrenView sets the runtime children view. Matches collector pattern:
//
//	interface{ SetChildrenView(config.ChildrenView) fsmv2.ObservedState }
func (o Observation[TStatus]) SetChildrenView(v config.ChildrenView) ObservedState {
	o.ChildrenView = v

	return o
}

// SetCollectedAt sets the observation timestamp. Matches collector pattern:
//
//	interface{ SetCollectedAt(time.Time) fsmv2.ObservedState }
func (o Observation[TStatus]) SetCollectedAt(t time.Time) ObservedState {
	o.CollectedAt = t

	return o
}

// SetCollectionStartedAt sets when the collection started. Matches collector pattern:
//
//	interface{ SetCollectionStartedAt(time.Time) fsmv2.ObservedState }
func (o Observation[TStatus]) SetCollectionStartedAt(t time.Time) ObservedState {
	o.CollectionStartedAt = t

	return o
}

// SetWorkerMetrics sets the worker-level metrics. Matches collector pattern:
//
//	interface{ SetWorkerMetrics(deps.Metrics) fsmv2.ObservedState }
func (o Observation[TStatus]) SetWorkerMetrics(m deps.Metrics) ObservedState {
	o.Metrics.Worker = m

	return o
}

// SetFrameworkMetrics sets the framework-level metrics. Matches collector pattern:
//
//	interface{ SetFrameworkMetrics(deps.FrameworkMetrics) fsmv2.ObservedState }
func (o Observation[TStatus]) SetFrameworkMetrics(fm deps.FrameworkMetrics) ObservedState {
	o.Metrics.Framework = fm

	return o
}

// SetActionHistory sets the action result history. Matches collector pattern:
//
//	interface{ SetActionHistory([]deps.ActionResult) fsmv2.ObservedState }
func (o Observation[TStatus]) SetActionHistory(h []deps.ActionResult) ObservedState {
	o.LastActionResults = h

	return o
}
