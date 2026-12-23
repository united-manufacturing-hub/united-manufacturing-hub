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

package s6test

import (
	"slices"
	"time"
)

// An ActionKind says what an Action did.
type ActionKind string

// The kinds of actions, one for each method of s6.Library that changes
// something.
const (
	ActionWriteFile               ActionKind = "write-file"
	ActionCreateIfMissing         ActionKind = "create-if-missing"
	ActionWriteConfigEntryName    ActionKind = "write-config-entry-name"
	ActionRemoveServiceDir        ActionKind = "remove-service-dir"
	ActionWriteLogConfigEntryName ActionKind = "write-log-config-entry-name"
	ActionRemoveLogs              ActionKind = "remove-logs"
)

// An Action is one change that a handle asked for. Reads are not actions.
type Action struct {
	Time time.Time
	Kind ActionKind
	// Identity is the caller that LibraryProvider.Library named.
	Identity string
	Service  string
	// Detail is the file or the config entry name.
	Detail string
	// Err is the error the caller got; the action then changed nothing.
	Err error
}

// Actions returns every action so far, oldest first.
func (f *Fake) Actions() []Action {
	f.enter()
	defer f.leave()

	return slices.Clone(f.actions)
}

func (f *Fake) record(action Action) {
	action.Time = f.now
	f.actions = append(f.actions, action)
}
