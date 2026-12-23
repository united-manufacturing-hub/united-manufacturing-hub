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

// These examples compile with the tests but do not run: they need s6.
// The order of the steps is s6's; when and whether to take them is the
// caller's rule (s6rules), not the library's.

// The process makes one LibraryProvider and puts it into FSMv2's dependency map; each
// worker looks it up and takes its own handle.
func ExampleNewLibraryProvider() {
	dependencies := map[string]any{}
	config.SetDependency(dependencies, s6.LibraryProviderKey, s6.NewLibraryProvider(s6.DefaultPaths()))

	libraryProvider, found := config.LookupDependency(dependencies, s6.LibraryProviderKey)
	if !found {
		return
	}

	library := libraryProvider.Library("owner/benthos")
	_ = library
}

// A new service: write its files with a down file, link it into the scan
// directory, let s6-svscan start its supervisors, then start it with
// s6-svc -U, which also removes the down file.
func Example_createAndStartService() {
	ctx := context.Background()
	paths := s6.DefaultPaths()
	library := s6.NewLibraryProvider(paths).Library("owner/benthos")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	runScript, err := s6.RunScript(s6.RunScriptConfig{
		Command:          []string{"/usr/local/bin/benthos", "-c", "config/benthos.yaml"},
		Environment:      map[string]string{"LOG_LEVEL": "info"},
		MemoryLimitBytes: 512 << 20,
	})
	if err != nil {
		return
	}

	logRunScript, err := paths.LogRunScript(name, 1<<20)
	if err != nil {
		return
	}

	benthosConfig, err := s6.NewFileName("benthos.yaml")
	if err != nil {
		return
	}

	files := []s6.ServiceFile{
		{Dir: s6.DirConfig, Name: benthosConfig, Content: []byte("input: {}\n")},
		{Dir: s6.DirLog, Name: s6.RunFile, Content: []byte(logRunScript), Executable: true},
		{Dir: s6.DirService, Name: s6.RunFile, Content: []byte(runScript), Executable: true},
	}

	// WriteFile creates the service directory and its subdirectories.
	for _, file := range files {
		if err := library.WriteFile(ctx, name, file); err != nil {
			return
		}
	}

	// the down file keeps the supervisor from starting benthos at the rescan
	if err := library.CreateIfMissing(ctx, name, s6.DirService, s6.DownFile); err != nil {
		return
	}

	// the labels name the config entry; s6rules defines their format
	if err := library.WriteConfigEntryName(ctx, name, "dataFlow/a"); err != nil {
		return
	}

	if err := library.WriteLogConfigEntryName(ctx, name, "dataFlow/a"); err != nil {
		return
	}

	if err := library.Link(ctx, "owner/benthos", name); err != nil {
		return
	}

	if err := library.Rescan(ctx); err != nil {
		return
	}

	supervisorStarted := func() (bool, error) {
		return library.IsSupervisorRunning(ctx, name, s6.MainSupervisor)
	}
	if err := waitUntil(ctx, supervisorStarted); err != nil {
		return
	}

	_ = library.Start(ctx, name, s6.MainSupervisor)
}

// What a caller reads to describe a service. A hung disk is a fact to show,
// not an error to retry at once: the path gets no new read until the stuck
// one returns.
func Example_readServiceState() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("owner/benthos")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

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

	// how often it ended recently is the caller's crash-loop rule
	exits, err := library.ReadRecentExits(ctx, name)
	if err != nil {
		return
	}

	for _, exit := range exits {
		fmt.Println(exit.Time, "exit code", exit.ExitCode, "signal", exit.Signal)
	}
}

// Stop a service and remove it. Its log directory under LogRoot stays until
// RemoveLogs.
func Example_stopAndRemoveService() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("owner/benthos")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

	// s6-svc -D stops the process and creates the down file
	if err := library.Stop(ctx, name, s6.MainSupervisor); err != nil {
		return
	}

	processStopped := func() (bool, error) {
		status, err := library.ReadStatus(ctx, name, s6.MainSupervisor)

		return status.PID == 0, err
	}
	if err := waitUntil(ctx, processStopped); err != nil {
		return
	}

	// a missing link counts as removed
	if err := library.Unlink(ctx, "owner/benthos", name); err != nil {
		return
	}

	// the prune makes s6-svscan stop the supervisors of unlinked services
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

	_ = library.RemoveServiceDir(ctx, name)
}

// Kill what is left of a service whose directory was removed while its
// processes ran. Processes still finds them: Linux marks their working
// directory " (deleted)". Supervisors go first, so none restarts a process.
func Example_killLeftoverProcesses() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("scandirworker")

	name, err := s6.NewServiceName("benthos-a")
	if err != nil {
		return
	}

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

	// Kill checks again that each PID still belongs to the service
	for _, process := range processes {
		if !isSupervisor(process) {
			_ = library.Kill(ctx, name, process.PID)
		}
	}
}

// Find log directories whose service directory is gone. A log directory has
// its service's name, so the two listings compare by name.
func Example_findLogsWithoutService() {
	ctx := context.Background()
	library := s6.NewLibraryProvider(s6.DefaultPaths()).Library("scandirworker")

	serviceDirs, err := library.ServiceDirs(ctx)
	if err != nil {
		return
	}

	hasService := map[string]bool{}
	for _, serviceDir := range serviceDirs {
		hasService[serviceDir] = true
	}

	// an empty label is missing or unreadable; a caller keeps such a directory
	logLabels, err := library.LogConfigEntryNames(ctx)
	if err != nil {
		return
	}

	for logDir, label := range logLabels {
		if !hasService[logDir] && label != "" {
			fmt.Println(logDir, "belongs to", label, "and has no service directory")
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
