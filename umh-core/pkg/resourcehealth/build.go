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

// BuildVerdict ranks the fired set and builds the Verdict. Nothing runs before
// the ranking: every fired signal reaches it, and diagnosis.Rank is the only
// thing that orders Verdict.Causes.
//
// Exactly one rule decides State: degraded when at least one signal fired this
// tick, healthy when none did, with no severity floor and no second condition.
// The verdict's attribution is the one on the cause Rank put first.
//
// causeKind names the kind of one fired signal. blame returns the blame value
// the table declared for it, or for the refinement narrowing it.
func BuildVerdict[S any](
	engine *diagnosis.Engine[S],
	fired []diagnosis.Fired,
	causeKind func(diagnosis.Fired) CauseKind,
	blame func(diagnosis.Fired) int,
) Verdict {
	ranked := diagnosis.Rank(fired)
	if len(ranked) == 0 {
		return Verdict{State: StateHealthy}
	}

	causes := make([]Cause, len(ranked))
	for index, firedSignal := range ranked {
		causes[index] = describeCause(engine, firedSignal, causeKind(firedSignal), blame(firedSignal))
	}

	return Verdict{State: StateDegraded, Attribution: causes[0].Attribution, Causes: causes}
}

// describeCause maps one fired signal to a Cause. The value is the CURRENT
// reduction of the instrument that produced the latch, read back through
// Engine.Reduction — not Fired.Value, which is stamped at the firing tick and
// stays constant while the latch holds; the cause values are the current
// windowed number, which moves while the latch is held (the throttling ratio
// decays, the settled headroom deepens). The unit comes from the mark pair that
// judged the instrument, and the instrument's own name rides along so the
// message layer can tell two ways of measuring one signal apart without asking
// the engine again.
//
// Which instrument to read is Fired.Instrument and nothing else, for every
// signal. A signal answered two ways therefore reports the arm its episode
// fired on, even after the other arm's window has matured and selection has
// moved to it. CPU steal is where that is visible: the mean fires within
// seconds of a start, the percentile takes twenty samples, and both arms share
// one mark pair, so nothing re-stamps the latch and the episode reports the mean
// until it releases.
func describeCause[S any](engine *diagnosis.Engine[S], firedSignal diagnosis.Fired, kind CauseKind, blame int) Cause {
	// Rank does not flatten refinements, so every Fired reaching here is a
	// top-level signal, whose window path is its own name.
	value, _ := engine.Reduction(firedSignal.Signal, firedSignal.Instrument).Get()

	return Cause{
		Kind:        kind,
		Instrument:  firedSignal.Instrument,
		Unit:        Unit(firedSignal.Marks.Unit),
		Attribution: nameAttribution(blame),
		Value:       value,
	}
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
