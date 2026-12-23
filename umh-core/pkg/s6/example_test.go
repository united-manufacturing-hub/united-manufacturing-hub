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

package s6_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// These examples compile with the tests but do not run, because they need a
// running s6. They show the order in which s6 needs the steps. When and
// whether a caller takes a step (crash loop, stuck stop, cleanup) is a rule
// of the caller, not of this library.
//
// Every example takes a context.Context first. A read returns within the read
// limit of 500 ms or fails with s6.ErrReadHung; a call returns when ctx ends,
// with an error that matches ctx.Err().

// ExampleNewLibraryProvider shows how a worker gets its Library. umh-core makes
// one LibraryProvider at startup and puts it into FSMv2's dependency map. FSMv2
// creates the workers, so each worker looks the provider up there and asks it
// for its own handle, passing its own name. The real library ignores that
// name; the fake library in the tests records every call with it, so a test
// can check which worker did what.
func ExampleNewLibraryProvider() {
	// at startup, once
	dependencies := map[string]any{}
	config.SetDependency(dependencies, s6.LibraryProviderKey, s6.NewLibraryProvider(s6.DefaultPaths()))

	// in each worker, once, when FSMv2 creates it
	provider, found := config.LookupDependency(dependencies, s6.LibraryProviderKey)
	if !found {
		return
	}

	// an s6 worker passes its child name; the owner, the scan directory
	// controller and the scan directory worker pass a fixed role name
	library := provider.Library("owner/benthos")
	_ = library
}

// Example_createAndStartService creates a service and starts it. The order
// matters: everything is written before the link exists, and the down file
// keeps s6 from starting the process on its own, so the process starts only
// at the explicit Start.
func Example_createAndStartService() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("owner/benthos")

	// every name is checked once, at the boundary; the library takes only
	// checked names, so a name like "../x" never reaches a path
	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	// RunScript and LogRunScript only build the script text; WriteFile below
	// writes it. The main script exits at once while a down file exists.
	runScript, err := s6.RunScript(s6.RunScriptConfig{
		Command:          []string{"/usr/local/bin/benthos", "-c", "config/benthos.yaml"},
		Environment:      map[string]string{"LOG_LEVEL": "info"},
		MemoryLimitBytes: 512 << 20,
	})
	if err != nil {
		return
	}

	// s6-log writes into /data/logs/benthos-a and rotates at 1 MiB
	logRunScript, err := library.LogRunScript(name, 1<<20)
	if err != nil {
		return
	}

	benthosConfig, err := s6.NewFileName("benthos.yaml")
	if err != nil {
		return
	}

	// a ServiceFile says in which subdirectory of the service directory a
	// file goes: DirService is the service directory itself, DirLog its log/
	// subdirectory, DirConfig its config/ subdirectory
	files := []s6.ServiceFile{
		{Dir: s6.DirConfig, Name: benthosConfig, Content: []byte("input: {}\n")},
		{Dir: s6.DirLog, Name: s6.RunFile, Content: []byte(logRunScript), Executable: true},
		{Dir: s6.DirService, Name: s6.RunFile, Content: []byte(runScript), Executable: true},
	}

	// WriteFile replaces each file through a temporary file, flushes it to
	// disk, and creates the service directory and its subdirectories
	for _, file := range files {
		if err := library.WriteFile(ctx, name, file); err != nil {
			return
		}
	}

	// the down file keeps the supervisor from starting benthos when the
	// rescan below starts the supervisor
	if err := library.CreateIfMissing(ctx, name, s6.DirService, s6.DownFile); err != nil {
		return
	}

	// both copies name the config.yaml entry the service belongs to. The log
	// directory gets its own copy because it stays after the service
	// directory is removed. These names become WriteConfigEntryName and
	// WriteLogConfigEntryName (D-2026-12-23-3).
	if err := library.WriteConfigEntryName(ctx, name, "dataFlow/a"); err != nil {
		return
	}

	if err := library.WriteLogConfigEntryName(ctx, name, "dataFlow/a"); err != nil {
		return
	}

	// the link in /run/service makes the service visible to s6-svscan; the
	// first argument is the worker that asked for it, for the fake's record
	if err := library.Link(ctx, "owner/benthos", name); err != nil {
		return
	}

	// Rescan makes s6-svscan look at /run/service now instead of at its next
	// scan; it starts one supervisor for the service and one for its log
	if err := library.Rescan(ctx); err != nil {
		return
	}

	// a command to a supervisor that does not run yet fails, so wait for it
	supervisorStarted := func() (bool, error) {
		return library.IsSupervisorRunning(ctx, name, s6.MainSupervisor)
	}
	if err := waitUntil(ctx, supervisorStarted); err != nil {
		return
	}

	// Start removes the down file and starts benthos; s6 restarts it from
	// now on whenever it exits, until Stop
	_ = library.Start(ctx, name, s6.MainSupervisor)
}

