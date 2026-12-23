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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

var _ = Describe("The main run script", func() {
	It("begins with the guard on the down file and quotes every value for execline", func() {
		script, err := s6.RunScript(s6.RunScriptConfig{
			Command:          []string{"/usr/local/bin/benthos", "-c", `/data/a "b"\c.yaml`},
			Environment:      map[string]string{"OPC_DEBUG": `x"y`, "A_FIRST": "line1\nline2 { }"},
			MemoryLimitBytes: 1024,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(Equal("#!/command/execlineb -P\n" +
			"if -n -t { test -e down }\n" +
			"export A_FIRST \"line1\nline2 { }\"\n" +
			"export OPC_DEBUG \"x\\\"y\"\n" +
			"s6-softlimit -m 1024\n" +
			"foreground { s6-svwait -u log }\n" +
			"fdmove -c 2 1\n" +
			"\"/usr/local/bin/benthos\" \"-c\" \"/data/a \\\"b\\\"\\\\c.yaml\"\n"))
	})

	It("sets no memory limit when the limit is 0", func() {
		script, err := s6.RunScript(s6.RunScriptConfig{Command: []string{"benthos"}})

		Expect(err).NotTo(HaveOccurred())
		Expect(script).NotTo(ContainSubstring("s6-softlimit"))
	})

	DescribeTable("refuses an environment name that execline would read as something else",
		func(name string) {
			_, err := s6.RunScript(s6.RunScriptConfig{Command: []string{"benthos"}, Environment: map[string]string{name: "1"}})

			Expect(err).To(MatchError(s6.ErrEnvironmentName))
		},
		Entry("a space", "A B"),
		Entry("a leading digit", "1A"),
		Entry("an equals sign", "A=B"),
		Entry("a brace", "}"),
		Entry("an empty name", ""),
	)

	It("refuses a value with a NUL byte, which no process argument can carry", func() {
		_, err := s6.RunScript(s6.RunScriptConfig{Command: []string{"benthos", "a\x00b"}})

		Expect(err).To(MatchError(s6.ErrScriptValue))
	})

	It("refuses an empty command", func() {
		_, err := s6.RunScript(s6.RunScriptConfig{})

		Expect(err).To(MatchError(s6.ErrEmptyCommand))
	})
})

var _ = Describe("The log run script", func() {
	library := s6.NewLibraryProvider(s6.Paths{LogRoot: "/test/logs"}).Library("test")

	It("runs s6-log on the log directory under the handle's own log root and has no guard", func() {
		name, err := s6.NewServiceName("benthos-a")
		Expect(err).NotTo(HaveOccurred())

		script, err := library.LogRunScript(name, 1024)

		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(Equal("#!/command/execlineb -P\n" +
			"fdmove -c 2 1\n" +
			"foreground { mkdir -p \"/test/logs/benthos-a\" }\n" +
			"s6-log n20 s1024 T \"/test/logs/benthos-a\"\n"))
	})

	It("leaves the file size to s6-log when it is 0", func() {
		name, err := s6.NewServiceName("benthos-a")
		Expect(err).NotTo(HaveOccurred())

		script, err := library.LogRunScript(name, 0)

		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(ContainSubstring("s6-log n20 T \"/test/logs/benthos-a\"\n"))
	})

	DescribeTable("refuses a file size that s6-log would not accept",
		func(size int64) {
			name, err := s6.NewServiceName("benthos-a")
			Expect(err).NotTo(HaveOccurred())

			_, err = library.LogRunScript(name, size)

			Expect(err).To(MatchError(s6.ErrLogFileSize))
		},
		Entry("a negative size", int64(-1)),
		Entry("one byte above s6-log's largest size", int64(268435456)),
		Entry("a size that does not fit 32 bits", int64(5000000000)),
	)

	It("accepts s6-log's largest file size", func() {
		name, err := s6.NewServiceName("benthos-a")
		Expect(err).NotTo(HaveOccurred())

		script, err := library.LogRunScript(name, 268435455)

		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(ContainSubstring(" s268435455 "))
	})

	It("refuses the zero ServiceName", func() {
		_, err := library.LogRunScript(s6.ServiceName{}, 0)

		Expect(err).To(MatchError(s6.ErrNameZero))
	})
})
