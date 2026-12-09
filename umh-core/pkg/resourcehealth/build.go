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

package resourcehealth

import (
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/diagnosis"
)

// BuildVerdict builds the Verdict from fired, the slice Engine.Observe
// returned, and sorts fired in place with diagnosis.Rank. The verdict is
// degraded when at least one signal fired and healthy otherwise, and its
// attribution is the first cause's.
//
// causeKind names the kind of one fired signal. A cause takes its blame from
// the most urgent fired refinement of its signal, or from the signal when none
// fired.
func BuildVerdict[S any](
	engine *diagnosis.Engine[S],
	fired []diagnosis.Fired,
	causeKind func(diagnosis.Fired) CauseKind,
) Verdict {
	ranked := diagnosis.Rank(fired)
	if len(ranked) == 0 {
		return Verdict{State: StateHealthy}
	}

	causes := make([]Cause, len(ranked))
	for index, firedSignal := range ranked {
		causes[index] = describeCause(engine, firedSignal, causeKind(firedSignal))
	}

	return Verdict{State: StateDegraded, Attribution: causes[0].Attribution, Causes: causes}
}

// describeCause reads the current reduction of the instrument the episode fired
// on, not Fired.Value, which keeps its firing value while the latch holds.
func describeCause[S any](engine *diagnosis.Engine[S], firedSignal diagnosis.Fired, kind CauseKind) Cause {
	// Rank does not flatten refinements, so every Fired reaching here is a
	// top-level signal, whose window path is its own name.
	value, _ := engine.Reduction(firedSignal.Signal, firedSignal.Instrument).Get()

	return Cause{
		Kind:        kind,
		Instrument:  firedSignal.Instrument,
		Unit:        Unit(firedSignal.Marks.Unit),
		Attribution: nameAttribution(declaredBlame(firedSignal)),
		Value:       value,
	}
}

// declaredBlame reads the blame the table declared for one fired signal. A
// refinement narrows the signal it hangs under, so a fired refinement answers
// in its parent's place. Refinements arrive most urgent first, which makes
// index 0 the narrowing that applies.
func declaredBlame(firedSignal diagnosis.Fired) int {
	if len(firedSignal.Refinements) > 0 {
		return firedSignal.Refinements[0].Attribution
	}

	return firedSignal.Attribution
}

// nameAttribution names a blame value. A number no row declared is unknown: the
// alternative is an empty Attribution, which reads as a value rather than as
// the absence of one.
func nameAttribution(blame int) Attribution {
	switch blame {
	case BlameHost:
		return AttributionHost
	case BlameContainer:
		return AttributionContainer
	default:
		return AttributionUnknown
	}
}
