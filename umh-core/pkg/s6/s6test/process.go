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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

const firstPID = 101

// A process is a supervisor or a process that a supervisor started.
type process struct {
	pid       int
	parentPID int
	role      s6.ProcessRole
	// dir and kind are the process's working directory: the service directory,
	// or its log subdirectory.
	dir  *serviceDir
	kind s6.Supervisor
	// supervisor is set when the process is an s6-supervise.
	supervisor *supervisorProcess
}

func (f *Fake) newProcess(dir *serviceDir, kind s6.Supervisor, role s6.ProcessRole, parentPID int) *process {
	created := &process{pid: f.nextPID, parentPID: parentPID, role: role, dir: dir, kind: kind}
	f.nextPID++
	f.processes = append(f.processes, created)

	return created
}

func (f *Fake) endProcess(ended *process) {
	f.recordProcess(ActionProcessExit, ended)

	f.processes = slices.DeleteFunc(f.processes, func(other *process) bool { return other == ended })

	if ended.supervisor != nil {
		f.removeSupervisor(ended.supervisor)
	}
}

func (f *Fake) recordProcess(kind ActionKind, changed *process) {
	f.record(Action{Kind: kind, Service: changed.dir.name, PID: changed.pid, Role: changed.role})
}
