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

// The vocabulary a verdict is written in: its states, its attributions, and
// the cause it names.

package resourcehealth

// State is the customer-visible health state of a verdict.
type State string

const (
	StateHealthy  State = "healthy"
	StateDegraded State = "degraded"
)

// Attribution names the dominant cause class when degraded; the members below
// declare the set. ENG-5264 widens it to host, workload, software and unknown.
type Attribution string

const (
	// AttributionUnknown: the evidence does not place the cause on either side.
	AttributionUnknown Attribution = "unknown"
	// AttributionHost: contention outside this container.
	AttributionHost Attribution = "host"
	// AttributionContainer: a cause inside this container.
	AttributionContainer Attribution = "container"
)

// The blame values a table declares as diagnosis.Signal.Attribution; the
// engine never reads them. BlameUnknown is zero, so a row that declares nothing
// blames nobody.
const (
	BlameUnknown int = iota
	BlameHost
	BlameContainer
)

// CauseKind names the reason class that degraded a resource. Each resource
// package declares its own kinds.
type CauseKind string

// Unit is the unit a cause's value is denominated in, copied from the mark pair
// that judged it.
type Unit string

// Cause is one entry in a degraded verdict: what kind of trouble it is, how
// much, in what unit, and what measured it.
type Cause struct {
	Kind CauseKind `json:"kind"`
	// Instrument tells two measurements of one signal apart.
	Instrument string `json:"instrument"`
	Unit       Unit   `json:"unit"`
	// Attribution is per cause, so it can differ from the verdict's.
	Attribution Attribution `json:"attribution"`
	Value       float64     `json:"value"`
}

// Verdict is the state, the attribution of the first cause, and the causes
// ranked by diagnosis.Rank.
//
// The json tags are the wire format of the Management Console's CpuVerdict and
// CpuCause (frontend/src/lib/utils/cpu/types.ts) and MemoryVerdict and
// MemoryCause (frontend/src/lib/utils/memory/types.ts), so renaming a tag
// changes the wire format.
type Verdict struct {
	State       State       `json:"state"`
	Attribution Attribution `json:"attribution,omitempty"`
	Causes      []Cause     `json:"causes,omitempty"`
}
