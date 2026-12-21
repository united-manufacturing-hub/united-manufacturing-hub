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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

var _ = Describe("A supervisor that shuts down", func() {
	It("drops the re-adds that a restart left pending", func() {
		const workerID = "shutdown-readd-worker"

		sup := NewSupervisor[*TestObservedState, *TestDesiredState](Config{
			WorkerType: "shutdownreadd",
			Store:      CreateTestTriangularStoreForWorkerType("shutdownreadd"),
			Logger:     deps.NewNopFSMLogger(),
		})
		sup.TestMarkAsStarted()

		sup.mu.Lock()
		sup.pendingReAdds[workerID] = pendingReAdd{since: time.Now(), identity: deps.Identity{ID: workerID}}
		sup.mu.Unlock()

		sup.Shutdown()

		Expect(sup.reAddPending(workerID)).To(BeFalse())
	})
})
