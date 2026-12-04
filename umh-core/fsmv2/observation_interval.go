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
	"sync"
	"time"
)

// The observation defaults are declared here rather than in supervisor, so that
// MaxObservationAge, which callers outside supervisor use, can read them.
const (
	// DefaultObservationInterval is the collection cadence of a worker type that
	// registered none.
	DefaultObservationInterval = 1 * time.Second

	// MaxCgroupThrottlePeriod is the maximum CPU throttling period for Docker/Kubernetes cgroups.
	// 200ms buffer (2x default cfs_period_us) accounts for consecutive throttles.
	// Reference: https://docs.docker.com/config/containers/resource_constraints/
	MaxCgroupThrottlePeriod = 200 * time.Millisecond

	// DefaultObservationTimeout is how long one collection may run before it is cancelled.
	DefaultObservationTimeout = DefaultObservationInterval + MaxCgroupThrottlePeriod + 1*time.Second
)

// observationIntervals maps a worker type to its collection cadence. It is in
// this core package (not register, which imports supervisor, nor supervisor,
// which would not be visible to the fsmv1 adapter) so both the supervisor's
// collector and the fsmv1 adapter read one source of truth without an import
// cycle.
var observationIntervals sync.Map // map[string]time.Duration

// RegisterObservationInterval records the collection cadence for a worker type,
// typically from simple.MonitorSpec.Interval at registration. A non-positive duration
// is ignored so the caller falls back to its own default. Safe for concurrent
// use; last write wins.
func RegisterObservationInterval(workerType string, interval time.Duration) {
	if interval <= 0 {
		return
	}

	observationIntervals.Store(workerType, interval)
}

// ObservationIntervalFor returns the registered collection cadence for a worker
// type and whether one was registered. When ok is false the caller applies its
// own default, usually DefaultObservationInterval.
func ObservationIntervalFor(workerType string) (time.Duration, bool) {
	v, ok := observationIntervals.Load(workerType)
	if !ok {
		return 0, false
	}

	return v.(time.Duration), true
}

// MaxObservationAge returns the oldest an observation of a worker that observes
// every interval may be and still count as fresh: one missed observation, the wait
// for the next check, a check that runs to DefaultObservationTimeout, and one
// MaxCgroupThrottlePeriod of scheduling delay. It assumes the default timeout.
func MaxObservationAge(interval time.Duration) time.Duration {
	return 2*interval + DefaultObservationTimeout + MaxCgroupThrottlePeriod
}
