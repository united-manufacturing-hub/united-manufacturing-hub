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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

var _ = Describe("NewServiceName", func() {
	DescribeTable("accepts FSMv1's character set up to 251 characters",
		func(name string) {
			serviceName, err := s6.NewServiceName(name)
			Expect(err).NotTo(HaveOccurred())
			Expect(serviceName.String()).To(Equal(name))
		},
		Entry("a benthos flow", "benthos-dataflow-flow_1"),
		Entry("upper case and digits", "Benthos-0123456789"),
		Entry("251 characters", strings.Repeat("a", 251)),
	)

	DescribeTable("refuses",
		func(name string, reason error) {
			_, err := s6.NewServiceName(name)
			Expect(err).To(MatchError(reason))
		},
		Entry("an empty name", "", s6.ErrNameEmpty),
		Entry("a leading dot", ".benthos-flow", s6.ErrNameLeadingDot),
		Entry("a slash", "benthos/../flow", s6.ErrNameCharacter),
		Entry("a dot inside", "benthos.flow", s6.ErrNameCharacter),
		Entry("a space", "benthos flow", s6.ErrNameCharacter),
		Entry("a NUL byte", "benthos\x00flow", s6.ErrNameCharacter),
		Entry("a non-ASCII letter", "benthos-ä", s6.ErrNameCharacter),
		Entry("252 characters", strings.Repeat("a", 252), s6.ErrNameTooLong),
	)

	It("makes a valid ServiceName, and the zero ServiceName is not valid", func() {
		serviceName, err := s6.NewServiceName("benthos-flow")
		Expect(err).NotTo(HaveOccurred())
		Expect(serviceName.IsValid()).To(BeTrue())
		Expect(s6.ServiceName{}.IsValid()).To(BeFalse())
	})
})

var _ = Describe("NewFileName", func() {
	It("accepts one path segment", func() {
		fileName, err := s6.NewFileName("benthos.yaml")
		Expect(err).NotTo(HaveOccurred())
		Expect(fileName.String()).To(Equal("benthos.yaml"))
	})

	DescribeTable("refuses",
		func(name string) {
			_, err := s6.NewFileName(name)
			Expect(err).To(MatchError(s6.ErrFileName))
		},
		Entry("an empty name", ""),
		Entry("a dot", "."),
		Entry("two dots", ".."),
		Entry("a slash", "config/benthos.yaml"),
		Entry("a leading slash", "/etc"),
		Entry("a NUL byte", "run\x00"),
	)
})

var _ = Describe("Dir.Path", func() {
	DescribeTable("joins one subdirectory of the fixed list with a file name",
		func(dir s6.Dir, want string) {
			path, err := dir.Path(mustFileName("run"))
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal(want))
		},
		Entry("the service directory", s6.DirService, "run"),
		Entry("log", s6.DirLog, "log/run"),
		Entry("config", s6.DirConfig, "config/run"),
		Entry("data", s6.DirData, "data/run"),
		Entry("supervise", s6.DirSupervise, "supervise/run"),
		Entry("log/supervise", s6.DirLogSupervise, "log/supervise/run"),
	)

	It("refuses a FileName that NewFileName did not create", func() {
		_, err := s6.DirLog.Path(s6.FileName{})
		Expect(err).To(MatchError(s6.ErrFileName))
	})

	It("refuses a Dir outside the fixed list", func() {
		_, err := s6.Dir(255).Path(mustFileName("run"))
		Expect(err).To(MatchError(s6.ErrDir))
	})
})

func mustFileName(name string) s6.FileName {
	fileName, err := s6.NewFileName(name)
	Expect(err).NotTo(HaveOccurred())

	return fileName
}
