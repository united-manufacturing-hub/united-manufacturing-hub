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

package supervisor

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
)

var _ = Describe("planChildren", func() {
	rendered := []config.ChildSpec{{Name: "child1", WorkerType: "treechild", Enabled: true}}
	renderedNone := []config.ChildSpec{}
	listedInDesiredState := []config.ChildSpec{{Name: "yaml-child", WorkerType: "treechild", Enabled: true}}

	DescribeTable("decides what one tick does with the children",
		func(deleted bool, awaitingFirstNext bool, specs []config.ChildSpec, want childrenPlan) {
			Expect(planChildren(deleted, awaitingFirstNext, specs)).To(Equal(want))
		},
		Entry("a deleted supervisor deletes every child it rendered", true, false, rendered, childrenPlan{specs: nil}),
		Entry("a deleted supervisor deletes every child before a replacement worker's first Next", true, true, listedInDesiredState, childrenPlan{specs: nil}),
		Entry("a worker that rendered children runs them", false, false, rendered, childrenPlan{specs: rendered}),
		Entry("a worker that rendered no children deletes them", false, false, renderedNone, childrenPlan{specs: renderedNone}),
		Entry("a worker removed for good this tick deletes them", false, false, nil, childrenPlan{specs: nil}),
		Entry("a replacement worker before its first Next leaves them unchanged", false, true, nil, childrenPlan{unchanged: true}),
		Entry("a replacement worker before its first Next leaves them unchanged although its desired state lists children", false, true, listedInDesiredState, childrenPlan{unchanged: true}),
		Entry("a worker added for the first time runs the children its desired state lists before its first Next", false, false, listedInDesiredState, childrenPlan{specs: listedInDesiredState}),
		Entry("a worker that renders none runs the children its desired state lists", false, false, listedInDesiredState, childrenPlan{specs: listedInDesiredState}),
	)
})
