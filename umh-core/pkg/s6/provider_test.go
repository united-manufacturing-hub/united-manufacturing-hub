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
	"os"
	"os/exec"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

var _ = Describe("The s6 library from NewLibraryProvider", func() {
	ctx := context.Background()

	endedContext, cancel := context.WithCancel(ctx)
	cancel()

	var (
		root    string
		library s6.Library
		config  s6.FileName
	)

	BeforeEach(func() {
		root = GinkgoT().TempDir()
		library = s6.NewLibraryProvider(s6.Paths{
			Repository: filepath.Join(root, "services"),
			ScanDir:    filepath.Join(root, "scan"),
			LogRoot:    filepath.Join(root, "logs"),
			ProcRoot:   filepath.Join(root, "proc"),
		}).Library("test")

		var err error

		config, err = s6.NewFileName("benthos.yaml")
		Expect(err).NotTo(HaveOccurred())
	})

	It("writes and reads a service's files", func() {
		name, err := s6.NewServiceName("benthos-a")
		Expect(err).NotTo(HaveOccurred())

		Expect(library.WriteFile(ctx, name, s6.ServiceFile{Dir: s6.DirConfig, Name: config, Content: []byte("{}")})).To(Succeed())

		content, err := library.ReadFile(ctx, name, s6.DirConfig, config)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("{}"))
	})

	It("writes RunFile where s6-supervise starts it and DownFile where the run script's guard tests it", func() {
		name, err := s6.NewServiceName("benthos-a")
		Expect(err).NotTo(HaveOccurred())

		Expect(library.WriteFile(ctx, name, s6.ServiceFile{Dir: s6.DirService, Name: s6.RunFile, Executable: true})).To(Succeed())
		Expect(library.CreateIfMissing(ctx, name, s6.DirService, s6.DownFile)).To(Succeed())

		Expect(filepath.Join(root, "services", "benthos-a", "run")).To(BeARegularFile())
		Expect(filepath.Join(root, "services", "benthos-a", "down")).To(BeARegularFile())

		script, err := s6.RunScript(s6.RunScriptConfig{Command: []string{"benthos"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(ContainSubstring("test -e " + s6.DownFile.String() + " }"))
	})

	DescribeTable("refuses the zero ServiceName with ErrNameZero before it checks ctx, and leaves the file system unchanged",
		func(call func(name s6.ServiceName) error) {
			Expect(call(s6.ServiceName{})).To(MatchError(s6.ErrNameZero))

			entries, err := os.ReadDir(root)
			Expect(err).NotTo(HaveOccurred())
			Expect(entries).To(BeEmpty())
		},
		Entry("ReadStatus", func(name s6.ServiceName) error {
			_, err := library.ReadStatus(endedContext, name, s6.MainSupervisor)

			return err
		}),
		Entry("ReadRecentExits", func(name s6.ServiceName) error {
			_, err := library.ReadRecentExits(endedContext, name)

			return err
		}),
		Entry("IsSupervisorRunning", func(name s6.ServiceName) error {
			_, err := library.IsSupervisorRunning(endedContext, name, s6.MainSupervisor)

			return err
		}),
		Entry("RunningProcessPID", func(name s6.ServiceName) error {
			_, err := library.RunningProcessPID(endedContext, name, s6.MainSupervisor)

			return err
		}),
		Entry("ReadFile", func(name s6.ServiceName) error {
			_, err := library.ReadFile(endedContext, name, s6.DirConfig, config)

			return err
		}),
		Entry("ServiceDirExists", func(name s6.ServiceName) error {
			_, err := library.ServiceDirExists(endedContext, name)

			return err
		}),
		Entry("ReadLink", func(name s6.ServiceName) error {
			_, err := library.ReadLink(endedContext, name)

			return err
		}),
		Entry("ReadConfigEntryName", func(name s6.ServiceName) error {
			_, err := library.ReadConfigEntryName(endedContext, name)

			return err
		}),
		Entry("Processes", func(name s6.ServiceName) error {
			_, err := library.Processes(endedContext, name)

			return err
		}),
		Entry("WriteFile", func(name s6.ServiceName) error {
			return library.WriteFile(endedContext, name, s6.ServiceFile{Dir: s6.DirConfig, Name: config})
		}),
		Entry("CreateIfMissing", func(name s6.ServiceName) error {
			return library.CreateIfMissing(endedContext, name, s6.DirConfig, config)
		}),
		Entry("WriteConfigEntryName", func(name s6.ServiceName) error {
			return library.WriteConfigEntryName(endedContext, name, "dataFlow/a")
		}),
		Entry("WriteLogConfigEntryName", func(name s6.ServiceName) error {
			return library.WriteLogConfigEntryName(endedContext, name, "dataFlow/a")
		}),
		Entry("RemoveServiceDir", func(name s6.ServiceName) error {
			return library.RemoveServiceDir(endedContext, name)
		}),
		Entry("RemoveLogs", func(name s6.ServiceName) error {
			return library.RemoveLogs(endedContext, name)
		}),
		Entry("Link", func(name s6.ServiceName) error {
			return library.Link(endedContext, "worker", name)
		}),
		Entry("Unlink", func(name s6.ServiceName) error {
			return library.Unlink(endedContext, "worker", name)
		}),
		Entry("LogRunScript", func(name s6.ServiceName) error {
			_, err := library.LogRunScript(name, 0)

			return err
		}),
		Entry("Start", func(name s6.ServiceName) error {
			return library.Start(endedContext, name, s6.MainSupervisor)
		}),
		Entry("Stop", func(name s6.ServiceName) error {
			return library.Stop(endedContext, name, s6.MainSupervisor)
		}),
		Entry("KillProcessGroup", func(name s6.ServiceName) error {
			return library.KillProcessGroup(endedContext, name, s6.MainSupervisor)
		}),
		Entry("Kill", func(name s6.ServiceName) error {
			exited := exec.Command("true")
			Expect(exited.Run()).To(Succeed())

			return library.Kill(endedContext, name, exited.Process.Pid)
		}),
	)
})
