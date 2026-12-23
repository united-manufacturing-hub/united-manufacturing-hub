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

// Package s6 runs s6's commands and reads its files for umh-core. It is the
// only code that knows s6's programs and file formats. Package s6rules defines
// the format of a config entry name, the text that says which config.yaml entry
// a service belongs to.
//
// A caller checks every name with NewServiceName or NewFileName, looks up the
// LibraryProvider in FSMv2's dependency map with config.LookupDependency and
// LibraryProviderKey, and calls its Library method once. The examples show
// each task in the order s6 needs its steps.
package s6

import (
	"context"
	"errors"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
)

// ErrReadHung is the error of a read that did not return within the read limit.
var ErrReadHung = errors.New("s6 read did not return within the read limit")

// ErrPID is the error of Kill given a PID below 2.
var ErrPID = errors.New("pid is below 2")

// ErrNotRegularFile is the error of a read of a file that is not a regular
// file, such as a FIFO or a symbolic link.
var ErrNotRegularFile = errors.New("not a regular file")

// ErrLogFileSize is the error of LogRunScript for a file size that s6-log
// cannot read.
var ErrLogFileSize = errors.New("log file size is below 0 or above 268435455, which s6-log cannot read")

// LibraryProviderKey is the key of the LibraryProvider in FSMv2's dependency
// map.
var LibraryProviderKey = config.NewDependencyKey[LibraryProvider]("s6.libraryProvider")

// A LibraryProvider gives each caller its own Library handle.
type LibraryProvider interface {
	// Library returns a handle for the caller named identity: an s6 worker's
	// child name, or scandir, scandirworker or owner/benthos. The fake library
	// records each call with it; the real library ignores it.
	Library(identity string) Library
}

