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
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

var _ = Describe("A frozen supervisor", func() {
	itInBubble("handles nothing until it is resumed", func() {
		fake, library := newRunningService(s6test.Settings{})
		before := readStatus(library, serviceA)
		Expect(fake.Freeze(serviceA, s6.RoleSupervisor)).To(BeTrue())

		send(library, serviceA, s6.Library.Stop)
		time.Sleep(time.Minute)
		Expect(readStatus(library, serviceA)).To(Equal(before))
		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeTrue())

		Expect(fake.Resume(serviceA, s6.RoleSupervisor)).To(BeTrue())
		Expect(readStatus(library, serviceA)).To(Equal(s6.Status{Stamp: time.Now().Round(0).UTC()}))
	})

	itInBubble("records the exit of its process when it is resumed", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.Freeze(serviceA, s6.RoleSupervisor)
		fake.ExitMain(serviceA, 1)

		time.Sleep(time.Minute)
		Expect(library.ReadRecentExits(ctx, serviceA)).To(BeEmpty())
		Expect(runningPID(library, serviceA)).To(BeZero())

		fake.Resume(serviceA, s6.RoleSupervisor)
		Expect(library.ReadRecentExits(ctx, serviceA)).To(Equal([]s6.Exit{{Time: time.Now().Round(0).UTC(), ExitCode: 1}}))
	})

	itInBubble("keeps the PID of an exited child taken until it is resumed", func() {
		fake, library := newRunningService(s6test.Settings{ReusePIDs: true})
		pid := runningPID(library, serviceA)
		fake.Freeze(serviceA, s6.RoleSupervisor)
		fake.ExitMain(serviceA, 1)

		writeServiceFiles(library, serviceB)
		linkAndRescan(library, serviceB)
		Expect(roles(library, serviceB)).NotTo(HaveKey(pid))
	})
})

var _ = Describe("A supervisor that s6-svscan ends", func() {
	itInBubble("handles no queued command when its process is down", func() {
		fake, library := newRunningService(s6test.Settings{})
		send(library, serviceA, s6.Library.Stop)
		fake.Freeze(serviceA, s6.RoleSupervisor)
		send(library, serviceA, s6.Library.Start)
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.RescanAndPrune(ctx)).To(Succeed())

		fake.Resume(serviceA, s6.RoleSupervisor)

		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeFalse())
		Expect(library.ReadFile(ctx, serviceA, s6.DirService, mustFileName("down"))).To(BeEmpty())
	})
})

var _ = Describe("A supervisor that dies", func() {
	itInBubble("loses its queued commands", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.Freeze(serviceA, s6.RoleSupervisor)
		send(library, serviceA, s6.Library.Stop)

		fake.KillProcess(serviceA, s6.RoleSupervisor)
		time.Sleep(time.Second)

		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeTrue())
		Expect(readStatus(library, serviceA).WantUp).To(BeTrue())
	})

	itInBubble("is started again no sooner than 1 s after its previous start, with an empty death_tally", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.ExitMain(serviceA, 1)
		time.Sleep(time.Second / 4)
		fake.KillProcess(serviceA, s6.RoleSupervisor)
		Expect(library.ReadRecentExits(ctx, serviceA)).To(HaveLen(1))

		time.Sleep(3*time.Second/4 - time.Nanosecond)
		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeFalse())

		time.Sleep(time.Nanosecond)
		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeTrue())
		Expect(library.ReadRecentExits(ctx, serviceA)).To(BeEmpty())
	})
})

var _ = Describe("A frozen main process", func() {
	itInBubble("exits only once it is resumed, and Stop resumes it", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		fake.Freeze(serviceA, s6.RoleMain)
		fake.ExitMain(serviceA, 1)
		time.Sleep(time.Minute)
		Expect(runningPID(library, serviceA)).To(Equal(pid))

		send(library, serviceA, s6.Library.Stop)
		Expect(runningPID(library, serviceA)).To(BeZero())
	})

	itInBubble("ends at a SIGKILL", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.Freeze(serviceA, s6.RoleMain)

		Expect(library.Kill(ctx, serviceA, runningPID(library, serviceA))).To(Succeed())
		Expect(runningPID(library, serviceA)).To(BeZero())
	})
})

var _ = Describe("A process that ignores SIGTERM", func() {
	itInBubble("is killed at timeout-kill", func() {
		fake, library := newRunningService(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "timeout-kill", "5000\n")
		Expect(fake.IgnoreSIGTERM(serviceA, s6.RoleMain)).To(BeTrue())

		send(library, serviceA, s6.Library.Stop)
		time.Sleep(timeoutKill - time.Nanosecond)
		Expect(readStatus(library, serviceA).PID).NotTo(BeZero())

		time.Sleep(time.Nanosecond)
		Expect(readStatus(library, serviceA).PID).To(BeZero())

		exits, err := library.ReadRecentExits(ctx, serviceA)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(HaveLen(1))
		Expect(exits[0].Signal).To(Equal(int(syscall.SIGKILL)))
	})
})

var _ = Describe("A process stuck in the kernel", func() {
	itInBubble("ends at a SIGKILL only once it is no longer stuck", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		Expect(fake.SetStuck(serviceA, s6.RoleMain, true)).To(BeTrue())

		Expect(library.Kill(ctx, serviceA, pid)).To(Succeed())
		time.Sleep(time.Hour)
		Expect(runningPID(library, serviceA)).To(Equal(pid))

		Expect(fake.SetStuck(serviceA, s6.RoleMain, false)).To(BeTrue())
		Expect(runningPID(library, serviceA)).To(BeZero())
	})
})

var _ = Describe("A finish script that exits 125", func() {
	itInBubble("keeps the process down until the next Start", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.SetFinishExits125(serviceA, true)
		fake.ExitMain(serviceA, 1)
		time.Sleep(time.Hour)

		status := readStatus(library, serviceA)
		Expect(status.PID).To(BeZero())
		Expect(status.WantUp).To(BeFalse())

		send(library, serviceA, s6.Library.Start)
		Expect(readStatus(library, serviceA).PID).NotTo(BeZero())
	})
})

var _ = Describe("A process fault", func() {
	itInBubble("is in the action log, and reports false when no process has the role", func() {
		fake, _ := newRunningService(s6test.Settings{})

		Expect(fake.Freeze(serviceA, s6.RoleMain)).To(BeTrue())
		Expect(fake.Freeze(serviceA, s6.RoleWaitingCopy)).To(BeFalse())

		faults := actionsOfKind(fake, s6test.ActionFault)
		Expect(faults).To(HaveLen(1))
		Expect(faults[0].Service).To(Equal("benthos-a"))
		Expect(faults[0].Role).To(Equal(s6.RoleMain))
		Expect(faults[0].Detail).To(Equal("freeze"))
	})
})
