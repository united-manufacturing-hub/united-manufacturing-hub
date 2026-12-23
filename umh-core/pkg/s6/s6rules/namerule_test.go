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

var _ = Describe("FollowsNameRule", func() {
	DescribeTable("accepts benthos services and refuses every other service",
		func(serviceName string, follows bool) {
			Expect(s6rules.FollowsNameRule(serviceName)).To(Equal(follows))
		},
		Entry("a benthos service", "benthos-flow", true),
		Entry("a benthos service whose name only begins like a monitor's", "benthos-monitoring", true),
		Entry("a benthos monitor", "benthos-monitor-flow", false),
		Entry("redpanda", "redpanda", false),
		Entry("umh-core", "umh-core", false),
		Entry("benthos without a flow", "benthos", false),
		Entry("benthos inside the name", "my-benthos-flow", false),
		Entry("an empty name", "", false),
	)
})
