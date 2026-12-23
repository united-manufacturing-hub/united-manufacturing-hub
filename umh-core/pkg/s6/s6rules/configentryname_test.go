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

package s6rules_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6rules"
)

var _ = Describe("ParseConfigEntryName", func() {
	DescribeTable("returns the type, entry and role that the config entry name was built from",
		func(configEntryName string, want s6rules.ConfigEntryName) {
			parsed, ok := s6rules.ParseConfigEntryName(configEntryName)
			Expect(ok).To(BeTrue())
			Expect(parsed).To(Equal(want))
		},
		Entry("a data flow", s6rules.DataFlowConfigEntryName("flow"),
			s6rules.ConfigEntryName{Type: s6rules.TypeDataFlow, Entry: "flow"}),
		Entry("a bridge's read flow", s6rules.ProtocolConverterConfigEntryName("bridge", s6rules.RoleRead),
			s6rules.ConfigEntryName{Type: s6rules.TypeProtocolConverter, Entry: "bridge", Role: s6rules.RoleRead}),
		Entry("a bridge's write flow", s6rules.ProtocolConverterConfigEntryName("bridge", s6rules.RoleWrite),
			s6rules.ConfigEntryName{Type: s6rules.TypeProtocolConverter, Entry: "bridge", Role: s6rules.RoleWrite}),
		Entry("a stream processor", s6rules.StreamProcessorConfigEntryName("processor"),
			s6rules.ConfigEntryName{Type: s6rules.TypeStreamProcessor, Entry: "processor"}),
		Entry("an internal benthos", s6rules.InternalBenthosConfigEntryName("internal"),
			s6rules.ConfigEntryName{Type: s6rules.TypeInternalBenthos, Entry: "internal"}),
		Entry("the topic browser", s6rules.TopicBrowserConfigEntryName(),
			s6rules.ConfigEntryName{Type: s6rules.TypeTopicBrowser}),
	)

	DescribeTable("refuses",
		func(configEntryName string) {
			_, ok := s6rules.ParseConfigEntryName(configEntryName)
			Expect(ok).To(BeFalse())
		},
		Entry("an empty config entry name", ""),
		Entry("an unknown type", "redpanda/flow"),
		Entry("an unknown type with a role", "redpanda/flow/read"),
		Entry("a data flow without an entry", "dataFlow"),
		Entry("a data flow with an empty entry", s6rules.DataFlowConfigEntryName("")),
		Entry("a data flow with a role", "dataFlow/flow/read"),
		Entry("a bridge without a role", "protocolConverter/bridge"),
		Entry("a bridge with an empty entry", s6rules.ProtocolConverterConfigEntryName("", s6rules.RoleRead)),
		Entry("a bridge with an unknown role", s6rules.ProtocolConverterConfigEntryName("bridge", "other")),
		Entry("a bridge with an empty role", s6rules.ProtocolConverterConfigEntryName("bridge", "")),
		Entry("a bridge with a fourth part", "protocolConverter/bridge/read/more"),
		Entry("the topic browser with an entry", "topicBrowser/entry"),
	)
})
