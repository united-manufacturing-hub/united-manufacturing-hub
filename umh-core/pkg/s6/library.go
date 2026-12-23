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
// only code that knows s6's programs and file formats.
//
// A caller checks every name with NewServiceName or NewFileName, takes its
// Opener from FSMv2's dependency map under OpenerKey, and calls Opener.For
// once with its own identity.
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

// OpenerKey is the key of the Opener in FSMv2's dependency map.
var OpenerKey = config.NewDependencyKey[Opener]("s6.opener")

// An Opener makes Library handles.
type Opener interface {
	// For returns a handle for the caller named identity: an s6 worker's child
	// name, or scandir, scandirworker or owner/benthos.
	For(identity string) Library
}

// A Library runs s6 commands and reads s6's files for one caller. Each method
// is one command or one read and holds no rule of its own.
//
// Every file read returns within the read limit, also when the disk hangs; a
// file read that does not returns ErrReadHung. The limit applies to each file
// read, so only ctx bounds a method that reads several files, such as
// LogLabels. A read or a command returns when ctx ends, with an error that
// matches ctx.Err(). A missing file or directory matches fs.ErrNotExist. A
// write or a deletion does not start once ctx has ended, and one that blocks
// in the kernel returns only when the kernel answers. Every method that takes
// a ServiceName fails with ErrNameZero when it is not valid.
type Library interface {
	// ReadStatus reads supervise/status of the main or the log supervisor.
	ReadStatus(ctx context.Context, name ServiceName, supervisor Supervisor) (Status, error)
	// ReadDeathTally reads the main process's recent exits, oldest first. A
	// service without exits has none.
	ReadDeathTally(ctx context.Context, name ServiceName) ([]Exit, error)
	// SupervisorRunning reports whether an s6-supervise holds supervise/lock.
	SupervisorRunning(ctx context.Context, name ServiceName, supervisor Supervisor) (bool, error)
	// LockHolder returns the PID that holds supervise/service-lock, or 0.
	LockHolder(ctx context.Context, name ServiceName, supervisor Supervisor) (int, error)
	ReadFile(ctx context.Context, name ServiceName, dir Dir, file FileName) ([]byte, error)
	ServiceDirExists(ctx context.Context, name ServiceName) (bool, error)
	// ReadLink reads the service's link in the scan directory.
	ReadLink(ctx context.Context, name ServiceName) (LinkState, error)
	// ReadLabel reads the label of the service directory.
	ReadLabel(ctx context.Context, name ServiceName) (string, error)
	// LogLabels returns the log label of every log directory, by directory
	// name; a missing or unreadable log label is empty. It fails when the
	// log directories cannot be listed, with ErrReadHung at the first read
	// that passes the read limit, and with ctx's error when ctx ends.
	LogLabels(ctx context.Context) (map[string]string, error)
	// ServiceDirs, Links and LogDirs list the entries of the service
	// repository, the scan directory and the log root, unchecked.
	ServiceDirs(ctx context.Context) ([]string, error)
	Links(ctx context.Context) ([]string, error)
	LogDirs(ctx context.Context) ([]string, error)
	// Processes returns the processes of the service: its supervisors and the
	// processes in its service directory.
	Processes(ctx context.Context, name ServiceName) ([]Process, error)
	// SupervisorCount counts every s6-supervise process.
	SupervisorCount(ctx context.Context) (int, error)

	WriteFile(ctx context.Context, name ServiceName, file ServiceFile) error
	// CreateIfMissing creates an empty file unless it exists. It never
	// replaces or truncates an existing file.
	CreateIfMissing(ctx context.Context, name ServiceName, dir Dir, file FileName) error
	WriteLabel(ctx context.Context, name ServiceName, label string) error
	// WriteLogLabel writes the log label into the service's log directory and
	// creates the directory when it does not exist.
	WriteLogLabel(ctx context.Context, name ServiceName, label string) error
	RemoveServiceDir(ctx context.Context, name ServiceName) error
	RemoveLogDir(ctx context.Context, name ServiceName) error
	// Link and Unlink add and delete the service's link in the scan
	// directory. requestedBy is the worker that asked the scan directory
	// controller for it.
	Link(ctx context.Context, requestedBy string, name ServiceName) error
	Unlink(ctx context.Context, requestedBy string, name ServiceName) error

	// Svc runs s6-svc with command on the main or the log supervisor.
	Svc(ctx context.Context, name ServiceName, supervisor Supervisor, command SvcCommand) error
	// SvscanCtl runs s6-svscanctl with command on the scan directory.
	SvscanCtl(ctx context.Context, command ScanCommand) error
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

// An SvcCommand is an option of s6-svc.
type SvcCommand string

// The s6-svc options the library sends.
const (
	SvcUp        SvcCommand = "-U"
	SvcDown      SvcCommand = "-D"
	SvcKillGroup SvcCommand = "-K"
)

// A ScanCommand is an option of s6-svscanctl.
type ScanCommand string

// The s6-svscanctl options the library sends.
const (
	ScanRescan      ScanCommand = "-a"
	ScanRescanPrune ScanCommand = "-an"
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
	// RoleWaitingCopy is a child of a supervisor that waits for the service
	// lock, which an earlier process still holds.
	RoleWaitingCopy ProcessRole = "waiting-copy"
	RoleOther       ProcessRole = "other"
)

// A Process is one process of a service.
type Process struct {
	PID               int
	Role              ProcessRole
	HoldsServiceLock  bool
	ChildOfSupervisor bool
}
