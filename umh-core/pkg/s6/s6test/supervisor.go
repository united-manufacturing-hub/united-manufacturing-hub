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
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// This file models s6-supervise.
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/supervision/s6-supervise.c

const (
	// maxDeathTally is how many exits death_tally keeps.
	maxDeathTally = 100
	// killRetry is how long s6-supervise waits after a SIGKILL for the process
	// to exit before it sends another.
	killRetry = 5 * time.Second
)

// serviceLockPath is the file that the process of a service locks.
const serviceLockPath = "supervise/service-lock"

// superviseFiles is what one supervisor writes into its supervise directory.
type superviseFiles struct {
	// status is nil until a supervisor has run in the directory.
	status     *s6.Status
	deathTally []s6.Exit
}

type supervisorProcess struct {
	process *process
	service *scannedService
	control fifo
	wantUp  bool
	// stamp is when the child last started or exited, or the supervisor
	// started.
	stamp time.Time
	// child is nil while the service is down.
	child *process
	// startAt is the earliest time of the next start while child is nil.
	startAt time.Time
	// killAt is when timeout-kill passes, or the zero time.
	killAt time.Time
	// exitRequested is a signal of s6-svscan that the supervisor has not
	// handled yet. An exiting supervisor exits once its child has.
	exitRequested bool
	exiting       bool
}

// supervisorOf returns the supervisor that runs in dir, or nil.
func (f *Fake) supervisorOf(dir *serviceDir, kind s6.Supervisor) *supervisorProcess {
	for _, supervisor := range f.supervisors {
		if supervisor.process.dir == dir && supervisor.process.kind == kind {
			return supervisor
		}
	}

	return nil
}

// stepSupervisors makes the next change that a supervisor makes now, and
// reports whether there was one.
func (f *Fake) stepSupervisors() bool {
	for _, supervisor := range f.supervisors {
		if f.stepSupervisor(supervisor) {
			return true
		}
	}

	return false
}

func (f *Fake) stepSupervisor(supervisor *supervisorProcess) bool {
	if !supervisor.isRunning() {
		return false
	}

	child := supervisor.child

	switch {
	case child != nil && child.ended:
		f.reapChild(supervisor)
	case supervisor.exitRequested:
		supervisor.exitRequested = false
		f.beginExit(supervisor)
	case child == nil && supervisor.exiting:
		f.endProcess(supervisor.process, s6.Exit{Time: f.now})
	case !supervisor.control.isEmpty():
		f.applySvcCommand(supervisor, supervisor.control.pop())
	case child == nil && supervisor.wantUp && !supervisor.startAt.After(f.now):
		f.startChild(supervisor)
	case child != nil && supervisor.killIsDue(f.now):
		supervisor.killAt = f.now.Add(killRetry)
		f.kill(child)
	default:
		return false
	}

	return true
}

// isRunning reports whether the supervisor handles anything. One that got a
// SIGKILL no longer does.
func (s *supervisorProcess) isRunning() bool {
	return s.process.canRun() && !s.process.exitPending
}

func (s *supervisorProcess) killIsDue(now time.Time) bool {
	return !s.killAt.IsZero() && !s.killAt.After(now)
}

func (f *Fake) considerSupervisor(due *dueTime, supervisor *supervisorProcess) {
	if !supervisor.isRunning() {
		return
	}

	if supervisor.child == nil && supervisor.wantUp {
		due.consider(supervisor.startAt)
	}

	if supervisor.child != nil && !supervisor.killAt.IsZero() {
		due.consider(supervisor.killAt)
	}
}

// initSupervisor does what s6-supervise does before its main loop.
func (f *Fake) initSupervisor(supervisor *supervisorProcess) {
	supervisor.wantUp = !supervisor.hasFile(s6.DownFile.String())
	supervisor.stamp = f.now
	supervisor.startAt = f.now
	supervisor.files().deathTally = nil
	supervisor.writeStatus()
}

func (s *supervisorProcess) files() *superviseFiles {
	return &s.process.dir.supervise[s.process.kind]
}

func (s *supervisorProcess) hasFile(relativePath string) bool {
	_, exists := s.process.dir.files[fileOf(s.process.kind, relativePath)]

	return exists
}

func (s *supervisorProcess) writeStatus() {
	status := s6.Status{Stamp: wallTime(s.stamp), WantUp: s.wantUp}
	if s.child != nil {
		status.PID = s.child.pid
	}

	s.files().status = &status
}

// wallTime returns t as the real library parses it from an s6 file.
func wallTime(t time.Time) time.Time {
	return t.Round(0).UTC()
}

func (f *Fake) applySvcCommand(supervisor *supervisorProcess, command s6Command) {
	downFile := fileOf(supervisor.process.kind, s6.DownFile.String())

	switch command {
	case startCommand:
		delete(supervisor.process.dir.files, downFile)

		supervisor.wantUp = true
		if supervisor.child == nil {
			supervisor.startAt = f.now
		}
	case stopCommand:
		if !supervisor.process.dir.deleted {
			supervisor.process.dir.files[downFile] = &file{}
		}

		f.stopChild(supervisor)
	case killProcessGroupCommand:
		if supervisor.child != nil {
			f.kill(supervisor.child)
		}
	}

	supervisor.writeStatus()
}

// stopChild sends SIGTERM to the child and starts timeout-kill.
func (f *Fake) stopChild(supervisor *supervisorProcess) {
	supervisor.wantUp = false

	if supervisor.child == nil {
		return
	}

	f.terminate(supervisor.child)
	// s6-supervise sends SIGCONT after the SIGTERM
	supervisor.child.frozen = false

	supervisor.killAt = time.Time{}
	if timeout := supervisor.timeoutKill(); timeout > 0 {
		supervisor.killAt = f.now.Add(timeout)
	}
}

