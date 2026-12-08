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

// Naming the cause kind of a fired signal and reading the blame declared for
// it. pkg/resourcehealth builds the cause from both.

package cpuhealth

import (
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/diagnosis"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

// causeKind names the cause kind of one fired signal. Each signal names its own
// kind.
func causeKind(firedSignal diagnosis.Fired) resourcehealth.CauseKind {
	// One arm per signal and no default arm: a signal named nowhere below
	// names no kind, rather than borrowing the kind of whichever arm happens to
	// sit last.
	switch firedSignal.Identity.Signal {
	case signalThrottling:
		return CauseKindThrottling
	case signalPressure:
		return CauseKindPressure
	case signalSteal:
		return CauseKindSteal
	case signalHostCpuFull:
		return CauseKindHostCpuFull
	case signalContainerLimitFull:
		return CauseKindContainerLimitFull
	}

	return ""
}

// declaredBlame reads the blame the table declared for one fired signal. A
// refinement narrows the signal it hangs under, so a fired refinement answers
// in its parent's place. Refinements arrive most urgent first, which makes
// index 0 the narrowing that applies.
func declaredBlame(firedSignal diagnosis.Fired) int {
	if len(firedSignal.Refinements) > 0 {
		return firedSignal.Refinements[0].Attribution
	}

	return firedSignal.Identity.Attribution
}
