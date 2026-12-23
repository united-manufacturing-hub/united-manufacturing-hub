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
	"context"
	"fmt"
	"io/fs"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

const timeoutKill = 5 * time.Second

func readStatus(library s6.Library, name s6.ServiceName) s6.Status {
	GinkgoHelper()

	status, err := library.ReadStatus(ctx, name, s6.MainSupervisor)
	Expect(err).NotTo(HaveOccurred())

	return status
}

// A supervisorCommand is a method of s6.Library that commands a supervisor.
type supervisorCommand func(s6.Library, context.Context, s6.ServiceName, s6.Supervisor) error

func send(library s6.Library, name s6.ServiceName, commands ...supervisorCommand) {
	GinkgoHelper()

	for _, command := range commands {
		Expect(command(library, ctx, name, s6.MainSupervisor)).To(Succeed())
	}
}

// newRunningService returns a fake in which serviceA runs since the start of
// the test.
func newRunningService(settings s6test.Settings) (*s6test.Fake, s6.Library) {
	GinkgoHelper()

	fake, library := newFake(settings)
	writeServiceFiles(library, serviceA)
	linkAndRescan(library, serviceA)
	// another identity, so that the fake records no PID as read by library
	Expect(readStatus(fake.Library("test"), serviceA).PID).NotTo(BeZero())

	return fake, library
}

