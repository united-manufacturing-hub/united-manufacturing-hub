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

// Package s6test is a fake of the s6 library for tests. It implements
// s6.LibraryProvider and s6.Library in memory and models what s6 2.13.1.0 does
// with umh-core's services: s6-svscan, the two supervisors of a service, its
// main and its log process.
//
// A test creates a Fake with New, gives it to the code under test as its
// s6.LibraryProvider, and injects faults through the Fake's methods. Actions
// returns what happened.
//
// The fake starts no goroutine. Each call first applies every change that s6
// would have made since the last call, in time order and at the time it was
// due. It reads the time with time.Now, so inside a testing/synctest bubble it
// runs on the bubble's fake clock, and the same calls at the same times give
// the same actions.
package s6test
