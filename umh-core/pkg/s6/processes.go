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

package s6

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// s6 takes its locks with fcntl(F_SETLK) (skalibs fd_lock.c), so F_GETLK
// names the holder's PID. F_GETLK never reports a lock of the calling process.
// https://github.com/skarnet/skalibs/blob/v2.14.3.0/src/libstddjb/fd_lock.c

var (
	supervisorLockFile = FileName{name: "lock"}
	serviceLockFile    = FileName{name: "service-lock"}
)

const supervisorProgram = "s6-supervise"

func (l *library) IsSupervisorRunning(ctx context.Context, name ServiceName, supervisor Supervisor) (bool, error) {
	holder, err := l.readLockHolder(ctx, name, supervisor, supervisorLockFile)
	if err != nil {
		return false, err
	}

	return holder != 0, nil
}

func (l *library) RunningProcessPID(ctx context.Context, name ServiceName, supervisor Supervisor) (int, error) {
	return l.readLockHolder(ctx, name, supervisor, serviceLockFile)
}

func (l *library) readLockHolder(ctx context.Context, name ServiceName, supervisor Supervisor, file FileName) (int, error) {
	path, err := l.filePath(name, superviseDir(supervisor), file)
	if err != nil {
		return 0, err
	}

	return limitedRead(ctx, l.limiter, path, func() (int, error) {
		return lockHolder(path)
	})
}

// lockHolder returns the PID that holds a write lock on path, or 0 when none
// does or the file is missing.
func lockHolder(path string) (int, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	defer func() { _ = file.Close() }()

	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0, Start: 0, Len: 0}
	if err := syscall.FcntlFlock(file.Fd(), syscall.F_GETLK, &lock); err != nil {
		return 0, err
	}

	if lock.Type == syscall.F_UNLCK {
		return 0, nil
	}

	return int(lock.Pid), nil
}

func (l *library) Processes(ctx context.Context, name ServiceName) ([]Process, error) {
	dirs, err := l.supervisorDirs(name)
	if err != nil {
		return nil, err
	}

	return limitedRead(ctx, l.limiter, filepath.Join(l.paths.ProcRoot, "*", name.String()), func() ([]Process, error) {
		return l.processesOf(name, dirs)
	})
}

func (l *library) SupervisorCount(ctx context.Context) (int, error) {
	return limitedRead(ctx, l.limiter, l.paths.ProcRoot, func() (int, error) {
		pids, err := listPIDs(l.paths.ProcRoot)
		if err != nil {
			return 0, err
		}

		count := 0

		for _, pid := range pids {
			if readProgram(l.paths.ProcRoot, pid) == supervisorProgram {
				count++
			}
		}

		return count, nil
	})
}

// supervisorDirs are the directories of a service's two supervisors. A
// process belongs to the service when it works in one of them.
type supervisorDirs struct {
	main string
	log  string
}

func (l *library) supervisorDirs(name ServiceName) (supervisorDirs, error) {
	main, err := l.supervisorDir(name, MainSupervisor)
	if err != nil {
		return supervisorDirs{}, err
	}

	log, err := l.supervisorDir(name, LogSupervisor)
	if err != nil {
		return supervisorDirs{}, err
	}

	return supervisorDirs{main: main, log: log}, nil
}

func (d supervisorDirs) contains(entry procEntry) bool {
	return entry.isIn(d.main) || entry.isIn(d.log)
}

func (l *library) serviceLockHolder(name ServiceName, supervisor Supervisor) (int, error) {
	path, err := l.filePath(name, superviseDir(supervisor), serviceLockFile)
	if err != nil {
		return 0, err
	}

	return lockHolder(path)
}