var _ = Describe("The main process", func() {
	itInBubble("stays down while the down file exists, and Start and Stop start and stop it", func() {
		_, library := newFake(s6test.Settings{})
		started := time.Now()

		writeServiceFiles(library, serviceA)
		writeFile(library, serviceA, s6.DirService, "down", "")
		linkAndRescan(library, serviceA)
		Expect(readStatus(library, serviceA)).To(Equal(s6.Status{Stamp: started.Round(0).UTC()}))

		time.Sleep(time.Minute)
		send(library, serviceA, s6.Library.Start)

		status := readStatus(library, serviceA)
		Expect(status.PID).NotTo(BeZero())
		Expect(status.WantUp).To(BeTrue())
		Expect(status.Stamp).To(BeTemporally("==", started.Add(time.Minute)))

		_, err := library.ReadFile(ctx, serviceA, s6.DirService, mustFileName("down"))
		Expect(err).To(MatchError(fs.ErrNotExist))

		time.Sleep(time.Minute)
		send(library, serviceA, s6.Library.Stop)

		Expect(readStatus(library, serviceA)).To(Equal(s6.Status{Stamp: started.Add(2 * time.Minute).Round(0).UTC()}))
		Expect(library.ReadFile(ctx, serviceA, s6.DirService, mustFileName("down"))).To(BeEmpty())
	})

	itInBubble("restarts after the restart delay, at the times that were due", func() {
		fake, library := newRunningService(s6test.Settings{RestartDelay: 3 * time.Second})
		firstPID := readStatus(library, serviceA).PID

		time.Sleep(time.Minute)

		exitedAt := time.Now()

		Expect(fake.ExitMain(serviceA, 1)).To(BeTrue())
		time.Sleep(time.Hour)

		Expect(library.ReadRecentExits(ctx, serviceA)).To(Equal([]s6.Exit{{Time: exitedAt.Round(0).UTC(), ExitCode: 1}}))

		status := readStatus(library, serviceA)
		Expect(status.PID).NotTo(Or(BeZero(), Equal(firstPID)))
		Expect(status.Stamp).To(BeTemporally("==", exitedAt.Add(3*time.Second)))
	})

	itInBubble("records the last 100 exits, with the signal that ended the process", func() {
		fake, library := newRunningService(s6test.Settings{})

		for range 101 {
			Expect(fake.ExitMain(serviceA, 7)).To(BeTrue())
			time.Sleep(time.Second)
		}

		Expect(fake.KillProcess(serviceA, s6.RoleMain)).To(BeTrue())

		exits, err := library.ReadRecentExits(ctx, serviceA)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(HaveLen(100))
		Expect(exits[98].ExitCode).To(Equal(7))
		Expect(exits[99].ExitCode).To(Equal(128 + int(syscall.SIGKILL)))
		Expect(exits[99].Signal).To(Equal(int(syscall.SIGKILL)))
	})

	itInBubble("exits after the stop delay", func() {
		_, library := newRunningService(s6test.Settings{StopDelay: 2 * time.Second})
		send(library, serviceA, s6.Library.Stop)

		time.Sleep(2*time.Second - time.Nanosecond)
		Expect(readStatus(library, serviceA).PID).NotTo(BeZero())

		time.Sleep(time.Nanosecond)
		Expect(readStatus(library, serviceA).PID).To(BeZero())
	})

	itInBubble("is killed at timeout-kill when it takes longer to stop", func() {
		fake, library := newFake(s6test.Settings{StopDelay: time.Hour})
		started := time.Now()

		writeServiceFiles(library, serviceA)
		writeFile(library, serviceA, s6.DirService, "timeout-kill", "5000\n")
		linkAndRescan(library, serviceA)
		send(library, serviceA, s6.Library.Stop)

		time.Sleep(time.Minute)

		exits := actionsOfKind(fake, s6test.ActionProcessExit)
		Expect(exits).To(HaveLen(1))
		Expect(exits[0].Time).To(Equal(started.Add(timeoutKill)))
		Expect(exits[0].Exit.Signal).To(Equal(int(syscall.SIGKILL)))
	})

	itInBubble("starts again after KillProcessGroup alone and not after Stop with KillProcessGroup", func() {
		_, library := newRunningService(s6test.Settings{StopDelay: time.Hour})

		send(library, serviceA, s6.Library.KillProcessGroup)
		time.Sleep(time.Second)
		Expect(readStatus(library, serviceA).PID).NotTo(BeZero())

		send(library, serviceA, s6.Library.Stop, s6.Library.KillProcessGroup)
		time.Sleep(time.Hour)
		Expect(readStatus(library, serviceA).PID).To(BeZero())
	})

	itInBubble("records the last Start or Stop before each start, and no KillProcessGroup", func() {
		fake, library := newRunningService(s6test.Settings{})
		send(library, serviceA, s6.Library.Stop, s6.Library.Start, s6.Library.KillProcessGroup)
		time.Sleep(time.Second)

		var lastCommands []s6test.ActionKind

		for _, start := range actionsOfKind(fake, s6test.ActionProcessStart) {
			if start.Role == s6.RoleMain {
				lastCommands = append(lastCommands, start.LastCommand)
			}
		}

		Expect(lastCommands).To(Equal([]s6test.ActionKind{"", s6test.ActionStart, s6test.ActionStart}))
	})

	itInBubble("of a service that was deleted and created again starts under no last command", func() {
		fake, library := newRunningService(s6test.Settings{})
		send(library, serviceA, s6.Library.Stop)
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.RescanAndPrune(ctx)).To(Succeed())
		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())

		writeServiceFiles(library, serviceA)
		linkAndRescan(library, serviceA)

		starts := actionsOfKind(fake, s6test.ActionProcessStart)
		lastStart := starts[len(starts)-2]
		Expect(lastStart.Role).To(Equal(s6.RoleMain))
		Expect(lastStart.LastCommand).To(BeEmpty())
	})

	itInBubble("exits with code 127 when there is no run script", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "lock-fd", "3\n")
		Expect(library.CreateIfMissing(ctx, serviceA, s6.DirSupervise, mustFileName("service-lock"))).To(Succeed())
		linkAndRescan(library, serviceA)

		exits, err := library.ReadRecentExits(ctx, serviceA)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(HaveLen(1))
		Expect(exits[0].ExitCode).To(Equal(127))
	})

	itInBubble("exits with code 126 when the run script is not executable", func() {
		_, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)
		Expect(library.WriteFile(ctx, serviceA, s6.ServiceFile{Dir: s6.DirService, Name: mustFileName("run")})).To(Succeed())
		linkAndRescan(library, serviceA)

		exits, err := library.ReadRecentExits(ctx, serviceA)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(HaveLen(1))
		Expect(exits[0].ExitCode).To(Equal(126))
	})

	itInBubble("is tried again after 60 s when service-lock is missing, and at once after Start", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "run", "")
		writeFile(library, serviceA, s6.DirService, "lock-fd", "3\n")
		linkAndRescan(library, serviceA)
		Expect(library.CreateIfMissing(ctx, serviceA, s6.DirSupervise, mustFileName("service-lock"))).To(Succeed())

		time.Sleep(time.Minute - time.Nanosecond)
		Expect(readStatus(library, serviceA).PID).To(BeZero())

		send(library, serviceA, s6.Library.Start)
		Expect(readStatus(library, serviceA).PID).NotTo(BeZero())
	})
})

