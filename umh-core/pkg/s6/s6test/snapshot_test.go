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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

var _ = Describe("Snapshot", func() {
	itInBubble("holds the links, directories, processes and supervisors", func() {
		fake, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "run", "script")
		writeFile(library, serviceA, s6.DirLog, "run", "log script")
		Expect(library.WriteConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		Expect(library.WriteLogConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		linkAndRescan(library, serviceA)
		Expect(library.Link(ctx, workerIdentity, serviceB)).To(Succeed())

		serviceDirA := filepath.Join(s6.DefaultPaths().Repository, "benthos-a")

		Expect(fake.Snapshot()).To(Equal(s6test.Snapshot{
			Time:  time.Now(),
			Links: map[string]bool{"benthos-a": true, "benthos-b": false},
			ServiceDirs: map[string]map[string]s6test.FileSnapshot{"benthos-a": {
				"run":                    {Content: []byte("script"), Executable: true},
				"data/config-entry-name": {Content: []byte("dataFlow/a")},
				"log/run":                {Content: []byte("log script"), Executable: true},
			}},
			LogDirs: map[string]string{"benthos-a": "dataFlow/a"},
			Processes: []s6test.ProcessSnapshot{
				{PID: 101, ParentPID: 1, Service: "benthos-a", Role: s6.RoleSupervisor, WorkingDir: serviceDirA},
				{PID: 102, ParentPID: 1, Service: "benthos-a", Role: s6.RoleLogSupervisor, WorkingDir: filepath.Join(serviceDirA, "log")},
				{PID: 103, ParentPID: 101, Service: "benthos-a", Role: s6.RoleMain, WorkingDir: serviceDirA},
				{PID: 104, ParentPID: 102, Service: "benthos-a", Role: s6.RoleLog, WorkingDir: filepath.Join(serviceDirA, "log")},
			},
			Supervisors: []s6test.SupervisorSnapshot{
				{PID: 101, Service: "benthos-a", Supervisor: s6.MainSupervisor, WantUp: true, ChildPID: 103},
				{PID: 102, Service: "benthos-a", Supervisor: s6.LogSupervisor, WantUp: true, ChildPID: 104},
			},
		}))
	})

	itInBubble("shows an orphan that holds its lock in a deleted directory as the main process", func() {
		fake, library := newRunningService(s6test.Settings{})
		pid := runningPID(library, serviceA)
		fake.Freeze(serviceA, s6.RoleMain)
		fake.KillProcess(serviceA, s6.RoleSupervisor)
		fake.DeleteServiceDir(serviceA)

		Expect(fake.Snapshot().Processes).To(ContainElement(s6test.ProcessSnapshot{
			PID:               pid,
			ParentPID:         1,
			Service:           "benthos-a",
			Role:              s6.RoleMain,
			WorkingDir:        filepath.Join(s6.DefaultPaths().Repository, "benthos-a"),
			WorkingDirDeleted: true,
			HoldsServiceLock:  true,
			Frozen:            true,
		}))
	})

	itInBubble("applies what was due before it", func() {
		fake, _ := newRunningService(s6test.Settings{})
		fake.ExitMain(serviceA, 1)
		Expect(fake.Snapshot().Supervisors[0].ChildPID).To(BeZero())

		time.Sleep(time.Second)
		Expect(fake.Snapshot().Supervisors[0].ChildPID).NotTo(BeZero())
	})
})

var _ = Describe("The observer", func() {
	itInBubble("gets each action of the log in order, with the state before it", func() {
		fake, library := newFake(s6test.Settings{})

		var (
			observed        []s6test.Action
			processesAtKill []s6test.ProcessSnapshot
			linksAtLink     = -1
		)

		fake.SetObserver(func(action s6test.Action, before s6test.Snapshot) {
			observed = append(observed, action)

			switch action.Kind {
			case s6test.ActionLink:
				linksAtLink = len(before.Links)
			case s6test.ActionKill:
				processesAtKill = before.Processes
			}
		})

		writeServiceFiles(library, serviceA)
		linkAndRescan(library, serviceA)
		Expect(library.Kill(ctx, serviceA, runningPID(library, serviceA))).To(Succeed())

		Expect(observed).To(Equal(fake.Actions()))
		Expect(linksAtLink).To(BeZero())
		Expect(processesAtKill).To(HaveLen(4))
	})
})

var _ = Describe("Two runs of the same calls", func() {
	It("give the same action log", func() {
		Expect(actionsOfOneRun()).To(Equal(actionsOfOneRun()))
	})
})

// actionsOfOneRun runs several services through faults and returns the actions.
func actionsOfOneRun() []s6test.Action {
	var actions []s6test.Action

	s6test.InBubble(suiteT, func() {
		fake, library := newFake(s6test.Settings{ReusePIDs: true, StopDelay: time.Second})

		for _, name := range []string{"benthos-a", "benthos-b", "benthos-c", "benthos-d"} {
			service := mustServiceName(name)
			writeServiceFiles(library, service)
			Expect(library.Link(ctx, workerIdentity, service)).To(Succeed())
		}

		Expect(library.Rescan(ctx)).To(Succeed())

		for range 5 {
			fake.ExitMain(serviceA, 1)
			fake.KillProcess(serviceB, s6.RoleSupervisor)
			fake.KillProcess(serviceB, s6.RoleMain)
			send(library, serviceA, s6.Library.Stop, s6.Library.Start)
			time.Sleep(time.Minute)
		}

		actions = fake.Actions()
	})

	return actions
}
