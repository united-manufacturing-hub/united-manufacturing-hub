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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// A PIDSource is a read that returned a PID to a caller.
type PIDSource string

// The reads that return a PID.
const (
	SourceProcesses         PIDSource = "processes"
	SourceRunningProcessPID PIDSource = "running-process-pid"
	SourceStatus            PIDSource = "status"
)

// readPID is a PID that the caller named identity has read.
type readPID struct {
	identity string
	pid      int
}

func (h *handle) rememberPID(pid int, source PIDSource) {
	key := readPID{identity: h.identity, pid: pid}
	if pid == 0 || slices.Contains(h.fake.pidSources[key], source) {
		return
	}

	h.fake.pidSources[key] = append(h.fake.pidSources[key], source)
}

func (h *handle) RunningProcessPID(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) (int, error) {
	path, err := h.fake.supervisePath(name, kind, "service-lock")
	if err != nil {
		return 0, err
	}

	return readPath(ctx, h.fake, path, func() (int, error) {
		pid := h.fake.serviceLockHolder(name.String(), kind)
		h.rememberPID(pid, SourceRunningProcessPID)

		return pid, nil
	})
}

// serviceLockHolder returns the PID that holds the lock on the current
// service-lock file of the service, or 0.
func (f *Fake) serviceLockHolder(name string, kind s6.Supervisor) int {
	dir, dirExists := f.serviceDirs[name]
	if !dirExists {
		return 0
	}

	lockFile, fileExists := dir.files[fileOf(kind, serviceLockPath)]
	if !fileExists {
		return 0
	}

	holder := f.lockHolder(lockFile)
	if holder == nil {
		return 0
	}

	return holder.pid
}

func (h *handle) Processes(ctx context.Context, name s6.ServiceName) ([]s6.Process, error) {
	mainLock, err := h.fake.filePath(name, fileOf(s6.MainSupervisor, serviceLockPath))
	if err != nil {
		return nil, err
	}

	logLock, err := h.fake.filePath(name, fileOf(s6.LogSupervisor, serviceLockPath))
	if err != nil {
		return nil, err
	}

	path := filepath.Join(h.fake.paths.ProcRoot, "*", name.String())

	return readPath(ctx, h.fake, path, func() ([]s6.Process, error) {
		processes := h.fake.processesOf(name.String())
		for _, listed := range processes {
			h.rememberPID(listed.PID, SourceProcesses)
		}

		return processes, nil
	}, mainLock, logLock)
}

// processesOf lists the processes as the real library finds them in /proc: by
// the name of their working directory, also when the directory was deleted, and
// with the roles that the current service locks give them.
func (f *Fake) processesOf(name string) []s6.Process {
	mainHolder := f.serviceLockHolder(name, s6.MainSupervisor)
	logHolder := f.serviceLockHolder(name, s6.LogSupervisor)

	var processes []s6.Process

	for _, candidate := range f.processes {
		if candidate.dir.name != name {
			continue
		}

		// the real library leaves out a process whose cwd it cannot read
		if errorAt(f.files.readErrors, "read", f.workingDirLink(candidate.pid)) != nil {
			continue
		}

		listed := s6.Process{
			PID:               candidate.pid,
			Role:              s6.RoleOther,
			HoldsServiceLock:  candidate.pid == mainHolder || candidate.pid == logHolder,
			ChildOfSupervisor: candidate.parentPID != svscanPID,
		}

		switch {
		case candidate.supervisor != nil:
			listed.Role = candidate.role
		case candidate.pid == mainHolder:
			listed.Role = s6.RoleMain
		case candidate.pid == logHolder:
			listed.Role = s6.RoleLog
		case listed.ChildOfSupervisor:
			listed.Role = s6.RoleWaitingCopy
		}

		processes = append(processes, listed)
	}

	slices.SortFunc(processes, func(a, b s6.Process) int { return cmp.Compare(a.PID, b.PID) })

	return processes
}

func (f *Fake) workingDirLink(pid int) string {
	return filepath.Join(f.paths.ProcRoot, strconv.Itoa(pid), "cwd")
}

func (h *handle) Kill(ctx context.Context, name s6.ServiceName, pid int) error {
	if !name.IsValid() {
		return s6.ErrNameZero
	}

	h.fake.enter()
	defer h.fake.leave()

	target, err := h.killTarget(ctx, name, pid)

	action := Action{
		Kind:       ActionKill,
		Identity:   h.identity,
		Service:    name.String(),
		PID:        pid,
		PIDSources: slices.Clone(h.fake.pidSources[readPID{identity: h.identity, pid: pid}]),
		Err:        err,
	}
	if target != nil {
		action.Role = target.role
	}

	h.fake.record(action)

	if target != nil {
		h.fake.kill(target)
	}

	return err
}

// killTarget returns the process of the service with the PID, or nil when it
// has exited, the PID belongs to a process of another service, or its working
// directory may not be read.
func (h *handle) killTarget(ctx context.Context, name s6.ServiceName, pid int) (*process, error) {
	if pid < 2 {
		return nil, fmt.Errorf("kill %d: %w", pid, s6.ErrPID)
	}

	err := h.fake.awaitRead(ctx, h.fake.workingDirLink(pid))
	if errors.Is(err, fs.ErrPermission) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("kill %d: %w", pid, err)
	}

	for _, candidate := range h.fake.processes {
		if candidate.pid == pid && candidate.dir.name == name.String() {
			return candidate, nil
		}
	}

	return nil, nil
}