// timeoutKill returns the time in the timeout-kill file, or 0 when there is
// none and s6 never sends SIGKILL.
func (s *supervisorProcess) timeoutKill() time.Duration {
	milliseconds, isValid := s.readNumber("timeout-kill")
	if !isValid {
		return 0
	}

	return time.Duration(milliseconds) * time.Millisecond
}

// readNumber returns the number in the first line of a file. s6 treats a file
// without a valid number as missing.
func (s *supervisorProcess) readNumber(fileName string) (uint64, bool) {
	numberFile, exists := s.process.dir.files[fileOf(s.process.kind, fileName)]
	if !exists {
		return 0, false
	}

	firstLine, _, _ := strings.Cut(string(numberFile.content), "\n")
	number, err := strconv.ParseUint(firstLine, 10, 32)

	return number, err == nil
}

// beginExit handles the signal that s6-svscan sends at -an: SIGTERM to the
// main supervisor, which stops its child, and SIGHUP to the log supervisor,
// whose child exits when the main service no longer writes to it.
func (f *Fake) beginExit(supervisor *supervisorProcess) {
	supervisor.exiting = true

	if supervisor.process.kind == s6.MainSupervisor {
		f.stopChild(supervisor)
		supervisor.writeStatus()
	}
}

func (f *Fake) startChild(supervisor *supervisorProcess) {
	_, usesLock := supervisor.readNumber("lock-fd")
	runScript := supervisor.process.dir.files[fileOf(supervisor.process.kind, s6.RunFile.String())]
	canStart := runScript != nil && runScript.executable

	if usesLock {
		canStart = supervisor.hasFile(serviceLockPath)
	}

	if !canStart {
		supervisor.startAt = f.now.Add(f.settings.LockRetryDelay)

		return
	}

	dir, kind := supervisor.process.dir, supervisor.process.kind
	child := f.newProcess(dir, kind, s6.RoleWaitingCopy, supervisor.process.pid)
	supervisor.child = child
	supervisor.stamp = f.now
	supervisor.writeStatus()

	if usesLock {
		child.waitsFor = dir.files[fileOf(kind, serviceLockPath)]

		return
	}

	f.runScript(child)
}

func (f *Fake) reapChild(supervisor *supervisorProcess) {
	f.freePIDs = append(f.freePIDs, supervisor.child.pid)
	exit := supervisor.child.exit
	exit.Time = wallTime(f.now)
	files := supervisor.files()

	supervisor.child = nil
	supervisor.stamp = f.now
	supervisor.startAt = f.now.Add(f.settings.RestartDelay)
	supervisor.killAt = time.Time{}

	if supervisor.process.kind == s6.MainSupervisor && f.finishExits125[supervisor.process.dir.name] {
		supervisor.wantUp = false
	}

	files.deathTally = append(files.deathTally, exit)
	files.deathTally = files.deathTally[max(0, len(files.deathTally)-maxDeathTally):]

	supervisor.writeStatus()
}

func (h *handle) ReadStatus(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) (s6.Status, error) {
	path, err := h.fake.supervisePath(name, kind, "status")
	if err != nil {
		return s6.Status{}, err
	}

	return readPath(ctx, h.fake, path, func() (s6.Status, error) {
		dir, exists := h.fake.serviceDirs[name.String()]
		if !exists || dir.supervise[kind].status == nil {
			return s6.Status{}, notExist(path)
		}

		if h.fake.files.unknownStatus[serviceKey{name: name.String(), kind: kind}] {
			return s6.Status{}, fmt.Errorf("read %s: %w", path, s6.ErrUnknownStatusSize)
		}

		status := *dir.supervise[kind].status
		h.rememberPID(status.PID, SourceStatus)

		return status, nil
	})
}

func (h *handle) ReadRecentExits(ctx context.Context, name s6.ServiceName) ([]s6.Exit, error) {
	path, err := h.fake.supervisePath(name, s6.MainSupervisor, "death_tally")
	if err != nil {
		return nil, err
	}

	return readPath(ctx, h.fake, path, func() ([]s6.Exit, error) {
		dir, exists := h.fake.serviceDirs[name.String()]
		if !exists {
			return nil, nil
		}

		return slices.Clone(dir.supervise[s6.MainSupervisor].deathTally), nil
	})
}

func (h *handle) IsSupervisorRunning(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) (bool, error) {
	path, err := h.fake.supervisePath(name, kind, "lock")
	if err != nil {
		return false, err
	}

	return readPath(ctx, h.fake, path, func() (bool, error) {
		dir, exists := h.fake.serviceDirs[name.String()]

		return exists && h.fake.supervisorOf(dir, kind) != nil, nil
	})
}

func (h *handle) SupervisorCount(ctx context.Context) (int, error) {
	return readPath(ctx, h.fake, h.fake.paths.ProcRoot, func() (int, error) {
		return len(h.fake.supervisors), nil
	})
}

func (f *Fake) supervisePath(name s6.ServiceName, kind s6.Supervisor, fileName string) (string, error) {
	return f.filePath(name, fileOf(kind, "supervise/"+fileName))
}

// fileOf returns the path of a file of the main or the log service, relative
// to the service directory.
func fileOf(kind s6.Supervisor, relativePath string) string {
	if kind == s6.LogSupervisor {
		return logDirPrefix + relativePath
	}

	return relativePath
}
