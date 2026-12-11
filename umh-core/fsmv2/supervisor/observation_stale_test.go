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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
)

const (
	staleProbeRegisteredWorkerType   = "stale-probe-registered"
	staleProbeSlowWorkerType         = "stale-probe-slow"
	staleProbeUnregisteredWorkerType = "stale-probe-unregistered"
	staleProbeRegisteredInterval     = 2 * time.Second
	staleProbeSlowInterval           = 5 * time.Second
)

// supervisorWithObservationAge returns a supervisor of the given worker type
// whose single worker last collected an observation the given age ago.
func supervisorWithObservationAge(workerType string, observationAge time.Duration) *Supervisor[*TestObservedState, *TestDesiredState] {
	supervisor := NewSupervisor[*TestObservedState, *TestDesiredState](Config{
		WorkerType: workerType,
		Store:      CreateTestTriangularStoreForWorkerType(workerType),
		Logger:     deps.NewNopFSMLogger(),
	})

	supervisor.workers["probe"] = &WorkerContext[*TestObservedState, *TestDesiredState]{
		mu:                         supervisor.lockManager.NewLock(lockNameWorkerContextMu, lockLevelWorkerContextMu),
		collector:                  &collection.Collector[*TestObservedState]{},
		lastObservationCollectedAt: time.Now().Add(-observationAge),
	}

	return supervisor
}

var _ = Describe("IsObservationStale", func() {
	BeforeEach(func() {
		fsmv2.RegisterObservationInterval(staleProbeRegisteredWorkerType, staleProbeRegisteredInterval)
		fsmv2.RegisterObservationInterval(staleProbeSlowWorkerType, staleProbeSlowInterval)
	})

	Context("for a worker type with a registered observation interval", func() {
		It("reports an observation within the maximum observation age as fresh", func() {
			supervisor := supervisorWithObservationAge(staleProbeRegisteredWorkerType, 2*staleProbeRegisteredInterval)

			Expect(supervisor.IsObservationStale()).To(BeFalse())
		})

		It("reports an observation older than the maximum observation age as stale, although it is younger than the default stale threshold", func() {
			observationAge := fsmv2.MaxObservationAge(staleProbeRegisteredInterval) + staleProbeRegisteredInterval/2
			Expect(observationAge).To(BeNumerically("<", DefaultStaleThreshold))

			supervisor := supervisorWithObservationAge(staleProbeRegisteredWorkerType, observationAge)

			Expect(supervisor.IsObservationStale()).To(BeTrue())
		})
	})

	Context("for a worker type whose maximum observation age exceeds the default stale threshold", func() {
		It("reports an observation younger than the default stale threshold as fresh", func() {
			supervisor := supervisorWithObservationAge(staleProbeSlowWorkerType, DefaultStaleThreshold-time.Second)

			Expect(supervisor.IsObservationStale()).To(BeFalse())
		})

		It("reports an observation older than the default stale threshold as stale", func() {
			Expect(fsmv2.MaxObservationAge(staleProbeSlowInterval)).To(BeNumerically(">", DefaultStaleThreshold+time.Second))

			supervisor := supervisorWithObservationAge(staleProbeSlowWorkerType, DefaultStaleThreshold+time.Second)

			Expect(supervisor.IsObservationStale()).To(BeTrue())
		})
	})

	Context("for a worker type without a registered observation interval", func() {
		It("reports an observation one default interval inside the maximum observation age as fresh", func() {
			observationAge := fsmv2.MaxObservationAge(fsmv2.DefaultObservationInterval) - fsmv2.DefaultObservationInterval
			supervisor := supervisorWithObservationAge(staleProbeUnregisteredWorkerType, observationAge)

			Expect(supervisor.IsObservationStale()).To(BeFalse())
		})

		It("reports an observation older than the default interval's maximum observation age as stale, although it is younger than the default stale threshold", func() {
			observationAge := fsmv2.MaxObservationAge(fsmv2.DefaultObservationInterval) + fsmv2.DefaultObservationInterval/2
			Expect(observationAge).To(BeNumerically("<", DefaultStaleThreshold))

			supervisor := supervisorWithObservationAge(staleProbeUnregisteredWorkerType, observationAge)

			Expect(supervisor.IsObservationStale()).To(BeTrue())
		})
	})
})