// Example_readServiceState reads what a caller needs to describe a service.
// Each error is a fact to show: a hung disk is not retried at once, because
// the library refuses a new read of that path until the stuck one returns.
func Example_readServiceState() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("owner/benthos")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	// the status file is written by the supervisor
	status, err := library.ReadStatus(ctx, name, s6.MainSupervisor)

	switch {
	case errors.Is(err, s6.ErrReadHung):
		fmt.Println("not readable")
	case errors.Is(err, fs.ErrNotExist):
		fmt.Println("no supervisor has run yet")
	case err != nil:
		fmt.Println("read failed:", err)
	case status.PID != 0:
		fmt.Println("running since", status.Stamp)
	case status.WantUp:
		// also during s6's one-second pause before each restart
		fmt.Println("down, s6 restarts it")
	default:
		fmt.Println("stopped")
	}

	// status.PID is what the supervisor last wrote, so it is stale once the
	// supervisor was killed. RunningProcessPID asks the kernel which process
	// holds the service lock, and stays correct without a supervisor.
	pid, err := library.RunningProcessPID(ctx, name, s6.MainSupervisor)
	if err != nil {
		return
	}

	if pid != 0 && pid != status.PID {
		fmt.Println("process", pid, "runs without its supervisor's record")
	}

	// the last exits of the main process, oldest first; how many make a crash
	// loop is the caller's rule
	exits, err := library.ReadRecentExits(ctx, name)
	if err != nil {
		return
	}

	for _, exit := range exits {
		fmt.Println(exit.Time, "exit code", exit.ExitCode, "signal", exit.Signal)
	}
}

// Example_stopAndRemoveService stops a service and removes it. The process
// stops first, then the link, then the supervisors, then the directory. The
// logs stay until RemoveLogs, because they belong to the flow, not to the
// service directory.
func Example_stopAndRemoveService() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("owner/benthos")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	// Stop sends SIGTERM and creates the down file, so neither s6 nor a
	// restarted supervisor starts the process again
	if err := library.Stop(ctx, name, s6.MainSupervisor); err != nil {
		return
	}

	// the stop has ended once no process holds the service lock
	processStopped := func() (bool, error) {
		pid, err := library.RunningProcessPID(ctx, name, s6.MainSupervisor)

		return pid == 0, err
	}
	if err := waitUntil(ctx, processStopped); err != nil {
		return
	}

	// a missing link counts as removed, so the call can be repeated
	if err := library.Unlink(ctx, "owner/benthos", name); err != nil {
		return
	}

	// RescanAndPrune also stops the supervisors whose link is gone
	if err := library.RescanAndPrune(ctx); err != nil {
		return
	}

	supervisorsGone := func() (bool, error) {
		mainRunning, err := library.IsSupervisorRunning(ctx, name, s6.MainSupervisor)
		if err != nil {
			return false, err
		}

		logRunning, err := library.IsSupervisorRunning(ctx, name, s6.LogSupervisor)

		return !mainRunning && !logRunning, err
	}
	if err := waitUntil(ctx, supervisorsGone); err != nil {
		return
	}

	// a missing directory counts as removed too
	_ = library.RemoveServiceDir(ctx, name)
}

// Example_killLeftoverProcesses kills what is left of a service whose
// directory was removed while its processes ran, for example by a crash in
// the middle of a removal. Processes still finds them, because Linux marks
// their working directory " (deleted)". Supervisors go first, so none of them
// restarts a process that was just killed.
func Example_killLeftoverProcesses() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("scandirworker")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	// every process whose working directory is the service directory or its
	// log subdirectory, with its role: supervisor, log supervisor, main, log,
	// waiting copy or other
	processes, err := library.Processes(ctx, name)
	if err != nil {
		return
	}

	isSupervisor := func(process s6.Process) bool {
		return process.Role == s6.RoleSupervisor || process.Role == s6.RoleLogSupervisor
	}

	for _, process := range processes {
		if isSupervisor(process) {
			_ = library.Kill(ctx, name, process.PID)
		}
	}

	// Kill checks again right before the signal that each PID still belongs
	// to the service, so a PID that the kernel gave to another process in the
	// meantime is left alone
	for _, process := range processes {
		if !isSupervisor(process) {
			_ = library.Kill(ctx, name, process.PID)
		}
	}
}

// Example_findLogsWithoutService finds log directories whose service
// directory is gone, as the startup cleanup does after umh-core was down while
// flows were deleted. A log directory has its service's name, so the two
// listings compare by name.
func Example_findLogsWithoutService() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("scandirworker")

	// directory names, unchecked: a listing may hold names that
	// NewServiceName refuses, which a caller skips
	serviceDirs, err := library.ServiceDirs(ctx)
	if err != nil {
		return
	}

	hasService := map[string]bool{}
	for _, serviceDir := range serviceDirs {
		hasService[serviceDir] = true
	}

	// the label that WriteLogConfigEntryName wrote, by log directory name; an
	// empty one is missing or unreadable, and a caller keeps such a directory
	logEntries, err := library.LogConfigEntryNames(ctx)
	if err != nil {
		return
	}

	for logDir, entry := range logEntries {
		if !hasService[logDir] && entry != "" {
			fmt.Println(logDir, "belonged to", entry, "and has no service directory")
		}
	}
}

// waitUntil calls done every 100 ms until it reports true, fails, or ctx ends.
func waitUntil(ctx context.Context, done func() (bool, error)) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		finished, err := done()
		if err != nil {
			return err
		}

		if finished {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
