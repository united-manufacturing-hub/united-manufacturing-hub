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
	"cmp"
	"path/filepath"
	"slices"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// A Snapshot is the state of the fake at one time.
type Snapshot struct {
	Time time.Time
	// Links says for each link in the scan directory whether its target
	// exists.
	Links map[string]bool
	// ServiceDirs holds the files of each service directory by their path in
	// it. The caller must not change their content.
	ServiceDirs map[string]map[string]FileSnapshot
	// LogDirs holds the config entry name of each log directory. It is empty when the
	// directory has none.
	LogDirs map[string]string
	// Processes and Supervisors are sorted by PID. A supervisor is in both.
	Processes   []ProcessSnapshot
	Supervisors []SupervisorSnapshot
}

// A FileSnapshot is one file of a service directory.
type FileSnapshot struct {
	Content    []byte
	Executable bool
}

// A ProcessSnapshot is one process.
type ProcessSnapshot struct {
	PID       int
	ParentPID int
	Service   string
	// Role is what the process is. Library.Processes instead derives a role
	// from the current lock files, so the two differ once a service directory
	// is deleted.
	Role       s6.ProcessRole
	WorkingDir string
	// WorkingDirDeleted is whether the working directory was deleted.
	WorkingDirDeleted bool
	HoldsServiceLock  bool
	Frozen            bool
}

// A SupervisorSnapshot is one s6-supervise.
type SupervisorSnapshot struct {
	PID        int
	Service    string
	Supervisor s6.Supervisor
	// WantUp is whether the supervisor wants its process up.
	WantUp bool
	// ChildPID is 0 while the process is down.
	ChildPID int
}

// Snapshot returns the current state.
func (f *Fake) Snapshot() Snapshot {
	f.enter()
	defer f.leave()

	return f.snapshot()
}

// SetObserver makes the fake call observe with each action when it happens,
// and with the state just before it. For the start of a process, the state
// holds that process already. The observer must not call the fake.
func (f *Fake) SetObserver(observe func(action Action, before Snapshot)) {
	f.enter()
	defer f.leave()

	f.observe = observe
}

func (f *Fake) snapshot() Snapshot {
	taken := Snapshot{
		Time:        f.now,
		Links:       map[string]bool{},
		ServiceDirs: map[string]map[string]FileSnapshot{},
		LogDirs:     map[string]string{},
	}

	for name := range f.links {
		taken.Links[name] = f.linkedDir(name) != nil
	}

	for name, dir := range f.serviceDirs {
		files := map[string]FileSnapshot{}
		for path, existing := range dir.files {
			files[path] = FileSnapshot{Content: existing.content, Executable: existing.executable}
		}

		taken.ServiceDirs[name] = files
	}

	for name, dir := range f.logDirs {
		taken.LogDirs[name] = dir.configEntryName
	}

	for _, running := range f.processes {
		taken.Processes = append(taken.Processes, f.snapshotProcess(running))
	}

	for _, running := range f.supervisors {
		taken.Supervisors = append(taken.Supervisors, snapshotSupervisor(running))
	}

	slices.SortFunc(taken.Processes, func(a, b ProcessSnapshot) int { return cmp.Compare(a.PID, b.PID) })
	slices.SortFunc(taken.Supervisors, func(a, b SupervisorSnapshot) int { return cmp.Compare(a.PID, b.PID) })

	return taken
}

func (f *Fake) snapshotProcess(running *process) ProcessSnapshot {
	return ProcessSnapshot{
		PID:               running.pid,
		ParentPID:         running.parentPID,
		Service:           running.dir.name,
		Role:              running.role,
		WorkingDir:        filepath.Join(f.paths.Repository, running.dir.name, fileOf(running.kind, "")),
		WorkingDirDeleted: running.dir.deleted,
		HoldsServiceLock:  running.holds != nil,
		Frozen:            running.frozen,
	}
}

func snapshotSupervisor(running *supervisorProcess) SupervisorSnapshot {
	taken := SupervisorSnapshot{
		PID:        running.process.pid,
		Service:    running.process.dir.name,
		Supervisor: running.process.kind,
		WantUp:     running.wantUp,
	}
	if running.child != nil {
		taken.ChildPID = running.child.pid
	}

	return taken
}
