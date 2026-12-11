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

// Package adapter runs an fsmv2 worker behind the fsmv1 FSMInstance / FSMManager
// interfaces, generically, so an fsmv2-backed component drops into the existing
// control loop without a hand-written bridge per worker type.
//
// A WorkerManager reconciles a fleet: it diffs the desired configs pulled from a
// SystemSnapshot against its instance map, Upserts new and changed workers and
// Deletes removed ones through the global fsmv2client, and exposes each as an
// AdaptedInstance. The manager is the whole fsmv1 surface; the developer never
// writes an FSMInstance.
//
// # Framework-owned state resolution
//
// The adapter resolves the fsmv1 state centrally so a missing or wrong developer
// mapping cannot fall through to a false-healthy state. GetCurrentFSMState
// resolves in this precedence; the developer only ever touches the last case:
//
//  1. disabled (desired state stopped)          -> the desired state, no store read
//  2. Unknown (nil client / read hiccup)        -> hold the last known state (the declared Starting word if none)
//  3. degraded verdict (poll error or Health)   -> the declared Degraded word
//  4. NotFound / Deleted (nothing to read)      -> the declared Starting word
//  5. Stale (older than fsmv2.MaxObservationAge) -> the declared Degraded word
//  6. Fresh and healthy                          -> the developer's MapFresh
//
// Every managed worker declares its own fsmv1 state words via
// WorkerManagerSpec.States for the exits the adapter decides (2-5). There are no
// framework defaults: an incomplete vocabulary fails at construction, so a worker
// always reports the words its own FSM recognizes. Each declared word must be one
// the consuming FSM's Is<State>State predicates recognize. This output vocabulary
// is distinct from a simple worker's own state machine.
//
// The verdict is read off the stored status through the HealthReporter interface,
// so the adapter imports nothing from the worker package and stays generic over
// the stored status type. An observation is stale once it is older than
// fsmv2.MaxObservationAge of the worker type's registered observation interval
// (1s when unregistered), not a developer knob. Because the desired state is config-driven,
// SetDesiredFSMState returns an error and the fsmv1 lifecycle methods are
// no-ops; only Remove actuates (it Deletes the ref).
//
// # The Spec
//
// WorkerType, the four functions, and the state vocabulary are required;
// ConfigEqual, CfgFor, IsEnabled, MinRequiredTime and Log default:
//
//	WorkerManagerSpec[TConfig, TStatus]{
//	    WorkerType     string                                                    // required
//	    ExtractConfigs func(SystemSnapshot) []TConfig                            // required
//	    NameOf         func(cfg TConfig) string                                  // required
//	    MapFresh       func(cfg TConfig, status TStatus) string                  // required (Fresh case only)
//	    MapObserved    func(cfg TConfig, status TStatus) publicfsm.ObservedState // required
//	    States         StateVocabulary{Starting, Degraded, Stopped, DesiredRunning string} // required
//	    ConfigEqual    func(a, b TConfig) bool                    // default reflect.DeepEqual
//	    CfgFor         func(cfg TConfig) (map[string]any, error)  // default JSON round-trip
//	    IsEnabled      func(cfg TConfig) bool                     // default from the desired state
//	    MinRequiredTime time.Duration                            // default 0
//	}
//
// TStatus is the STORED status type. For a worker built with package simple that
// is simple.Status[Raw], so MapFresh/MapObserved receive the wrapper and unwrap
// its .Result:
//
//	adapter.NewWorkerManager(adapter.WorkerManagerSpec[Config, simple.Status[Status]]{
//	    WorkerType:     "port_monitor",
//	    ExtractConfigs: func(s publicfsm.SystemSnapshot) []Config { return configsFrom(s) },
//	    NameOf:         func(c Config) string { return c.Address },
//	    MapFresh: func(_ Config, s simple.Status[Status]) string {
//	        if s.Result.Open {
//	            return "open"
//	        }
//	        return "closed"
//	    },
//	    MapObserved: func(_ Config, s simple.Status[Status]) publicfsm.ObservedState {
//	        return ObservedState{Open: s.Result.Open}
//	    },
//	    States: adapter.StateVocabulary{
//	        Starting:       "starting",
//	        Degraded:       "degraded",
//	        Stopped:        "stopped",
//	        DesiredRunning: "running",
//	    },
//	})
//
// The ref is derived internally from {WorkerType, NameOf(cfg)}; instances are
// built by the manager, so there is no caller-supplied constructor.
package adapter
