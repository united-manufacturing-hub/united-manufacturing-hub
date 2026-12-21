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

package container_monitor_test

import (
	"context"
	"errors"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	fsmv2memory "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/memory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/memoryhealth"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/container_monitor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
)

type memoryWorkerStatus = simple.Status[fsmv2memory.MemoryStatus]

type memoryStubStateReader struct {
	observation *fsmv2.Observation[memoryWorkerStatus]
	err         error
}

func (s *memoryStubStateReader) LoadObservedTyped(_ context.Context, _, _ string, result interface{}) error {
	if s.err != nil {
		return s.err
	}

	if s.observation == nil {
		return errors.New("memoryStubStateReader: no staged observation")
	}

	out, ok := result.(*fsmv2.Observation[memoryWorkerStatus])
	if !ok {
		return errors.New("memoryStubStateReader: unexpected result type")
	}

	*out = *s.observation

	return nil
}

// LoadDesiredTyped reports that no desired state is saved.
func (*memoryStubStateReader) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

type recordedWarning struct {
	Feature deps.Feature
	Message string
}

type warningRecorder struct {
	deps.FSMLogger

	warnings *[]recordedWarning
}

func (r warningRecorder) SentryWarn(feature deps.Feature, _ string, msg string, _ ...deps.Field) {
	*r.warnings = append(*r.warnings, recordedWarning{Feature: feature, Message: msg})
}

var (
	healthyWorkerMemory = fsmv2memory.MemoryStatus{
		Source:       memoryhealth.SourceCgroupLimit,
		AvgUsedBytes: 500,
		TotalBytes:   1000,
		Verdict:      resourcehealth.Verdict{State: resourcehealth.StateHealthy},
		Details:      memoryhealth.Details{AvgUsedFraction: 0.5, UsedRingActive: true, ContainerUsageReadable: true},
		Message:      "worker says normal",
	}
	criticalWorkerMemory = fsmv2memory.MemoryStatus{
		Source:       memoryhealth.SourceCgroupLimit,
		AvgUsedBytes: 900,
		TotalBytes:   1000,
		Verdict: resourcehealth.Verdict{
			State:  resourcehealth.StateDegraded,
			Causes: []resourcehealth.Cause{{Kind: memoryhealth.CauseKindContainerLimitFull, Value: 0.9}},
		},
		Details: memoryhealth.Details{AvgUsedFraction: 0.9, UsedRingActive: true, ContainerUsageReadable: true},
		Message: "worker says critical",
	}
	unreadableCgroupWorkerMemory = fsmv2memory.MemoryStatus{
		Source:     memoryhealth.SourceHostFallbackCgroupUnreadable,
		TotalBytes: 2000,
		Verdict:    resourcehealth.Verdict{State: resourcehealth.StateHealthy},
		Details: memoryhealth.Details{
			ContainerUsageReadable: false,
			AvgHostUsedFraction:    0.25,
			HostTotalBytes:         2000,
			HostRingActive:         true,
		},
		Message: "worker says normal on the machine",
	}
	unmeasuredWorkerMemory = fsmv2memory.MemoryStatus{
		Source:       memoryhealth.SourceCgroupLimit,
		AvgUsedBytes: 500,
		TotalBytes:   1000,
		Verdict:      resourcehealth.Verdict{State: resourcehealth.StateHealthy},
		Details:      memoryhealth.Details{},
		Message:      "worker says not measured",
	}
)

func healthyStatus() memoryWorkerStatus {
	return memoryWorkerStatus{Result: healthyWorkerMemory, Reason: healthyWorkerMemory.Message}
}

func criticalStatus() memoryWorkerStatus {
	return memoryWorkerStatus{Result: criticalWorkerMemory, Degraded: true, Reason: criticalWorkerMemory.Message}
}

func freshObservation(status memoryWorkerStatus) *fsmv2.Observation[memoryWorkerStatus] {
	return observationAged(status, 0)
}

func observationAged(status memoryWorkerStatus, age time.Duration) *fsmv2.Observation[memoryWorkerStatus] {
	return &fsmv2.Observation[memoryWorkerStatus]{CollectedAt: time.Now().Add(-age), Status: status}
}

func publishMemoryClient(stub *memoryStubStateReader) {
	writer := dynamicchildren.NewWriter()
	Expect(writer.Upsert(fsmv2memory.Ref, map[string]any{})).To(Succeed())

	previous := fsmv2client.GetClient()

	fsmv2client.SetClient(fsmv2client.NewFSMv2Client(writer, stub))
	DeferCleanup(func() { fsmv2client.SetClient(previous) })
}

func clearMemoryClient() {
	previous := fsmv2client.GetClient()

	fsmv2client.SetClient(nil)
	DeferCleanup(func() { fsmv2client.SetClient(previous) })
}

