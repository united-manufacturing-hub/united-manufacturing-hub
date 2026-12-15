// Copyright 2026 UMH Systems GmbH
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

package actions_test

import (
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/actions"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// startConsumingOutboundMessages runs actions.ConsumeOutboundMessages in a
// background goroutine that appends every reply to messages, and returns a
// channel that closes once that goroutine has stopped, which happens after
// outboundChannel is closed.
//
// Specs clean up by closing outboundChannel and then receiving from the
// returned channel. Reading outboundChannel themselves instead would race the
// consumer for the last reply and can block forever. Waiting for the consumer
// to exit also keeps it from appending to messages after the next spec has
// reset them. A panic in the consumer fails the running spec instead of
// crashing the whole test binary.
func startConsumingOutboundMessages(outboundChannel chan *models.UMHMessage, messages *[]*models.UMHMessage, messagesMutex *sync.Mutex) <-chan struct{} {
	consumerDone := make(chan struct{})

	go func() {
		defer close(consumerDone)
		defer GinkgoRecover()

		actions.ConsumeOutboundMessages(outboundChannel, messages, messagesMutex, true)
	}()

	return consumerDone
}

// capturedMessageCount returns how many replies the consumer has captured so far.
func capturedMessageCount(messages *[]*models.UMHMessage, messagesMutex *sync.Mutex) int {
	messagesMutex.Lock()
	defer messagesMutex.Unlock()

	return len(*messages)
}

// capturedMessage returns the captured reply at index and fails the spec if
// the consumer has not captured that many replies yet.
func capturedMessage(messages *[]*models.UMHMessage, messagesMutex *sync.Mutex, index int) *models.UMHMessage {
	GinkgoHelper()

	messagesMutex.Lock()
	defer messagesMutex.Unlock()

	Expect(len(*messages)).To(BeNumerically(">", index), "expected a captured reply at index %d", index)

	return (*messages)[index]
}
