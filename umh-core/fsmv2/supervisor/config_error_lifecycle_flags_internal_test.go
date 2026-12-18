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
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
)

var _ = Describe("The lifecycle flags a tick on a config error reads", func() {
	It("carry the deletion mark of a worker whose stored desired state lacks it", func() {
		const (
			workerType = "configerrordeleted"
			workerID   = "config-error-deleted"
		)

		ctx := context.Background()
		store := CreateTestTriangularStoreForWorkerType(workerType)
		sup := NewSupervisor[*TestObservedState, *TestDesiredState](Config{
			WorkerType: workerType,
			Store:      store,
			Logger:     deps.NewNopFSMLogger(),
		})

		storedBeforeTheMark := persistence.Document{"id": workerID, FieldShutdownRequested: false}
		_, err := store.SaveDesired(ctx, workerType, workerID, storedBeforeTheMark)
		Expect(err).NotTo(HaveOccurred())

		sup.MarkDeleted()

		flags := sup.loadStoredLifecycleFlags(ctx, workerID)
		Expect(flags[FieldDeleted]).To(BeTrue(), "the flags omit the deletion mark")
		Expect(flags[FieldShutdownRequested]).To(BeTrue(), "the flags omit the stop a deletion implies")
	})
})