func newFlaggedService(memoryFlag string) *container_monitor.ContainerMonitorService {
	GinkgoT().Setenv("USE_FSMV2_MEMORY_MONITOR", memoryFlag)

	return container_monitor.NewContainerMonitorServiceWithPath(filesystem.NewMockFileSystem(), GinkgoT().TempDir())
}

var _ = Describe("the memory seam's verdict", func() {
	It("copies a fresh healthy reading", func() {
		memory := container_monitor.JudgeWorkerMemory(healthyStatus(), fsmv2client.Fresh)

		Expect(memory.Health.Category).To(Equal(models.Active))
		Expect(memory.Health.Message).To(Equal(healthyWorkerMemory.Message))
		Expect(memory.CGroupUsedBytes).To(Equal(int64(healthyWorkerMemory.AvgUsedBytes)))
		Expect(memory.CGroupTotalBytes).To(Equal(int64(healthyWorkerMemory.TotalBytes)))
		Expect(memory.MemoryHealth).To(Equal(&models.MemoryHealth{Verdict: healthyWorkerMemory.Verdict, Details: healthyWorkerMemory.Details}))
	})

	It("sends the machine's memory in the legacy fields when the container's usage cannot be read", func() {
		status := memoryWorkerStatus{Result: unreadableCgroupWorkerMemory, Reason: unreadableCgroupWorkerMemory.Message}

		memory := container_monitor.JudgeWorkerMemory(status, fsmv2client.Fresh)

		Expect(memory.CGroupUsedBytes).To(Equal(int64(500)))
		Expect(memory.CGroupTotalBytes).To(Equal(int64(2000)))
	})

	It("copies a fresh degraded reading", func() {
		memory := container_monitor.JudgeWorkerMemory(criticalStatus(), fsmv2client.Fresh)

		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.Health.Message).To(Equal(criticalWorkerMemory.Message))
		Expect(memory.CGroupTotalBytes).To(Equal(int64(criticalWorkerMemory.TotalBytes)))
		Expect(memory.MemoryHealth).To(Equal(&models.MemoryHealth{Verdict: criticalWorkerMemory.Verdict, Details: criticalWorkerMemory.Details}))
	})

	It("reports a reading that is not measured yet as degraded without its bytes", func() {
		status := memoryWorkerStatus{Result: unmeasuredWorkerMemory, Degraded: true, Reason: unmeasuredWorkerMemory.Message}

		memory := container_monitor.JudgeWorkerMemory(status, fsmv2client.Fresh)

		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.Health.Message).To(Equal(status.Reason))
		Expect(memory.CGroupTotalBytes).To(BeZero())
		Expect(memory.MemoryHealth).To(BeNil())
	})

	It("reports a failed poll as degraded with the poll's reason", func() {
		status := memoryWorkerStatus{Degraded: true, Reason: "poll error: cgroup and host unreadable"}

		memory := container_monitor.JudgeWorkerMemory(status, fsmv2client.Fresh)

		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.Health.Message).To(Equal(status.Reason))
		Expect(memory.CGroupTotalBytes).To(BeZero())
	})

	It("reports a healthy worker without a verdict as degraded", func() {
		status := memoryWorkerStatus{Result: fsmv2memory.MemoryStatus{AvgUsedBytes: 500, TotalBytes: 1000}}

		memory := container_monitor.JudgeWorkerMemory(status, fsmv2client.Fresh)

		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.CGroupTotalBytes).To(BeZero())
	})

	DescribeTable("reports a missing reading as degraded",
		func(freshness fsmv2client.Freshness, messagePart string) {
			memory := container_monitor.JudgeWorkerMemory(healthyStatus(), freshness)

			Expect(memory.Health.Category).To(Equal(models.Degraded))
			Expect(memory.Health.Message).To(ContainSubstring(messagePart))
			Expect(memory.CGroupUsedBytes).To(BeZero())
			Expect(memory.CGroupTotalBytes).To(BeZero())
			Expect(memory.MemoryHealth).To(BeNil())
		},
		Entry("stale", fsmv2client.Stale, "stale"),
		Entry("not found", fsmv2client.NotFound, "never observed"),
		Entry("deleted", fsmv2client.Deleted, "was removed"),
		Entry("unknown", fsmv2client.Unknown, "could not be classified"),
	)
})

