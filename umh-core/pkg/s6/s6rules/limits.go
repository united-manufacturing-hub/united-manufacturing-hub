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

// Package s6rules holds the values and names that all code around umh-core's
// s6 services must use alike: time limits, crash thresholds, the words a flow's
// status shows, the names of the Sentry warnings, the labels that connect an s6
// service to its entry in config.yaml, and the rule for which services umh-core
// handles. It holds no state.
package s6rules

import "time"

// The default limits. The owner of a flow's s6 service and the scan directory
// worker copy them into their own limits, where a test sets shorter ones.
const (
	// DefaultStartLimit and DefaultStopLimit are placeholders until the load
	// test at 200 flows has measured how long a start and a stop take.
	DefaultStartLimit = 2 * time.Minute
	DefaultStopLimit  = 2 * time.Minute
	// DefaultTimeoutKill is the time after a stop at which s6 sends SIGKILL.
	DefaultTimeoutKill = 30 * time.Second
	// DefaultForceCleaningWait is how long a forced cleanup waits for s6 before
	// it sends SIGKILL itself.
	DefaultForceCleaningWait = 5 * time.Second
	// DefaultStaleObservationAfter is the time without a fresh observation of
	// its s6 worker after which a flow shows as degraded.
	DefaultStaleObservationAfter = 3 * time.Second
	// DefaultSvscanReportAfter is how long s6-svscan may leave a link without a
	// supervisor before it is reported as not responding.
	DefaultSvscanReportAfter = 30 * time.Second
	// DefaultCrashLoopWindow is the time within which CrashLoopThreshold exits
	// are a crash loop.
	DefaultCrashLoopWindow = 60 * time.Second
	// DefaultRepeatedRecycleWindow is the time within which
	// RepeatedRecycleThreshold recycles are reported.
	DefaultRepeatedRecycleWindow = 10 * time.Minute
)

const (
	// CrashLoopThreshold is the number of process exits that is a crash loop.
	CrashLoopThreshold = 3
	// RepeatedRecycleThreshold is the number of recycles of one service, each
	// for a fault seen in s6, that is reported to Sentry. A recycle replaces
	// the service's s6 worker with a new one.
	RepeatedRecycleThreshold = 3
)
