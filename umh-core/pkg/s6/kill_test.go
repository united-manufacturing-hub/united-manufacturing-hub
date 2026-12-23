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
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type sentSignal struct {
	pid    int
	signal syscall.Signal
}

// recordSignals replaces the library's kill(2) with one that records each
// signal and sends none.
func recordSignals(library *library) *[]sentSignal {
	sent := &[]sentSignal{}
	library.signal = func(pid int, signal syscall.Signal) error {
		*sent = append(*sent, sentSignal{pid: pid, signal: signal})

		return nil
	}

	return sent
}

// writeProcessWithCwd writes /proc/<pid> of a process whose working directory
// is cwd.
func writeProcessWithCwd(paths Paths, pid int, cwd string) {
	writeFakeProc(paths, fakeProcess{pid: pid, parent: 1, cwd: cwd, arguments: []string{"benthos"}})
}

var _ = Describe("Kill", func() {
	ctx := context.Background()

	It("kills a running process with SIGKILL", func() {
		library, paths := newTestLibrary()
		process := startLockHolder(writeRaw(paths, testService, "supervise/service-lock", nil))
		writeProcessWithCwd(paths, process.Process.Pid, filepath.Join(paths.Repository, "benthos-a"))

		Expect(library.Kill(ctx, testService, process.Process.Pid)).To(Succeed())

		err := process.Wait()

		var exitErr *exec.ExitError
		Expect(err).To(BeAssignableToTypeOf(exitErr))
		Expect(process.ProcessState.Sys().(syscall.WaitStatus).Signal()).To(Equal(syscall.SIGKILL))
	})

	It("counts a process that has already exited as killed", func() {
		library, _ := newTestLibrary()
		exited := exec.Command("true")
		Expect(exited.Run()).To(Succeed())

		Expect(library.Kill(ctx, testService, exited.Process.Pid)).To(Succeed())
	})

	It("returns every other error of the kill", func() {
		library, paths := newTestLibrary()
		writeProcessWithCwd(paths, 4242, filepath.Join(paths.Repository, "benthos-a"))

		library.signal = func(int, syscall.Signal) error { return syscall.EPERM }

		Expect(library.Kill(ctx, testService, 4242)).To(MatchError(syscall.EPERM))
	})

	DescribeTable("sends SIGKILL to a process whose working directory is in the service",
		func(serviceRelativeCwd string) {
			library, paths := newTestLibrary()
			sent := recordSignals(library)

			writeProcessWithCwd(paths, 4242, filepath.Join(paths.Repository, serviceRelativeCwd))

			Expect(library.Kill(ctx, testService, 4242)).To(Succeed())
			Expect(*sent).To(Equal([]sentSignal{{pid: 4242, signal: syscall.SIGKILL}}))
		},
		Entry("the service directory", "benthos-a"),
		Entry("the log subdirectory", "benthos-a/log"),
		Entry("the removed service directory", "benthos-a (deleted)"),
	)

	DescribeTable("counts a PID that is no longer a process of the service as killed and sends no signal",
		func(cwd func(paths Paths) string) {
			library, paths := newTestLibrary()
			sent := recordSignals(library)

			writeProcessWithCwd(paths, 4242, cwd(paths))

			Expect(library.Kill(ctx, testService, 4242)).To(Succeed())
			Expect(*sent).To(BeEmpty())
		},
		Entry("a process of another service", func(paths Paths) string { return filepath.Join(paths.Repository, "benthos-b") }),
		Entry("a process outside the repository", func(Paths) string { return "/" }),
		Entry("a service whose name starts with the service's name", func(paths Paths) string {
			return filepath.Join(paths.Repository, "benthos-ab")
		}),
	)

	It("counts a PID whose working directory it may not read as no process of the service", func() {
		if os.Geteuid() == 0 {
			Skip("root reads every directory")
		}

		library, paths := newTestLibrary()
		sent := recordSignals(library)

		writeProcessWithCwd(paths, 4242, filepath.Join(paths.Repository, "benthos-a"))
		processDir := filepath.Join(paths.ProcRoot, "4242")
		Expect(os.Chmod(processDir, 0)).To(Succeed())
		DeferCleanup(os.Chmod, processDir, os.FileMode(0o755))

		Expect(library.Kill(ctx, testService, 4242)).To(Succeed())
		Expect(*sent).To(BeEmpty())
	})

	It("fails with ErrReadHung and sends no signal when the process's working directory cannot be read in time", func() {
		library, paths := newTestLibrary()
		sent := recordSignals(library)

		writeProcessWithCwd(paths, 4242, filepath.Join(paths.Repository, "benthos-a"))
		library.limiter.blockedReads[filepath.Join(paths.ProcRoot, "4242", "cwd")] = 1

		Expect(library.Kill(ctx, testService, 4242)).To(MatchError(ErrReadHung))
		Expect(*sent).To(BeEmpty())
	})

	DescribeTable("refuses a PID below 2 with ErrPID and sends no signal",
		func(pid int) {
			library, _ := newTestLibrary()
			sent := recordSignals(library)

			Expect(library.Kill(ctx, testService, pid)).To(MatchError(ErrPID))
			Expect(*sent).To(BeEmpty())
		},
		Entry("s6-svscan", 1),
		Entry("the caller's process group", 0),
		Entry("every process", -1),
	)
})
