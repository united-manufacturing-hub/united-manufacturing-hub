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

// The CPU cause kinds, and the units and reserves the CPU mark pairs are written
// in. The verdict format the cause kinds appear in is pkg/resourcehealth.

package cpuhealth

import "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"

// The reason classes that can degrade CPU health.
const (
	// CauseKindHostCpuFull's host-headroom arm and CauseKindContainerLimitFull
	// are the same measurement — capacity less the load on it less a reserve,
	// in cores — against two ceilings. The host's cores are one ceiling and the
	// container's own CPU limit is the other, and the remedy differs by which
	// one was reached. The load subtracted differs with the ceiling: the
	// machine's whole busy time against the host's cores, this container's own
	// usage against its own limit.
	CauseKindHostCpuFull        resourcehealth.CauseKind = "host-cpu-full"
	CauseKindContainerLimitFull resourcehealth.CauseKind = "container-limit-full"
	CauseKindThrottling         resourcehealth.CauseKind = "throttling"
	CauseKindPressure           resourcehealth.CauseKind = "pressure"
	CauseKindSteal              resourcehealth.CauseKind = "steal"
)

// The units the CPU mark pairs are denominated in. Each signal_*.go
// declares one beside its marks, and the Technical Details table reads it to
// decide whether a threshold is written as a percentage or as a cores figure.
const (
	unitRatio    = "ratio"
	unitFraction = "fraction"
	unitCores    = "cores"
)

// cpuReserveCores is the no-limit headroom reserve: one core set aside for
// Redpanda. It is Redpanda's default maxCores (--smp), not a calibration
// guess. buildDetails stamps it onto Details.ReserveCores, so the message
// reads the same number the verdict subtracted.
const cpuReserveCores = 1.0

// limitReserveFraction is the limit-mode headroom reserve: the fraction of a
// container's own CPU quota held back as headroom, cpuReserveCores' pair for
// limit mode. buildDetails stamps the product onto Details.ReserveCores the
// same way.
const limitReserveFraction = 0.10
