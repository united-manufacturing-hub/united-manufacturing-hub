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

package s6test_test

import (
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

// roles returns the role of each process of the service, by PID.
func roles(library s6.Library, name s6.ServiceName) map[int]s6.ProcessRole {
	GinkgoHelper()

	processes, err := library.Processes(ctx, name)
	Expect(err).NotTo(HaveOccurred())

	byPID := map[int]s6.ProcessRole{}
	for _, process := range processes {
		byPID[process.PID] = process.Role
	}

	return byPID
}

func runningPID(library s6.Library, name s6.ServiceName) int {
	GinkgoHelper()

	pid, err := library.RunningProcessPID(ctx, name, s6.MainSupervisor)
	Expect(err).NotTo(HaveOccurred())

	return pid
}

var _ = Describe("Processes", func() {
	itInBubble("lists the supervisors and the processes that hold the service locks", func() {
		_, library := newRunningService(s6test.Settings{})

		Expect(library.Processes(ctx, serviceA)).To(ConsistOf(
			s6.Process{PID: 101, Role: s6.RoleSupervisor},
			s6.Process{PID: 102, Role: s6.RoleLogSupervisor},
			s6.Process{PID: 103, Role: s6.RoleMain, HoldsServiceLock: true, ChildOfSupervisor: true},
			s6.Process{PID: 104, Role: s6.RoleLog, HoldsServiceLock: true, ChildOfSupervisor: true},
		))
		Expect(runningPID(library, serviceA)).To(Equal(103))
		Expect(library.RunningProcessPID(ctx, serviceA, s6.LogSupervisor)).To(Equal(104))
		Expect(library.Processes(ctx, serviceB)).To(BeEmpty())
		Expect(runningPID(library, serviceB)).To(BeZero())
	})

	itInBubble("shows an orphaned main process and the copy that waits for its lock", func() {
		fake, library := newRunningService(s6test.Settings{})
		orphanPID := runningPID(library, serviceA)
		fake.KillProcess(serviceA, s6.RoleSupervisor)
		time.Sleep(time.Second)

		Expect(library.Processes(ctx, serviceA)).To(ContainElements(
			s6.Process{PID: orphanPID, Role: s6.RoleMain, HoldsServiceLock: true},
			s6.Process{PID: readStatus(library, serviceA).PID, Role: s6.RoleWaitingCopy, ChildOfSupervisor: true},
		))
	})

	itInBubble("keeps listing the processes of a deleted service directory, which hold no current lock", func() {
		_, library := newRunningService(s6test.Settings{})
		mainPID := runningPID(library, serviceA)
		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())

		Expect(roles(library, serviceA)).To(HaveLen(4))
		Expect(roles(library, serviceA)).To(HaveKeyWithValue(mainPID, s6.RoleWaitingCopy))
		Expect(runningPID(library, serviceA)).To(BeZero())
	})
})

var _ = Describe("Kill", func() {
	itInBubble("ends the process with SIGKILL and records its role and where the PID came from", func() {
		fake, library := newRunningService(s6test.Settings{StopDelay: time.Hour})
		pid := runningPID(library, serviceA)
		roles(library, serviceA)
		_, err := fake.Library("another-worker").ReadStatus(ctx, serviceA, s6.MainSupervisor)
		Expect(err).NotTo(HaveOccurred())

		Expect(library.Kill(ctx, serviceA, pid)).To(Succeed())

		kills := actionsOfKind(fake, s6test.ActionKill)
		Expect(kills).To(HaveLen(1))
		Expect(kills[0].PID).To(Equal(pid))
		Expect(kills[0].Role).To(Equal(s6.RoleMain))
		Expect(kills[0].PIDSources).To(Equal([]s6test.PIDSource{s6test.SourceRunningProcessPID, s6test.SourceProcesses}))

		exits, err := library.ReadRecentExits(ctx, serviceA)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(HaveLen(1))
		Expect(exits[0].Signal).To(Equal(int(syscall.SIGKILL)))
	})

	itInBubble("names the status as the source of a PID read from it", func() {
		fake, library := newRunningService(s6test.Settings{})

		Expect(library.Kill(ctx, serviceA, readStatus(library, serviceA).PID)).To(Succeed())

		Expect(actionsOfKind(fake, s6test.ActionKill)[0].PIDSources).To(Equal([]s6test.PIDSource{s6test.SourceStatus}))
	})

	for _, pid := range []int{1, 0, -1} {
		itInBubble("refuses a PID below 2, ends no process and records the attempt", func() {
			fake, library := newRunningService(s6test.Settings{})

			Expect(library.Kill(ctx, serviceA, pid)).To(MatchError(s6.ErrPID))

			Expect(roles(library, serviceA)).To(HaveLen(4))
			Expect(actionsOfKind(fake, s6test.ActionKill)[0].Err).To(MatchError(s6.ErrPID))
		})
	}

	itInBubble("succeeds for a process that has exited", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		fake.ExitMain(serviceA, 1)

		Expect(library.Kill(ctx, serviceA, pid)).To(Succeed())
	})

	itInBubble("succeeds and ends nothing when the PID belongs to another service", func() {
		fake, library := newRunningService(s6test.Settings{})
		writeServiceFiles(library, serviceB)
		linkAndRescan(library, serviceB)

		Expect(library.Kill(ctx, serviceA, runningPID(library, serviceB))).To(Succeed())

		Expect(roles(library, serviceB)).To(HaveLen(4))
		Expect(actionsOfKind(fake, s6test.ActionProcessExit)).To(BeEmpty())
	})

	itInBubble("succeeds and ends nothing when the working directory may not be read, and Processes leaves it out", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		workingDir := filepath.Join(s6.DefaultPaths().ProcRoot, strconv.Itoa(pid), "cwd")
		fake.SetReadError(workingDir, syscall.EACCES)

		Expect(library.Kill(ctx, serviceA, pid)).To(Succeed())

		Expect(runningPID(library, serviceA)).To(Equal(pid))
		Expect(roles(library, serviceA)).To(HaveLen(3))
		Expect(roles(library, serviceA)).NotTo(HaveKey(pid))
	})

	itInBubble("returns any other error of reading the working directory", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.SetReadError(s6.DefaultPaths().ProcRoot, syscall.EIO)

		Expect(library.Kill(ctx, serviceA, runningPID(library, serviceA))).To(MatchError(syscall.EIO))
	})

	itInBubble("ends a process whose service directory was deleted", func() {
		_, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())

		Expect(library.Kill(ctx, serviceA, pid)).To(Succeed())

		Expect(roles(library, serviceA)).NotTo(HaveKey(pid))
	})
})

var _ = Describe("PIDs", func() {
	itInBubble("increase by default", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		fake.ExitMain(serviceA, 1)
		time.Sleep(time.Second)

		Expect(runningPID(library, serviceA)).To(BeNumerically(">", pid))
	})

	itInBubble("are handed out again at once with ReusePIDs", func() {
		fake, library := newRunningService(s6test.Settings{ReusePIDs: true})
		pid := runningPID(library, serviceA)
		fake.ExitMain(serviceA, 1)
		time.Sleep(time.Second)

		Expect(runningPID(library, serviceA)).To(Equal(pid))
	})
})