// A Library runs s6 commands and reads s6's files for one caller. Each method
// is one command or one read. The caller decides which command to send and
// when, what a status means, and the format of a config entry name.
//
// Every read returns within the read limit, also when the disk hangs, and
// fails with ErrReadHung after it. Each method reads under one limit, except
// LogConfigEntryNames, which reads each config entry name under its own; ctx
// bounds its whole call. A read or a command returns when ctx ends, with an
// error that matches ctx.Err(). ReadFile, ReadConfigEntryName and ReadStatus
// fail with an error matching fs.ErrNotExist for a missing file; the other
// reads return their zero value for a missing file or directory, and only
// /proc must exist. A write or a deletion does not start once ctx has ended,
// and one that blocks in the kernel returns only when the kernel answers.
// Every method that takes a ServiceName fails with ErrNameZero when it is not
// valid, before anything else.
type Library interface {
	// ReadStatus reads supervise/status of the main or the log supervisor.
	// s6-supervise writes the file, so it is missing until a supervisor has
	// run, and it keeps the last state after the supervisor stops.
	ReadStatus(ctx context.Context, name ServiceName, supervisor Supervisor) (Status, error)
	// ReadRecentExits reads the main process's recent exits, oldest first,
	// from supervise/death_tally; s6 keeps the last 100. A service without
	// exits has none.
	ReadRecentExits(ctx context.Context, name ServiceName) ([]Exit, error)
	// IsSupervisorRunning reports whether an s6-supervise holds supervise/lock;
	// false when the file is missing.
	IsSupervisorRunning(ctx context.Context, name ServiceName, supervisor Supervisor) (bool, error)
	// RunningProcessPID returns the PID of the process the supervisor runs, the
	// main process or s6-log, or 0 when none runs. It is the holder of
	// supervise/service-lock, which the process keeps after its supervisor
	// was killed, so unlike Status.PID it stays correct without a supervisor.
	RunningProcessPID(ctx context.Context, name ServiceName, supervisor Supervisor) (int, error)
	// ReadFile reads a regular file of the service directory; any other kind
	// of file, a symbolic link included, fails with ErrNotRegularFile.
	ReadFile(ctx context.Context, name ServiceName, dir Dir, file FileName) ([]byte, error)
	ServiceDirExists(ctx context.Context, name ServiceName) (bool, error)
	// ReadLink reads the service's link in the scan directory.
	ReadLink(ctx context.Context, name ServiceName) (LinkState, error)
	// ReadConfigEntryName reads the service's config entry name: the name of
	// the config.yaml entry the service belongs to, such as dataFlow/mixer. It
	// is in the service directory's data/config-entry-name file.
	ReadConfigEntryName(ctx context.Context, name ServiceName) (string, error)
	// LogConfigEntryNames returns the config entry name of every log
	// directory, by directory name, from its config-entry-name file; a
	// missing or unreadable one is empty. A log directory outlives its
	// service directory, so the name tells which config entry it belonged
	// to. It fails when the log directories cannot be listed, with
	// ErrReadHung at the first read that passes the read limit, and with
	// ctx's error when ctx ends.
	LogConfigEntryNames(ctx context.Context) (map[string]string, error)
	// ServiceDirs, Links and LogDirs list the entries of the service
	// repository, the scan directory and the log root, unchecked and sorted;
	// none for a missing directory. A log directory has its service's name.
	ServiceDirs(ctx context.Context) ([]string, error)
	Links(ctx context.Context) ([]string, error)
	LogDirs(ctx context.Context) ([]string, error)
	// Processes returns the processes of the service: every process whose
	// working directory is the service directory or its log subdirectory, the
	// supervisors included. It still finds them after the directory was
	// removed. Of other processes it reads only the working directory.
	Processes(ctx context.Context, name ServiceName) ([]Process, error)
	// SupervisorCount counts every s6-supervise process.
	SupervisorCount(ctx context.Context) (int, error)

	// WriteFile replaces the file through a temporary file and flushes it to
	// disk, and creates the service directory and the file's subdirectory
	// when they do not exist.
	WriteFile(ctx context.Context, name ServiceName, file ServiceFile) error
	// CreateIfMissing creates an empty file unless it exists. It never
	// replaces or truncates an existing file.
	CreateIfMissing(ctx context.Context, name ServiceName, dir Dir, file FileName) error
	// WriteConfigEntryName writes the service's config entry name into the
	// service directory's data/config-entry-name file. Package s6rules builds
	// it.
	WriteConfigEntryName(ctx context.Context, name ServiceName, configEntryName string) error
	// WriteLogConfigEntryName writes the service's config entry name into the
	// config-entry-name file of its log directory and creates the directory
	// when it does not exist.
	WriteLogConfigEntryName(ctx context.Context, name ServiceName, configEntryName string) error
	// LogRunScript returns the run script of the service's log supervisor:
	// s6-log writes into the same log directory that WriteLogConfigEntryName,
	// RemoveLogs and LogConfigEntryNames use, keeps 20 rotated files and
	// rotates at maxFileSizeBytes, or at s6-log's default when it is 0;
	// s6-log raises a size below 4096 to 4096. It fails with ErrLogFileSize
	// for a size below 0 or above 268435455. It writes nothing; WriteFile
	// writes the script.
	LogRunScript(name ServiceName, maxFileSizeBytes int64) (string, error)
	// RemoveServiceDir removes the service directory and RemoveLogs the
	// service's log directory, each with its files.
	// A missing directory counts as removed. The log directory is apart from
	// the service directory, so the logs stay after RemoveServiceDir.
	RemoveServiceDir(ctx context.Context, name ServiceName) error
	RemoveLogs(ctx context.Context, name ServiceName) error
	// Link and Unlink add and delete the service's link in the scan
	// directory; a missing link counts as unlinked. requestedBy is the worker
	// that asked the scan directory controller for it; the fake library
	// records it and the real library ignores it.
	Link(ctx context.Context, requestedBy string, name ServiceName) error
	Unlink(ctx context.Context, requestedBy string, name ServiceName) error

	// Start starts the process of the main or the log supervisor and keeps
	// restarting it when it exits (s6-svc -U). It removes DownFile.
	Start(ctx context.Context, name ServiceName, supervisor Supervisor) error
	// Stop stops the process with its down signal, SIGTERM by default, and
	// keeps it stopped (s6-svc -D). It creates DownFile.
	Stop(ctx context.Context, name ServiceName, supervisor Supervisor) error
	// KillProcessGroup sends SIGKILL to the process group of the process
	// (s6-svc -K).
	KillProcessGroup(ctx context.Context, name ServiceName, supervisor Supervisor) error
	// Rescan makes s6-svscan scan the scan directory now and start the
	// supervisors of new links (s6-svscanctl -a).
	Rescan(ctx context.Context) error
	// RescanAndPrune also stops the supervisors whose link is gone
	// (s6-svscanctl -an).
	RescanAndPrune(ctx context.Context) error
	// Kill sends SIGKILL to pid, a process of the service. Right before the
	// signal it checks that pid is still a process of the service, as
	// Processes counts one; a process that has exited, or whose PID now
	// belongs to another process, counts as killed. It fails with ErrPID for
	// a pid below 2: kill(2) reads 0 as the caller's process group and -1 as
	// every process, and PID 1 is s6-svscan.
	Kill(ctx context.Context, name ServiceName, pid int) error
}

// A Supervisor is one of the two s6-supervise processes of a service.
type Supervisor uint8

// The supervisors of a service.
const (
	MainSupervisor Supervisor = iota
	LogSupervisor
)

// A ServiceFile is one file that WriteFile writes into a service directory.
type ServiceFile struct {
	Dir        Dir
	Name       FileName
	Content    []byte
	Executable bool
}

// LinkState describes a service's link in the scan directory.
type LinkState struct {
	Exists       bool
	TargetExists bool
}

// A ProcessRole says what a process of a service is.
type ProcessRole string

// The roles of a service's processes.
const (
	RoleSupervisor    ProcessRole = "supervisor"
	RoleLogSupervisor ProcessRole = "log-supervisor"
	RoleMain          ProcessRole = "main"
	RoleLog           ProcessRole = "log"
	// RoleWaitingCopy is a child of a supervisor that holds no service lock:
	// a copy that waits for the lock an earlier process holds, or, once the
	// service directory and its lock file are gone, the main process itself.
	RoleWaitingCopy ProcessRole = "waiting-copy"
	// RoleOther is any other process in the service's directories, such as a
	// process whose supervisor died.
	RoleOther ProcessRole = "other"
)

// A Process is one process of a service.
type Process struct {
	PID               int
	Role              ProcessRole
	HoldsServiceLock  bool
	ChildOfSupervisor bool
}
