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

// Package resourcehealth declares the verdict a container resource health
// check, such as the CPU or memory check, reports, and builds it from the
// signals the diagnosis engine fired.
//
// A resource package uses it in this order:
//
//  1. Its diagnosis table declares each signal's blame as BlameUnknown,
//     BlameHost or BlameContainer. A refinement that fired replaces the blame
//     of the signal it hangs under.
//  2. It declares its own cause kinds as CauseKind constants.
//  3. Each tick it passes the fired set from Engine.Observe to BuildVerdict,
//     with a function that names the cause kind of one fired signal.
//
// The Verdict's json tags are the wire format the Management Console parses.
package resourcehealth
