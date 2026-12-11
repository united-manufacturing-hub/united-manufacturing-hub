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

package generator_test

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/generator"
	fsmv2historian "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/historian"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/historian/timescalemetrics"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type historianObservation = fsmv2.Observation[simple.Status[fsmv2historian.TimescaleStatus]]

// historianStore serves one historian observation. A nil observation reads as
// persistence.ErrNotFound, and err replaces the read.
type historianStore struct {
	obs *historianObservation
	err error
}

func (s *historianStore) LoadObservedTyped(_ context.Context, workerType, id string, result interface{}) error {
	if workerType != fsmv2historian.Ref.WorkerType || id != config.ChildID(fsmv2historian.Ref.Name) {
		return errors.New("historianStore: unexpected ref " + workerType + "/" + id)
	}

	if s.err != nil {
		return s.err
	}

	if s.obs == nil {
		return persistence.ErrNotFound
	}

	out, ok := result.(*historianObservation)
	if !ok {
		return errors.New("historianStore: unexpected result type")
	}

	*out = *s.obs

	return nil
}

// LoadDesiredTyped reports that no desired state is saved.
func (*historianStore) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

var _ = Describe("HistorianFromFSMv2", func() {
	var (
		log  *zap.SugaredLogger
		logs *observer.ObservedLogs
	)

	BeforeEach(func() {
		core, observed := observer.New(zap.WarnLevel)
		log = zap.New(core).Sugar()
		logs = observed
	})

	useStore := func(store *historianStore) {
		previous := fsmv2client.GetClient()

		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(dynamicchildren.NewWriter(), store))
		DeferCleanup(func() { fsmv2client.SetClient(previous) })
	}

	observationOf := func(collectedAt time.Time, result fsmv2historian.TimescaleStatus, degraded bool) *historianObservation {
		return &historianObservation{
			CollectedAt: collectedAt,
			Status: simple.Status[fsmv2historian.TimescaleStatus]{
				Result:   result,
				Reason:   "last poll",
				Degraded: degraded,
			},
		}
	}

	observationAt := func(collectedAt time.Time, degraded bool) *historianObservation {
		if degraded {
			return observationOf(collectedAt, unreachableCheckResult, true)
		}

		return observationOf(collectedAt, healthyCheckResult, false)
	}

	It("reports an active historian for a fresh healthy observation", func() {
		useStore(&historianStore{obs: observationAt(time.Now(), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Health.Category).To(Equal(models.Active))
		Expect(result.Timescale.Health.Message).To(Equal("last poll"))
		Expect(result.Timescale.Host).To(Equal("timescale"))
		Expect(result.Timescale.Reachable).To(HaveValue(BeTrue()))
		Expect(result.Timescale.Auth).To(HaveValue(Equal(models.TimescaleAuthValid)))
		Expect(result.Timescale.Latency).To(HaveValue(Equal(observedLatencyMilliseconds)))
	})

	It("reports a degraded historian for a fresh degraded observation", func() {
		useStore(&historianStore{obs: observationAt(time.Now(), true)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Health.Category).To(Equal(models.Degraded))
		Expect(result.Timescale.Health.Message).To(Equal("last poll"))
		Expect(result.Timescale.Reachable).To(HaveValue(BeFalse()),
			"a fresh check that found the database down is a result, not an unknown")
		Expect(result.Timescale.Auth).To(HaveValue(Equal(models.TimescaleAuthUnknown)))
	})

	It("reports a stale observation as degraded, whatever its last verdict", func() {
		useStore(&historianStore{obs: observationAt(time.Now().Add(-time.Minute), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Health.Category).To(Equal(models.Degraded))
		Expect(result.Timescale.Health.Message).To(ContainSubstring(fsmv2.MaxObservationAge(fsmv2historian.PollInterval).String()))
	})

	It("omits the check result of a stale observation and keeps its target", func() {
		useStore(&historianStore{obs: observationAt(time.Now().Add(-time.Minute), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Reachable).To(BeNil(),
			"the monitor stopped reporting, so nobody checked whether the database answers")
		Expect(result.Timescale.Auth).To(BeNil())
		Expect(result.Timescale.Latency).To(BeNil())
		Expect(result.Timescale.Host).To(Equal("timescale"))
		Expect(result.Timescale.Port).To(Equal(uint16(5432)))
	})

	It("omits the latency of a fresh check that did not measure one", func() {
		useStore(&historianStore{obs: observationAt(time.Now(), true)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Latency).To(BeNil(),
			"the check measures latency only when the query succeeds, so 0 would be a number nobody read")
	})

	It("omits the latency of a rejected login but keeps that the server answered", func() {
		useStore(&historianStore{obs: observationOf(time.Now(), rejectedLoginCheckResult, true)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Reachable).To(HaveValue(BeTrue()))
		Expect(result.Timescale.Auth).To(HaveValue(Equal(models.TimescaleAuthInvalid)))
		Expect(result.Timescale.Latency).To(BeNil(),
			"the server answered, but the query did not run, so no latency was measured")
	})

	It("reports an observation just inside the maximum observation age as active", func() {
		observationAge := fsmv2.MaxObservationAge(fsmv2historian.PollInterval) - fsmv2historian.PollInterval/2
		useStore(&historianStore{obs: observationAt(time.Now().Add(-observationAge), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Health.Category).To(Equal(models.Active))
	})

	It("reports an observation older than the maximum observation age as stale", func() {
		observationAge := fsmv2.MaxObservationAge(fsmv2historian.PollInterval) + fsmv2historian.PollInterval/2
		useStore(&historianStore{obs: observationAt(time.Now().Add(-observationAge), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.Health.Category).To(Equal(models.Degraded))
		Expect(result.Timescale.Health.Message).To(ContainSubstring(fsmv2.MaxObservationAge(fsmv2historian.PollInterval).String()))
	})

	It("omits the section when nothing is stored", func() {
		useStore(&historianStore{})

		Expect(generator.HistorianFromFSMv2(context.Background(), log)).To(BeNil())
		Expect(logs.Len()).To(Equal(0))
	})

	It("omits the section when the historian monitor was removed", func() {
		deletedAt := time.Now().Add(-time.Second)
		removed := observationAt(time.Now(), false)
		removed.DeletedAt = &deletedAt
		useStore(&historianStore{obs: removed})

		Expect(generator.HistorianFromFSMv2(context.Background(), log)).To(BeNil())
		Expect(logs.Len()).To(Equal(0))
	})

	It("omits the section and logs once when the read fails", func() {
		useStore(&historianStore{err: errors.New("store down")})

		Expect(generator.HistorianFromFSMv2(context.Background(), log)).To(BeNil())
		Expect(logs.Len()).To(Equal(1))
	})

	It("reports the database figures the monitor read, a job count of zero included", func() {
		observation := observationAt(time.Now(), false)
		observation.Status.Result.Summary = &timescalemetrics.Summary{TableNames: []string{"value_bench"}}
		observation.Status.Result.DatabaseOccupiedDiskBytes = &readDatabaseBytes
		useStore(&historianStore{obs: observation})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.TableNames).To(ConsistOf("value_bench"))
		Expect(result.Timescale.JobCount).To(HaveValue(BeZero()))
		Expect(result.Timescale.FailedJobCount).To(HaveValue(BeZero()))
		Expect(result.Timescale.DatabaseOccupiedDiskBytes).To(Equal(readDatabaseBytes))
	})

	It("omits the database figures of a stale observation", func() {
		observation := observationAt(time.Now().Add(-time.Minute), false)
		observation.Status.Result.Summary = &timescalemetrics.Summary{TableNames: []string{"value_bench"}}
		observation.Status.Result.DatabaseOccupiedDiskBytes = &readDatabaseBytes
		useStore(&historianStore{obs: observation})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.TableNames).To(BeNil(),
			"the monitor stopped reporting, so the figures it read last may no longer hold")
		Expect(result.Timescale.JobCount).To(BeNil())
		Expect(result.Timescale.DatabaseOccupiedDiskBytes).To(BeZero())
	})

	It("omits the database figures the monitor has not read", func() {
		useStore(&historianStore{obs: observationAt(time.Now(), false)})

		result := generator.HistorianFromFSMv2(context.Background(), log)

		Expect(result).NotTo(BeNil())
		Expect(result.Timescale.TableNames).To(BeNil())
		Expect(result.Timescale.Versions).To(BeNil())
		Expect(result.Timescale.JobCount).To(BeNil(),
			"a count nobody read is unknown, and sending it as 0 shows the user a number")
		Expect(result.Timescale.FailedJobCount).To(BeNil())
		Expect(result.Timescale.DatabaseOccupiedDiskBytes).To(BeZero())
	})
})

var readDatabaseBytes int64 = 900_000_000

const observedLatencyMilliseconds = 12.5

var (
	healthyCheckResult = fsmv2historian.TimescaleStatus{
		Host:      "timescale",
		Port:      5432,
		Reachable: true,
		Auth:      models.TimescaleAuthValid,
		LatencyMs: observedLatencyMilliseconds,
	}
	// a network fault: nothing answered, so auth is unverified and no latency was measured
	unreachableCheckResult = fsmv2historian.TimescaleStatus{
		Host: "timescale",
		Port: 5432,
		Auth: models.TimescaleAuthUnknown,
	}
	// the server answered and refused the credentials, so the query never ran
	rejectedLoginCheckResult = fsmv2historian.TimescaleStatus{
		Host:      "timescale",
		Port:      5432,
		Reachable: true,
		Auth:      models.TimescaleAuthInvalid,
	}
)
