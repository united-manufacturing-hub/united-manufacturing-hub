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
	"io/fs"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

// callsWithName holds one call of each method that takes a ServiceName.
var callsWithName = map[string]func(library s6.Library, name s6.ServiceName) error{
	"ReadFile": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ReadFile(ctx, name, s6.DirConfig, mustFileName("benthos.yaml"))

		return err
	},
	"ReadConfigEntryName": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ReadConfigEntryName(ctx, name)

		return err
	},
	"ServiceDirExists": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ServiceDirExists(ctx, name)

		return err
	},
	"WriteFile": func(library s6.Library, name s6.ServiceName) error {
		return library.WriteFile(ctx, name, s6.ServiceFile{Name: s6.RunFile})
	},
	"CreateIfMissing": func(library s6.Library, name s6.ServiceName) error {
		return library.CreateIfMissing(ctx, name, s6.DirService, s6.RunFile)
	},
	"WriteConfigEntryName": func(library s6.Library, name s6.ServiceName) error {
		return library.WriteConfigEntryName(ctx, name, "dataFlow/a")
	},
	"ReadLink": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ReadLink(ctx, name)

		return err
	},
	"Link": func(library s6.Library, name s6.ServiceName) error {
		return library.Link(ctx, "worker", name)
	},
	"Unlink": func(library s6.Library, name s6.ServiceName) error {
		return library.Unlink(ctx, "worker", name)
	},
	"ReadStatus": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ReadStatus(ctx, name, s6.MainSupervisor)

		return err
	},
	"ReadRecentExits": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.ReadRecentExits(ctx, name)

		return err
	},
	"Start": func(library s6.Library, name s6.ServiceName) error {
		return library.Start(ctx, name, s6.MainSupervisor)
	},
	"RunningProcessPID": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.RunningProcessPID(ctx, name, s6.MainSupervisor)

		return err
	},
	"Processes": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.Processes(ctx, name)

		return err
	},
	"Kill": func(library s6.Library, name s6.ServiceName) error {
		return library.Kill(ctx, name, 101)
	},
	"IsSupervisorRunning": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.IsSupervisorRunning(ctx, name, s6.MainSupervisor)

		return err
	},
	"WriteLogConfigEntryName": func(library s6.Library, name s6.ServiceName) error {
		return library.WriteLogConfigEntryName(ctx, name, "dataFlow/a")
	},
	"LogRunScript": func(library s6.Library, name s6.ServiceName) error {
		_, err := library.LogRunScript(name, -1)

		return err
	},
	"RemoveLogs": func(library s6.Library, name s6.ServiceName) error {
		return library.RemoveLogs(ctx, name)
	},
	"RemoveServiceDir": func(library s6.Library, name s6.ServiceName) error {
		return library.RemoveServiceDir(ctx, name)
	},
}

var _ = Describe("Every method that takes a ServiceName", func() {
	for _, method := range sortedKeys(callsWithName) {
		call := callsWithName[method]

		itInBubble(method+" refuses the zero name and changes nothing", func() {
			fake, library := newFake(s6test.Settings{})

			Expect(call(library, s6.ServiceName{})).To(MatchError(s6.ErrNameZero))
			Expect(fake.Actions()).To(BeEmpty())
			Expect(library.ServiceDirs(ctx)).To(BeEmpty())
		})
	}
})

var _ = Describe("A call with the zero name and an unusable file name", func() {
	itInBubble("fails with ErrNameZero", func() {
		_, library := newFake(s6test.Settings{})

		_, err := library.ReadFile(ctx, s6.ServiceName{}, s6.DirService, s6.FileName{})
		Expect(err).To(MatchError(s6.ErrNameZero))
		Expect(library.WriteFile(ctx, s6.ServiceName{}, s6.ServiceFile{})).To(MatchError(s6.ErrNameZero))
		Expect(library.CreateIfMissing(ctx, s6.ServiceName{}, s6.DirService, s6.FileName{})).To(MatchError(s6.ErrNameZero))
	})
})

var _ = Describe("Service files", func() {
	itInBubble("reads back what was written, until the service directory is removed", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirConfig, "benthos.yaml", "input: {}")
		Expect(library.WriteConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())

		Expect(library.ReadFile(ctx, serviceA, s6.DirConfig, mustFileName("benthos.yaml"))).To(BeEquivalentTo("input: {}"))
		Expect(library.ReadConfigEntryName(ctx, serviceA)).To(Equal("dataFlow/a"))
		Expect(library.ServiceDirExists(ctx, serviceA)).To(BeTrue())
		Expect(library.ServiceDirs(ctx)).To(Equal([]string{"benthos-a"}))

		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())

		_, err := library.ReadConfigEntryName(ctx, serviceA)
		Expect(err).To(MatchError(fs.ErrNotExist))
		Expect(library.ServiceDirExists(ctx, serviceA)).To(BeFalse())
	})

	itInBubble("fails to read a missing file of an existing service with fs.ErrNotExist", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "run", "")

		_, err := library.ReadFile(ctx, serviceA, s6.DirService, s6.DownFile)
		Expect(err).To(MatchError(fs.ErrNotExist))
	})

	itInBubble("CreateIfMissing creates an empty file and leaves an existing one unchanged", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "run", "content")

		Expect(library.CreateIfMissing(ctx, serviceA, s6.DirService, s6.RunFile)).To(Succeed())
		Expect(library.CreateIfMissing(ctx, serviceA, s6.DirSupervise, mustFileName("service-lock"))).To(Succeed())

		Expect(library.ReadFile(ctx, serviceA, s6.DirService, s6.RunFile)).To(BeEquivalentTo("content"))
		Expect(library.ReadFile(ctx, serviceA, s6.DirSupervise, mustFileName("service-lock"))).To(BeEmpty())
	})

	itInBubble("reads and writes nothing once ctx has ended", func() {
		_, library := newFake(s6test.Settings{})
		ended, cancel := context.WithCancel(ctx)
		cancel()

		Expect(library.WriteConfigEntryName(ended, serviceA, "dataFlow/a")).To(MatchError(context.Canceled))
		Expect(library.ServiceDirExists(ctx, serviceA)).To(BeFalse())

		_, err := library.ServiceDirExists(ended, serviceA)
		Expect(err).To(MatchError(context.Canceled))
	})
})

var _ = Describe("The action log", func() {
	itInBubble("names the handle, the service, the file and the time of each change", func() {
		fake, library := newFake(s6test.Settings{})
		started := time.Now()

		writeFile(library, serviceA, s6.DirConfig, "benthos.yaml", "")
		time.Sleep(time.Second)
		Expect(fake.Library("owner/benthos").RemoveServiceDir(ctx, serviceB)).To(Succeed())

		Expect(fake.Actions()).To(Equal([]s6test.Action{
			{Time: started, Kind: s6test.ActionWriteFile, Identity: workerIdentity, Service: "benthos-a", Detail: "config/benthos.yaml"},
			{Time: started.Add(time.Second), Kind: s6test.ActionRemoveServiceDir, Identity: "owner/benthos", Service: "benthos-b"},
		}))
	})
})
