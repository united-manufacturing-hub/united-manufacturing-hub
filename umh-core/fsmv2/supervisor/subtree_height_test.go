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

package supervisor_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

var _ = Describe("calculateSubtreeHeight", func() {
	newBareSupervisor := func() *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState] {
		return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType: "heighttest",
			Store:      supervisor.CreateTestTriangularStore(),
			Logger:     deps.NewNopFSMLogger(),
		})
	}

	link := func(parent, child *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState], name string) {
		parent.TestLinkChild(name, child)
	}

	It("returns 1 for a supervisor with no children", func() {
		Expect(newBareSupervisor().TestCalculateSubtreeHeight()).To(Equal(1))
	})

	It("takes the max over sibling subtrees, not the sum", func() {
		root := newBareSupervisor()
		tall := newBareSupervisor()
		tallLeaf := newBareSupervisor()
		short := newBareSupervisor()

		link(tall, tallLeaf, "leaf")
		link(root, tall, "tall")
		link(root, short, "short")

		Expect(root.TestCalculateSubtreeHeight()).To(Equal(3))
	})
})
