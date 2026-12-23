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

package s6rules

// A StatusWord says what a flow's s6 service is doing, as the flow's status
// shows it to the user.
type StatusWord string

// The status words.
const (
	StatusStopped StatusWord = "stopped"

	StatusStarting             StatusWord = "starting"
	StatusWritingFiles         StatusWord = "starting: writing files"
	StatusLinking              StatusWord = "starting: linking"
	StatusWaitingForOldService StatusWord = "starting: waiting for the old service to be removed"
	StatusWaitingForS6         StatusWord = "starting: waiting for s6"

	StatusRunning StatusWord = "running"

	StatusProcessRestarting           StatusWord = "degraded: process restarting"
	StatusProcessRestartingRepeatedly StatusWord = "degraded: process restarting repeatedly"
	StatusProcessPaused               StatusWord = "degraded: process paused"
	StatusFilesMissing                StatusWord = "degraded: files missing"
	StatusLinkMissing                 StatusWord = "degraded: link missing"
	StatusSupervisorGone              StatusWord = "degraded: s6 supervisor gone"
	StatusProcessWithoutSupervisor    StatusWord = "degraded: process without supervisor"
	StatusSvscanNotResponding         StatusWord = "degraded: s6-svscan not responding"
	StatusNotReadable                 StatusWord = "degraded: s6 status not readable"
	StatusUnknownFormat               StatusWord = "degraded: unknown s6 status format"

	StatusStopping       StatusWord = "stopping"
	StatusUnlinking      StatusWord = "stopping: unlinking"
	StatusRemovingFiles  StatusWord = "stopping: removing files"
	StatusStoppingForced StatusWord = "stopping: forced"
)

// StatusCannotRegister returns the status word of a flow whose service name is
// refused for reason.
func StatusCannotRegister(reason string) StatusWord {
	return StatusWord("starting: cannot register: " + reason)
}

// StatusCannotWriteFiles returns the status word of a flow whose service files
// cannot be written for reason.
func StatusCannotWriteFiles(reason string) StatusWord {
	return StatusWord("starting: cannot write files: " + reason)
}

// StatusCannotLink returns the status word of a flow whose service cannot be
// linked into the scan directory for reason.
func StatusCannotLink(reason string) StatusWord {
	return StatusWord("starting: cannot link: " + reason)
}
