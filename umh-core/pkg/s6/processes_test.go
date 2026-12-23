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
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// holdLockEnvironment names the environment variable that turns the test
// binary into a process that holds a POSIX write lock on the file it names.
// F_GETLK never reports a lock of the calling process, so the holder has to be
// another process.
const holdLockEnvironment = "S6_TEST_HOLD_LOCK"

func TestHelperProcessHoldsLock(t *testing.T) {
	path := os.Getenv(holdLockEnvironment)
	if path == "" {
		t.Skip("runs only as the lock holder of the lock tests")
	}

	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0, Start: 0, Len: 0}
	if err := syscall.FcntlFlock(file.Fd(), syscall.F_SETLK, &lock); err != nil {
		t.Fatal(err)
	}

	fmt.Println("locked")
	time.Sleep(time.Minute)
}

// startLockHolder starts a process that holds a write lock on path, as s6
// holds supervise/lock and the main process holds supervise/service-lock.
func startLockHolder(path string) *exec.Cmd {
	holder := exec.Command(os.Args[0], "-test.run=^TestHelperProcessHoldsLock$")

	holder.Env = append(os.Environ(), holdLockEnvironment+"="+path)
	output, err := holder.StdoutPipe()
	Expect(err).NotTo(HaveOccurred())
	Expect(holder.Start()).To(Succeed())
	DeferCleanup(func() {
		_ = holder.Process.Kill()
		_ = holder.Wait()
	})

	line, err := bufio.NewReader(output).ReadString('\n')
	Expect(err).NotTo(HaveOccurred())
	Expect(line).To(Equal("locked\n"))

	return holder
}

type fakeProcess struct {
	pid       int
	parent    int
	cwd       string
	arguments []string
}

// writeFakeProc writes the files of /proc/<pid> that the library reads.
func writeFakeProc(paths Paths, process fakeProcess) {
	directory := filepath.Join(paths.ProcRoot, strconv.Itoa(process.pid))
	Expect(os.MkdirAll(directory, 0o755)).To(Succeed())

	commandLine := strings.Join(process.arguments, "\x00") + "\x00"

	stat := fmt.Sprintf("%d (%s) S %d 1 1 0 -1", process.pid, filepath.Base(process.arguments[0]), process.parent)

	// the kernel sets comm to the base name of the program, cut to 15 bytes
	comm := filepath.Base(process.arguments[0]) + "\n"

	Expect(os.WriteFile(filepath.Join(directory, "comm"), []byte(comm), 0o644)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(directory, "cmdline"), []byte(commandLine), 0o644)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(directory, "stat"), []byte(stat), 0o644)).To(Succeed())
	Expect(os.Symlink(process.cwd, filepath.Join(directory, "cwd"))).To(Succeed())
}

// writeStuckProc writes /proc/<pid> of an unrelated process whose cmdline and
// stat block every read, as the kernel's do while the process holds its mmap
// lock in a page fault on a hung disk.
func writeStuckProc(paths Paths, pid int) {
	directory := filepath.Join(paths.ProcRoot, strconv.Itoa(pid))
	Expect(os.MkdirAll(directory, 0o755)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(directory, "comm"), []byte("redpanda\n"), 0o644)).To(Succeed())
	Expect(os.Symlink("/", filepath.Join(directory, "cwd"))).To(Succeed())

	for _, file := range []string{"cmdline", "stat"} {
		fifo := filepath.Join(directory, file)
		Expect(syscall.Mkfifo(fifo, 0o644)).To(Succeed())
		DeferCleanup(releaseBlockedReader, fifo)
	}
}

// releaseBlockedReader opens fifo for writing, which lets a reader blocked in
// its open return.
func releaseBlockedReader(fifo string) {
	writer, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		_ = writer.Close()
	}
}

