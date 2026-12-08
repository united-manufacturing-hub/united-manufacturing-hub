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

// State is the customer-visible health state of a verdict. Two values and no
// third.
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

// The blame values a resource table declares beside its signals and
// refinements. diagnosis.Signal.Attribution is an int the engine carries and
// never reads, so the numbering is this package's own; nameAttribution names
// one of them. BlameUnknown is zero, so a row that declares nothing blames
// nobody.
const (
	BlameUnknown int = iota
	BlameHost
	BlameContainer
)

// CauseKind names the reason class that degraded a resource. Each resource
// package declares its own kinds.
type CauseKind string

// Unit is the unit a cause's value is denominated in, copied from the mark pair
// that judged it. No sentence interpolates it: the message layer picks its copy
// from the cause's kind and instrument, and a Cause carries the unit so a
// reader of one does not have to go back to the table for it.
type Unit string

// Cause is one entry in a degraded verdict, ordered by diagnosis.Rank. It says
// what kind of trouble it is, how much, in what unit, and what measured it, so
// the message layer can choose a sentence from the cause alone. Its json tags
// join the wire key contract the Verdict doc defines.
type Cause struct {
	Kind CauseKind `json:"kind"`
	// Instrument names the instrument that produced this cause, copied from
	// the latch that fired. A signal measured two ways needs it: host-cpu-full
	// read from /proc/stat and host-cpu-full estimated from our own usage earn
	// different sentences.
	Instrument string `json:"instrument"`
	Unit       Unit   `json:"unit"`
	// Attribution is the blame the table declared for the signal that produced
	// this cause, or for the refinement narrowing it. Each cause carries its
	// own: Rank puts starvation ahead of saturation, so the verdict's blame can
	// come from a different signal than the one a paragraph is rendering.
	Attribution Attribution `json:"attribution"`
	Value       float64     `json:"value"`
}

// Verdict is the state, the attribution of the dominant cause, and the ranked
// cause list. The message is NOT a field on it; each resource's message layer
// composes it from the Verdict and that resource's Details.
//
// The json tags are the wire key contract with the Management Console's
// CpuVerdict and CpuCause (frontend/src/lib/utils/cpu/types.ts) and
// MemoryVerdict and MemoryCause (frontend/src/lib/utils/memory/types.ts), so
// renaming a tag is a wire-format change.
type Verdict struct {
	State       State       `json:"state"`
	Attribution Attribution `json:"attribution,omitempty"`
	Causes      []Cause     `json:"causes,omitempty"`
}
