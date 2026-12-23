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
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// installProgram puts a shell script named program first on PATH, so the
// library runs it instead of the s6 program.
func installProgram(program string, script string) {
	binDir := GinkgoT().TempDir()
	path := filepath.Join(binDir, program)
	Expect(os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755)).To(Succeed())
	GinkgoT().Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// installRecordingProgram installs program so that it writes its arguments,
// one per line, into the returned file.
func installRecordingProgram(program string) string {
	record := filepath.Join(GinkgoT().TempDir(), "arguments")
	installProgram(program, `printf '%s\n' "$@" > '`+record+`'`)

	return record
}

func recordedArguments(record string) []string {
	content, err := os.ReadFile(record)
	Expect(err).NotTo(HaveOccurred())

	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

func mainSupervisorDir(paths Paths) string {
	return filepath.Join(paths.Repository, "benthos-a")
}

func logSupervisorDir(paths Paths) string {
	return filepath.Join(paths.Repository, "benthos-a", "log")
}

var _ = Describe("s6 commands", func() {
	ctx := context.Background()

	DescribeTable("runs s6-svc with the option of each method, on the supervisor's directory by its absolute path",
		func(call func(Library) error, supervisorDir func(Paths) string, option string) {
			library, paths := newTestLibrary()
			record := installRecordingProgram("s6-svc")

			Expect(call(library)).To(Succeed())

			Expect(recordedArguments(record)).To(Equal([]string{option, supervisorDir(paths)}))
		},
		Entry("Start on the main supervisor", func(library Library) error {
			return library.Start(ctx, testService, MainSupervisor)
		}, mainSupervisorDir, "-U"),
		Entry("Stop on the main supervisor", func(library Library) error {
			return library.Stop(ctx, testService, MainSupervisor)
		}, mainSupervisorDir, "-D"),
		Entry("KillProcessGroup on the main supervisor", func(library Library) error {
			return library.KillProcessGroup(ctx, testService, MainSupervisor)
		}, mainSupervisorDir, "-K"),
		Entry("Start on the log supervisor", func(library Library) error {
			return library.Start(ctx, testService, LogSupervisor)
		}, logSupervisorDir, "-U"),
	)

	DescribeTable("runs s6-svscanctl with the option of each method, on the scan directory",
		func(call func(Library) error, option string) {
			library, paths := newTestLibrary()
			record := installRecordingProgram("s6-svscanctl")

			Expect(call(library)).To(Succeed())

			Expect(recordedArguments(record)).To(Equal([]string{option, paths.ScanDir}))
		},
		Entry("Rescan", func(library Library) error { return library.Rescan(ctx) }, "-a"),
		Entry("RescanAndPrune", func(library Library) error { return library.RescanAndPrune(ctx) }, "-an"),
	)

	It("returns the error of a command that fails, with its output", func() {
		library, _ := newTestLibrary()

		installProgram("s6-svc", "echo 's6-svc: fatal: unable to control supervise/control'; exit 111")

		err := library.Stop(ctx, testService, MainSupervisor)

		Expect(err).To(MatchError(ContainSubstring("unable to control supervise/control")))
	})

	It("returns ctx's error when ctx ends, also while a child of the command keeps its output open", func() {
		library, _ := newTestLibrary()

		installProgram("s6-svscanctl", "sleep 10")

		timeout, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		started := time.Now()

		err := library.Rescan(timeout)

		Expect(err).To(MatchError(context.DeadlineExceeded))
		Expect(time.Since(started)).To(BeNumerically("<", 5*time.Second))
	})
})
