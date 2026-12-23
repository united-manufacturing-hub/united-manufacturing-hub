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
	"syscall"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

const firstPID = 101

const (
	sigkill = int(syscall.SIGKILL)
	sigterm = int(syscall.SIGTERM)
	// signalExitCode plus the signal is the exit code that s6-supervise writes
	// into death_tally for a process that a signal ended.
	signalExitCode = 128
	// exitCodeNotExecutable is the exit code of a program that is not
	// executable.
	exitCodeNotExecutable = 126
	// exitCodeNotFound is the exit code of a program that does not exist.
	exitCodeNotFound = 127
)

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
	// waitsFor is the service lock the process waits for, and holds the one it
	// has.
	waitsFor *file
	holds    *file
	// exitPending says that the process exits at exit.Time.
	exitPending bool
	exit        s6.Exit
	frozen      bool
	stuck       bool
	ignoresTerm bool
	// ended is set once the process has exited. Its PID stays taken until its
	// parent reaps it.
	ended bool
}

func (f *Fake) newProcess(dir *serviceDir, kind s6.Supervisor, role s6.ProcessRole, parentPID int) *process {
	created := &process{pid: f.takePID(), parentPID: parentPID, role: role, dir: dir, kind: kind}
	f.processes = append(f.processes, created)

	return created
}

func (f *Fake) takePID() int {
	if f.settings.ReusePIDs && len(f.freePIDs) > 0 {
		last := len(f.freePIDs) - 1
		pid := f.freePIDs[last]
		f.freePIDs = f.freePIDs[:last]

		return pid
	}

	pid := f.nextPID
	f.nextPID++

	return pid
}

// stepProcesses makes the next change that a process of a service makes now,
// and reports whether there was one.
func (f *Fake) stepProcesses() bool {
	for _, candidate := range f.processes {
		if f.stepProcess(candidate) {
			return true
		}
	}

	return false
}

func (f *Fake) stepProcess(candidate *process) bool {
	switch {
	case candidate.canExit() && !candidate.exit.Time.After(f.now):
		f.endProcess(candidate, candidate.exit)
	case candidate.waitsFor != nil && candidate.canRun() && f.lockHolder(candidate.waitsFor) == nil:
		candidate.holds = candidate.waitsFor
		candidate.waitsFor = nil
		f.runScript(candidate)
	case candidate.role == s6.RoleLog && !candidate.exitPending && !f.logPipeOpen(candidate.dir):
		f.scheduleExit(candidate, f.now, s6.Exit{})
	default:
		return false
	}

	return true
}

// canRun reports whether the process executes instructions.
func (p *process) canRun() bool {
	return !p.frozen && !p.stuck
}

// canExit reports whether the process exits once exit.Time has come. A frozen
// process still ends at a SIGKILL.
func (p *process) canExit() bool {
	return p.exitPending && (p.canRun() || !p.stuck && p.exit.Signal == sigkill)
}

// lockHolder returns the process that holds the lock on lockFile, or nil.
func (f *Fake) lockHolder(lockFile *file) *process {
	for _, candidate := range f.processes {
		if candidate.holds == lockFile {
			return candidate
		}
	}

	return nil
}

// runScript runs the run script of the service in started.
func (f *Fake) runScript(started *process) {
	script, scriptExists := started.dir.files[fileOf(started.kind, "run")]
	if !scriptExists {
		f.scheduleExit(started, f.now, s6.Exit{ExitCode: exitCodeNotFound})

		return
	}

	if !script.executable {
		f.scheduleExit(started, f.now, s6.Exit{ExitCode: exitCodeNotExecutable})

		return
	}

	_, downExists := started.dir.files["down"]
	if started.kind == s6.MainSupervisor && downExists {
		// the guard at the start of s6.RunScript's script
		f.scheduleExit(started, f.now, s6.Exit{})

		return
	}

	started.role = s6.RoleMain

	if started.kind == s6.LogSupervisor {
		started.role = s6.RoleLog
		// s6-log creates its directory
		f.ensureLogDir(started.dir.name)
	}

	f.recordProcess(ActionProcessStart, started)
}

// logPipeOpen reports whether something can still write to the log process of
// dir: s6-svscan while it has the main service in its table, the main
// supervisor, or a process it started.
func (f *Fake) logPipeOpen(dir *serviceDir) bool {
	for _, service := range f.svscan.services {
		if service.dir == dir && service.kind == s6.MainSupervisor {
			return true
		}
	}

	for _, candidate := range f.processes {
		if candidate.dir == dir && candidate.kind == s6.MainSupervisor {
			return true
		}
	}

	return false
}

func (f *Fake) scheduleExit(exiting *process, at time.Time, exit s6.Exit) {
	exit.Time = at
	exiting.exit = exit
	exiting.exitPending = true
}

// terminate sends SIGTERM.
func (f *Fake) terminate(target *process) {
	if target.ignoresTerm || target.exitPending {
		return
	}

	exitAt := f.now
	if target.role != s6.RoleWaitingCopy {
		exitAt = f.now.Add(f.settings.StopDelay)
	}

	f.scheduleExit(target, exitAt, s6.Exit{ExitCode: signalExitCode + sigterm, Signal: sigterm})
}

// kill sends SIGKILL.
func (f *Fake) kill(target *process) {
	f.scheduleExit(target, f.now, s6.Exit{ExitCode: signalExitCode + sigkill, Signal: sigkill})
}

func (f *Fake) endProcess(ended *process, exit s6.Exit) {
	ended.exit = exit
	f.recordProcess(ActionProcessExit, ended)

	ended.ended = true
	f.processes = slices.DeleteFunc(f.processes, func(other *process) bool { return other == ended })

	// s6-svscan reaps a supervisor and an orphan at once, a supervisor its
	// child in reapChild
	if ended.parentPID == svscanPID {
		f.freePIDs = append(f.freePIDs, ended.pid)
	}

	if ended.supervisor == nil {
		return
	}

	f.removeSupervisor(ended.supervisor)

	if child := ended.supervisor.child; child != nil && child.ended {
		f.freePIDs = append(f.freePIDs, child.pid)
	}

	for _, orphan := range f.processes {
		if orphan.parentPID == ended.pid {
			orphan.parentPID = svscanPID
		}
	}
}

func (f *Fake) recordProcess(kind ActionKind, changed *process) {
	action := Action{Kind: kind, Service: changed.dir.name, PID: changed.pid, Role: changed.role}
	if kind == ActionProcessExit {
		action.Exit = changed.exit
	} else if changed.supervisor == nil {
		action.LastCommand = f.lastCommands[serviceKey{name: changed.dir.name, kind: changed.kind}]
	}

	f.record(action)
}
