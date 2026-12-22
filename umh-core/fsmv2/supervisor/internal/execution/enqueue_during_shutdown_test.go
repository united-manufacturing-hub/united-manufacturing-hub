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

package execution_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/execution"
)

const (
	enqueueDuringShutdownRounds      = 200
	enqueueDuringShutdownEnqueuers   = 8
	enqueueDuringShutdownWorkerCount = 32
)

var enqueueDuringShutdownAction = &testAction{execute: func(context.Context) error { return nil }}

var enqueueDuringShutdownActionCounter atomic.Int64

func enqueueUntilShutdownReturned(executor *execution.ActionExecutor, firstEnqueue *sync.WaitGroup, shutdownReturned *atomic.Bool, closedQueueSends *atomic.Int64) {
	defer func() {
		if recovered := recover(); recovered != nil {
			closedQueueSends.Add(1)
		}
	}()

	firstEnqueued := false

	for !shutdownReturned.Load() {
		actionID := fmt.Sprintf("enqueue-during-shutdown-%d", enqueueDuringShutdownActionCounter.Add(1))

		_ = executor.EnqueueAction(actionID, enqueueDuringShutdownAction, nil)

		if !firstEnqueued {
			firstEnqueued = true

			firstEnqueue.Done()
		}
	}
}

var _ = Describe("EnqueueAction while Shutdown runs", func() {
	It("never sends on the closed action queue", func() {
		closedQueueSends := atomic.Int64{}

		for range enqueueDuringShutdownRounds {
			executor := execution.NewActionExecutor(enqueueDuringShutdownWorkerCount, "test-supervisor", testIdentity, deps.NewNopFSMLogger())
			executor.Start(context.Background())

			firstEnqueue := sync.WaitGroup{}
			firstEnqueue.Add(enqueueDuringShutdownEnqueuers)

			shutdownReturned := atomic.Bool{}

			enqueuers := sync.WaitGroup{}
			for range enqueueDuringShutdownEnqueuers {
				enqueuers.Go(func() { enqueueUntilShutdownReturned(executor, &firstEnqueue, &shutdownReturned, &closedQueueSends) })
			}

			firstEnqueue.Wait()

			executor.Shutdown()
			shutdownReturned.Store(true)

			enqueuers.Wait()
		}

		Expect(closedQueueSends.Load()).To(BeZero(), "an EnqueueAction sent on the action queue after Shutdown closed it")
	})
})
