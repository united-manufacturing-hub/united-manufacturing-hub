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

// Declared here, not in supervisor, because MaxObservationAge needs them and fsmv2 cannot import supervisor.
const (
	// DefaultObservationInterval is the collection cadence of a worker type that
	// registered none.
	// Invariant I11: ObservationInterval < StaleThreshold so multiple attempts occur before data is marked stale.
	DefaultObservationInterval = 1 * time.Second

	// MaxCgroupThrottlePeriod is two default cfs_period_us, so two throttles in a row fit.
	// https://docs.docker.com/config/containers/resource_constraints/
	MaxCgroupThrottlePeriod = 200 * time.Millisecond

	// observationTimeoutHeadroom is how much longer than one interval and one throttle period a collection may run.
	observationTimeoutHeadroom = 1 * time.Second

	// DefaultObservationTimeout is how long one collection may run before it is cancelled.
	// Invariant I7: ObservationTimeout < StaleThreshold < CollectorTimeout.
	DefaultObservationTimeout = DefaultObservationInterval + MaxCgroupThrottlePeriod + observationTimeoutHeadroom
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
// every interval may be and still count as fresh. It assumes the default timeout.
func MaxObservationAge(interval time.Duration) time.Duration {
	return interval + // one missed observation
		interval + // the wait for the next one
		DefaultObservationTimeout + // which runs until it is cancelled
		MaxCgroupThrottlePeriod // a throttled container runs it late
}

// MaxObservationAgeFor returns MaxObservationAge of the interval the collector
// uses for the worker type: its registered one, else DefaultObservationInterval.
func MaxObservationAgeFor(workerType string) time.Duration {
	if interval, registered := ObservationIntervalFor(workerType); registered {
		return MaxObservationAge(interval)
	}

	return MaxObservationAge(DefaultObservationInterval)
}