var _ = Describe("RunningProcessPID and IsSupervisorRunning", func() {
	ctx := context.Background()

	It("reports no holder and no running supervisor for lock files nobody holds", func() {
		library, paths := newTestLibrary()
		writeRaw(paths, testService, "supervise/lock", nil)
		writeRaw(paths, testService, "supervise/service-lock", nil)

		running, err := library.IsSupervisorRunning(ctx, testService, MainSupervisor)
		Expect(err).NotTo(HaveOccurred())
		Expect(running).To(BeFalse())

		holder, err := library.RunningProcessPID(ctx, testService, MainSupervisor)
		Expect(err).NotTo(HaveOccurred())
		Expect(holder).To(BeZero())
	})

	It("reports no holder for a missing lock file", func() {
		library, _ := newTestLibrary()

		holder, err := library.RunningProcessPID(ctx, testService, LogSupervisor)

		Expect(err).NotTo(HaveOccurred())
		Expect(holder).To(BeZero())
	})

	It("refuses a lock file that is a symbolic link with ErrNotRegularFile, as every read does", func() {
		library, paths := newTestLibrary()
		target := writeRaw(paths, otherService, "supervise/service-lock", nil)
		link := filepath.Join(paths.Repository, "benthos-a", "supervise", "service-lock")
		Expect(os.MkdirAll(filepath.Dir(link), 0o755)).To(Succeed())
		Expect(os.Symlink(target, link)).To(Succeed())

		_, err := library.RunningProcessPID(ctx, testService, MainSupervisor)

		Expect(err).To(MatchError(ErrNotRegularFile))
	})

	It("reports a running supervisor while a process holds supervise/lock", func() {
		library, paths := newTestLibrary()
		startLockHolder(writeRaw(paths, testService, "log/supervise/lock", nil))

		running, err := library.IsSupervisorRunning(ctx, testService, LogSupervisor)

		Expect(err).NotTo(HaveOccurred())
		Expect(running).To(BeTrue())
	})

	It("returns the PID of the process that holds supervise/service-lock", func() {
		library, paths := newTestLibrary()
		holder := startLockHolder(writeRaw(paths, testService, "supervise/service-lock", nil))

		pid, err := library.RunningProcessPID(ctx, testService, MainSupervisor)

		Expect(err).NotTo(HaveOccurred())
		Expect(pid).To(Equal(holder.Process.Pid))
	})
})

var _ = Describe("Processes", func() {
	ctx := context.Background()

	It("finds the service's supervisors and the processes in its service directory, each with its role", func() {
		library, paths := newTestLibrary()
		serviceDir := filepath.Join(paths.Repository, "benthos-a")
		logDir := filepath.Join(serviceDir, "log")
		mainProcess := startLockHolder(writeRaw(paths, testService, "supervise/service-lock", nil))
		mainPID := mainProcess.Process.Pid

		writeFakeProc(paths, fakeProcess{pid: 10, parent: 1, cwd: serviceDir, arguments: []string{"s6-supervise", "benthos-a"}})
		writeFakeProc(paths, fakeProcess{pid: 11, parent: 1, cwd: logDir, arguments: []string{"/command/s6-supervise", "benthos-a/log"}})
		writeFakeProc(paths, fakeProcess{pid: mainPID, parent: 10, cwd: serviceDir, arguments: []string{"benthos", "-c", "config/benthos.yaml"}})
		writeFakeProc(paths, fakeProcess{pid: 13, parent: 10, cwd: serviceDir, arguments: []string{"s6-setlock", "supervise/service-lock", "./run"}})
		writeFakeProc(paths, fakeProcess{pid: 14, parent: 1, cwd: logDir + " (deleted)", arguments: []string{"s6-log", "T", "/data/logs/benthos-a"}})
		writeFakeProc(paths, fakeProcess{pid: 20, parent: 1, cwd: filepath.Join(paths.Repository, "benthos-b"), arguments: []string{"s6-supervise", "benthos-b"}})
		writeFakeProc(paths, fakeProcess{pid: 21, parent: 1, cwd: "/", arguments: []string{"umh-core"}})
		writeFakeProc(paths, fakeProcess{pid: 22, parent: 20, cwd: serviceDir, arguments: []string{"benthos"}})

		processes, err := library.Processes(ctx, testService)

		Expect(err).NotTo(HaveOccurred())
		Expect(processes).To(ConsistOf(
			Process{PID: 10, Role: RoleSupervisor},
			Process{PID: 11, Role: RoleLogSupervisor},
			Process{PID: mainPID, Role: RoleMain, HoldsServiceLock: true, ChildOfSupervisor: true},
			Process{PID: 13, Role: RoleWaitingCopy, ChildOfSupervisor: true},
			Process{PID: 14, Role: RoleOther},
			Process{PID: 22, Role: RoleOther},
		))
	})

	It("reads cmdline and stat of no process outside the service", func() {
		library, paths := newTestLibrary()
		serviceDir := filepath.Join(paths.Repository, "benthos-a")
		writeFakeProc(paths, fakeProcess{pid: 10, parent: 1, cwd: serviceDir, arguments: []string{"s6-supervise", "benthos-a"}})
		writeStuckProc(paths, 30)

		processes, err := library.Processes(ctx, testService)

		Expect(err).NotTo(HaveOccurred())
		Expect(processes).To(ConsistOf(Process{PID: 10, Role: RoleSupervisor}))

		count, err := library.SupervisorCount(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(count).To(Equal(1))
	})

	It("counts every s6-supervise process", func() {
		library, paths := newTestLibrary()
		writeFakeProc(paths, fakeProcess{pid: 10, parent: 1, cwd: "/a", arguments: []string{"s6-supervise", "benthos-a"}})
		writeFakeProc(paths, fakeProcess{pid: 11, parent: 1, cwd: "/a/log", arguments: []string{"/command/s6-supervise", "benthos-a/log"}})
		writeFakeProc(paths, fakeProcess{pid: 12, parent: 10, cwd: "/a", arguments: []string{"benthos"}})

		count, err := library.SupervisorCount(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(count).To(Equal(2))
	})
})
