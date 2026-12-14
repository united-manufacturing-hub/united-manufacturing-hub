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

const actionResultOnceType = "result-once-action"

type actionResultOnceCollection struct {
	startedAt time.Time
	history   []deps.ActionResult
}

func (c actionResultOnceCollection) holdsResult() bool {
	for _, result := range c.history {
		if result.ActionType == actionResultOnceType {
			return true
		}
	}

	return false
}

var _ = Describe("An action's result and the observations around its finish", func() {
	It("appears exactly once, in the observation the gate opens on, when a collection starts while the result is recorded", func() {
		s, workerCtx := newInternalGateWorker()
		workerCtx.actionGate.arm(actionResultOnceType)

		result := deps.ActionResult{Timestamp: time.Now(), ActionType: actionResultOnceType, Success: true}

		workerCtx.actionGate.mu.Lock()

		recorded := make(chan struct{})

		go func() {
			defer GinkgoRecover()

			workerCtx.actionGate.recordResult(result)
			close(recorded)
		}()

		time.Sleep(20 * time.Millisecond)

		concurrent := make(chan actionResultOnceCollection, 1)

		go func() {
			defer GinkgoRecover()

			startedAt, history := workerCtx.actionGate.startCollection()
			concurrent <- actionResultOnceCollection{startedAt: startedAt, history: history}
		}()

		time.Sleep(20 * time.Millisecond)
		workerCtx.actionGate.mu.Unlock()

		Eventually(recorded).Should(BeClosed())

		collections := []actionResultOnceCollection{<-concurrent}

		for range 3 {
			time.Sleep(time.Millisecond)

			startedAt, history := workerCtx.actionGate.startCollection()
			collections = append(collections, actionResultOnceCollection{startedAt: startedAt, history: history})
		}

		holding := 0
		gateOpenedOn := -1

		for index, collection := range collections {
			if collection.holdsResult() {
				holding++
			}

			if gateOpenedOn == -1 && !s.actionGateBlocks(workerCtx, collection.startedAt) {
				gateOpenedOn = index
			}
		}

		Expect(holding).To(Equal(1), "the result is not in exactly one observation")
		Expect(gateOpenedOn).NotTo(Equal(-1), "the gate never opened")
		Expect(collections[gateOpenedOn].holdsResult()).To(BeTrue(),
			"the observation the gate opens on lacks the finished action's result")
	})
})