var _ = Describe("the memory seam's worker read", func() {
	It("reports a store read error as degraded", func() {
		publishMemoryClient(&memoryStubStateReader{err: errors.New("store offline")})

		memory, err := newFlaggedService("true").CollectMemoryFromWorker(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.Health.Message).To(ContainSubstring("store offline"))
	})

	It("keeps memory health active for a reading one poll interval inside the maximum observation age", func() {
		oneIntervalInsideTheLimit := fsmv2.MaxObservationAge(fsmv2memory.PollInterval) - fsmv2memory.PollInterval
		publishMemoryClient(&memoryStubStateReader{observation: observationAged(healthyStatus(), oneIntervalInsideTheLimit)})

		memory, err := newFlaggedService("true").CollectMemoryFromWorker(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(memory.Health.Category).To(Equal(models.Active))
	})

	It("reports a reading one poll interval past the maximum observation age as stale", func() {
		oneIntervalPastTheLimit := fsmv2.MaxObservationAge(fsmv2memory.PollInterval) + fsmv2memory.PollInterval
		publishMemoryClient(&memoryStubStateReader{observation: observationAged(healthyStatus(), oneIntervalPastTheLimit)})

		memory, err := newFlaggedService("true").CollectMemoryFromWorker(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(memory.Health.Category).To(Equal(models.Degraded))
		Expect(memory.Health.Message).To(ContainSubstring("older than " + fsmv2.MaxObservationAge(fsmv2memory.PollInterval).String()))
	})

	It("returns the context error on a cancelled tick", func() {
		publishMemoryClient(&memoryStubStateReader{observation: freshObservation(healthyStatus())})

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := newFlaggedService("true").CollectMemoryFromWorker(ctx)

		Expect(err).To(MatchError(context.Canceled))
	})

	It("reports a missing client as degraded and warns Sentry once", func() {
		clearMemoryClient()

		warnings := &[]recordedWarning{}
		service := newFlaggedService("true")
		service.SetSentryLogger(warningRecorder{FSMLogger: deps.NewNopFSMLogger(), warnings: warnings})

		for range 3 {
			memory, err := service.CollectMemoryFromWorker(context.Background())
			Expect(err).ToNot(HaveOccurred())
			Expect(memory.Health.Category).To(Equal(models.Degraded))
			Expect(memory.Health.Message).To(ContainSubstring("USE_FSMV2_MEMORY_MONITOR"))
		}

		Expect(*warnings).To(HaveLen(1))
		Expect((*warnings)[0].Feature).To(Equal(deps.FeatureSupportMemory))
	})
})

var _ = Describe("GetStatus with USE_FSMV2_MEMORY_MONITOR", func() {
	It("takes memory health from a degraded worker reading", func() {
		publishMemoryClient(&memoryStubStateReader{observation: freshObservation(criticalStatus())})

		info, err := newFlaggedService("true").GetStatus(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(info.MemoryHealth).To(Equal(models.Degraded))
		Expect(info.OverallHealth).To(Equal(models.Degraded))
		Expect(info.Memory.CGroupTotalBytes).To(Equal(int64(criticalWorkerMemory.TotalBytes)))
	})

	It("takes the worker's bytes for a healthy reading", func() {
		publishMemoryClient(&memoryStubStateReader{observation: freshObservation(healthyStatus())})

		info, err := newFlaggedService("true").GetStatus(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(info.MemoryHealth).To(Equal(models.Active))
		Expect(info.Memory.CGroupUsedBytes).To(Equal(int64(healthyWorkerMemory.AvgUsedBytes)))
	})

	It("takes memory health from the worker when the flag is unset", func() {
		publishMemoryClient(&memoryStubStateReader{observation: freshObservation(criticalStatus())})
		GinkgoT().Setenv("USE_FSMV2_MEMORY_MONITOR", "")
		Expect(os.Unsetenv("USE_FSMV2_MEMORY_MONITOR")).To(Succeed())

		info, err := container_monitor.NewContainerMonitorServiceWithPath(filesystem.NewMockFileSystem(), GinkgoT().TempDir()).GetStatus(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(info.MemoryHealth).To(Equal(models.Degraded))
		Expect(info.Memory.Health.Message).To(Equal(criticalWorkerMemory.Message))
	})

	It("ignores the worker when the flag is off", func() {
		publishMemoryClient(&memoryStubStateReader{observation: freshObservation(criticalStatus())})

		info, err := newFlaggedService("false").GetStatus(context.Background())

		Expect(err).ToNot(HaveOccurred())
		Expect(info.Memory.Health.Message).ToNot(Equal(criticalWorkerMemory.Message))
		Expect(info.Memory.CGroupTotalBytes).ToNot(Equal(int64(criticalWorkerMemory.TotalBytes)))
	})
})

var _ = Describe("the memory gauge source", func() {
	It("publishes a record with a total", func() {
		usedBytes, totalBytes, ok := container_monitor.MemoryGaugeInputs(&models.Memory{CGroupUsedBytes: 500, CGroupTotalBytes: 1000})

		Expect(ok).To(BeTrue())
		Expect(usedBytes).To(Equal(500.0))
		Expect(totalBytes).To(Equal(1000.0))
	})

	It("publishes nothing for a record without a reading", func() {
		_, _, ok := container_monitor.MemoryGaugeInputs(&models.Memory{Health: &models.Health{Category: models.Degraded}})

		Expect(ok).To(BeFalse())
	})

	It("publishes nothing without a record", func() {
		_, _, ok := container_monitor.MemoryGaugeInputs(nil)

		Expect(ok).To(BeFalse())
	})
})
