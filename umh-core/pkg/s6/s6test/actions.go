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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// An ActionKind says what an Action did.
type ActionKind string

// The kinds of actions: one for each method of s6.Library that changes
// something, what s6 does on its own, and the faults a test injects.
const (
	ActionWriteFile               ActionKind = "write-file"
	ActionCreateIfMissing         ActionKind = "create-if-missing"
	ActionWriteConfigEntryName    ActionKind = "write-config-entry-name"
	ActionRemoveServiceDir        ActionKind = "remove-service-dir"
	ActionWriteLogConfigEntryName ActionKind = "write-log-config-entry-name"
	ActionRemoveLogs              ActionKind = "remove-logs"
	ActionLink                    ActionKind = "link"
	ActionUnlink                  ActionKind = "unlink"
	ActionStart                   ActionKind = "start"
	ActionStop                    ActionKind = "stop"
	ActionKillProcessGroup        ActionKind = "kill-process-group"
	ActionRescan                  ActionKind = "rescan"
	ActionRescanAndPrune          ActionKind = "rescan-and-prune"
	ActionKill                    ActionKind = "kill"
	ActionProcessStart            ActionKind = "process-start"
	ActionProcessExit             ActionKind = "process-exit"
	ActionFault                   ActionKind = "fault"
)

// An Action is one change that a handle asked for, that s6 made or that a test
// injected. Reads are not actions.
type Action struct {
	Time time.Time
	Kind ActionKind
	// Identity is the caller that LibraryProvider.Library named, and empty for
	// what s6 did and for a fault.
	Identity string
	// RequestedBy is the worker that asked for a link or an unlink.
	RequestedBy string
	Service     string
	// Detail is the file, the config entry name or the fault.
	Detail string
	// Supervisor is the supervisor that s6-svc addressed.
	Supervisor s6.Supervisor
	// PID and Role are those of the process that started, exited, was
	// killed or got a fault. Role is empty when Kill found no such process of the service.
	PID  int
	Role s6.ProcessRole
	// PIDSources are the reads from which the caller had the PID that it gave to
	// Kill, in the order it first used them.
	PIDSources []PIDSource
	// Exit is how the process exited.
	Exit s6.Exit
	// LastCommand is ActionStart or ActionStop, whichever the service got last
	// before its process started, or empty when there was none.
	LastCommand ActionKind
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

	if f.observe != nil {
		f.observe(action, f.snapshot())
	}

	f.actions = append(f.actions, action)
}