func (l *library) processesOf(name ServiceName, dirs supervisorDirs) ([]Process, error) {
	entries, err := readServiceProcEntries(l.paths.ProcRoot, dirs)
	if err != nil {
		return nil, err
	}

	mainHolder, err := l.serviceLockHolder(name, MainSupervisor)
	if err != nil {
		return nil, err
	}

	logHolder, err := l.serviceLockHolder(name, LogSupervisor)
	if err != nil {
		return nil, err
	}

	supervisorRoles := map[int]ProcessRole{}

	for _, entry := range entries {
		if !entry.isSupervisor() {
			continue
		}

		if entry.isIn(dirs.main) {
			supervisorRoles[entry.pid] = RoleSupervisor
		}

		if entry.isIn(dirs.log) {
			supervisorRoles[entry.pid] = RoleLogSupervisor
		}
	}

	var processes []Process

	for _, entry := range entries {
		_, childOfSupervisor := supervisorRoles[entry.parent]
		processes = append(processes, Process{
			PID:               entry.pid,
			Role:              processRole(entry, supervisorRoles, mainHolder, logHolder),
			HoldsServiceLock:  entry.pid == mainHolder || entry.pid == logHolder,
			ChildOfSupervisor: childOfSupervisor,
		})
	}

	return processes, nil
}

func processRole(entry procEntry, supervisorRoles map[int]ProcessRole, mainHolder int, logHolder int) ProcessRole {
	if role, isSupervisor := supervisorRoles[entry.pid]; isSupervisor {
		return role
	}

	if entry.pid == mainHolder {
		return RoleMain
	}

	if entry.pid == logHolder {
		return RoleLog
	}

	if _, childOfSupervisor := supervisorRoles[entry.parent]; childOfSupervisor {
		return RoleWaitingCopy
	}

	return RoleOther
}

// procEntry is what the library reads from /proc/<pid> of a process of the
// service. A field it could not read, because the process exited, stays empty.
type procEntry struct {
	pid    int
	parent int
	// cwd is the working directory; s6-supervise changes into its service
	// directory, so its cwd names the service.
	cwd     string
	program string
}

func (e procEntry) isSupervisor() bool {
	return e.program == supervisorProgram
}

// isIn reports whether the process works in directory. Linux appends
// " (deleted)" to the cwd link of a directory that was removed.
func (e procEntry) isIn(directory string) bool {
	return e.cwd == directory || e.cwd == directory+" (deleted)"
}

// readServiceProcEntries reads the processes that work in dirs. Of every
// other process it reads only cwd: reading a process's cmdline blocks while
// the process holds its memory lock, for example in a page fault on a hung
// disk, and a process outside the service must not block the service's read.
func readServiceProcEntries(procRoot string, dirs supervisorDirs) ([]procEntry, error) {
	pids, err := listPIDs(procRoot)
	if err != nil {
		return nil, err
	}

	var entries []procEntry

	for _, pid := range pids {
		entry := procEntry{pid: pid, cwd: readCwd(procRoot, pid)}
		if !dirs.contains(entry) {
			continue
		}

		entry.parent = readParent(procRoot, pid)
		entry.program = readProgram(procRoot, pid)
		entries = append(entries, entry)
	}

	return entries, nil
}

func listPIDs(procRoot string) ([]int, error) {
	directories, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, err
	}

	var pids []int

	for _, directory := range directories {
		pid, err := strconv.Atoi(directory.Name())
		if err != nil {
			continue
		}

		pids = append(pids, pid)
	}

	return pids, nil
}

func readCwd(procRoot string, pid int) string {
	cwd, _ := os.Readlink(filepath.Join(procRoot, strconv.Itoa(pid), "cwd"))

	return cwd
}

func readParent(procRoot string, pid int) int {
	stat, _ := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))

	return parentFromStat(string(stat))
}

// readProgram returns the process's comm, the base name of its program cut to
// 15 bytes. The kernel reads comm without the process's memory lock, unlike
// cmdline.
// https://man7.org/linux/man-pages/man5/proc_pid_comm.5.html
func readProgram(procRoot string, pid int) string {
	comm, _ := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "comm"))

	return strings.TrimSuffix(string(comm), "\n")
}

// parentFromStat returns the parent PID from /proc/<pid>/stat, the field
// after the state. The command name before it may itself hold ")" and spaces.
// https://man7.org/linux/man-pages/man5/proc_pid_stat.5.html
func parentFromStat(stat string) int {
	nameEnd := strings.LastIndexByte(stat, ')')
	if nameEnd < 0 {
		return 0
	}

	fields := strings.Fields(stat[nameEnd+1:])
	if len(fields) < 2 {
		return 0
	}

	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}

	return parent
}