var _ = Describe("The log process", func() {
	itInBubble("creates the service's log directory, without a config entry name", func() {
		_, library := newRunningService(s6test.Settings{})

		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-a": ""}))
	})

	itInBubble("exits at RescanAndPrune only once the main process has exited", func() {
		_, library := newRunningService(s6test.Settings{StopDelay: 2 * time.Second})
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.RescanAndPrune(ctx)).To(Succeed())

		time.Sleep(time.Second)
		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		time.Sleep(time.Second)
		Expect(library.SupervisorCount(ctx)).To(BeZero())
	})
})

var _ = Describe("A command to a supervisor", func() {
	itInBubble("and one to s6-svscan are recorded under the kind of their method", func() {
		fake, library := newRunningService(s6test.Settings{})
		before := len(fake.Actions())

		send(library, serviceA, s6.Library.Stop, s6.Library.Start, s6.Library.KillProcessGroup)
		Expect(library.Rescan(ctx)).To(Succeed())
		Expect(library.RescanAndPrune(ctx)).To(Succeed())

		var kinds []s6test.ActionKind

		for _, action := range fake.Actions()[before:] {
			if action.Identity == workerIdentity {
				kinds = append(kinds, action.Kind)
			}
		}

		Expect(kinds).To(Equal([]s6test.ActionKind{
			s6test.ActionStop, s6test.ActionStart, s6test.ActionKillProcessGroup, s6test.ActionRescan, s6test.ActionRescanAndPrune,
		}))
	})

	itInBubble("fails when no supervisor runs, and changes nothing", func() {
		fake, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)

		err := library.Stop(ctx, serviceA, s6.MainSupervisor)
		Expect(err).To(HaveOccurred())

		attempts := actionsOfKind(fake, s6test.ActionStop)
		Expect(attempts).To(HaveLen(1))
		Expect(attempts[0].Err).To(Equal(err))

		_, err = library.ReadFile(ctx, serviceA, s6.DirService, mustFileName("down"))
		Expect(err).To(MatchError(fs.ErrNotExist))
	})
})

var _ = Describe("The service lock", func() {
	itInBubble("keeps a restarted supervisor's copy waiting until the orphaned process has exited", func() {
		fake, library := newRunningService(s6test.Settings{})
		orphanPID := readStatus(library, serviceA).PID
		Expect(fake.KillProcess(serviceA, s6.RoleSupervisor)).To(BeTrue())
		time.Sleep(time.Second)

		waitingPID := readStatus(library, serviceA).PID
		Expect(waitingPID).NotTo(Or(BeZero(), Equal(orphanPID)))
		Expect(mainStarts(fake)).To(Equal([]int{orphanPID}))

		Expect(fake.KillProcess(serviceA, s6.RoleMain)).To(BeTrue())
		Expect(mainStarts(fake)).To(Equal([]int{orphanPID, waitingPID}))
	})

	for _, content := range []string{"", "three\n"} {
		itInBubble(fmt.Sprintf("is not used when lock-fd holds %q", content), func() {
			fake, library := newFake(s6test.Settings{})
			writeServiceFiles(library, serviceA)
			writeFile(library, serviceA, s6.DirService, "lock-fd", content)
			linkAndRescan(library, serviceA)
			Expect(runningPID(library, serviceA)).To(BeZero())

			fake.KillProcess(serviceA, s6.RoleSupervisor)
			time.Sleep(time.Second)
			Expect(mainStarts(fake)).To(HaveLen(2))
		})
	}

	itInBubble("ends a copy with exit code 0 when it gets the lock while the down file exists", func() {
		fake, library := newRunningService(s6test.Settings{})
		orphanPID := readStatus(library, serviceA).PID
		Expect(fake.KillProcess(serviceA, s6.RoleSupervisor)).To(BeTrue())
		time.Sleep(time.Second)
		writeFile(library, serviceA, s6.DirService, "down", "")

		Expect(fake.KillProcess(serviceA, s6.RoleMain)).To(BeTrue())

		Expect(mainStarts(fake)).To(Equal([]int{orphanPID}))
		Expect(library.ReadRecentExits(ctx, serviceA)).To(Equal([]s6.Exit{{Time: time.Now().Round(0).UTC(), ExitCode: 0}}))
	})
})

// mainStarts returns the PIDs of the main processes that got the service lock
// and ran, in order.
func mainStarts(fake *s6test.Fake) []int {
	var pids []int

	for _, start := range actionsOfKind(fake, s6test.ActionProcessStart) {
		if start.Role == s6.RoleMain {
			pids = append(pids, start.PID)
		}
	}

	return pids
}
