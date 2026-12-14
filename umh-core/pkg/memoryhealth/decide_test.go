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

package memoryhealth_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/diagnosis"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/memoryhealth"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

const (
	decimalTotalBytes   memoryhealth.Bytes = 1000000000
	decimalMachineBytes memoryhealth.Bytes = 8000000000

	twoMinutesOfSamples = 120
	oneHourOfSamples    = 3600
)

var firstSampleTime = time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)

type memoryJudge struct {
	engine     *diagnosis.Engine[memoryhealth.Sample]
	sampleTime time.Time
}

func newMemoryJudge() *memoryJudge {
	engine, err := memoryhealth.NewEngine()
	Expect(err).ToNot(HaveOccurred())

	return &memoryJudge{engine: engine, sampleTime: firstSampleTime}
}

func percentOf(totalBytes memoryhealth.Bytes, percent int64) memoryhealth.Bytes {
	return totalBytes * memoryhealth.Bytes(percent) / 100
}

func containerAtPercent(usedPercent int64) memoryhealth.Sample {
	return memoryhealth.Sample{
		Source:     memoryhealth.SourceCgroupLimit,
		UsedBytes:  percentOf(decimalTotalBytes, usedPercent),
		TotalBytes: decimalTotalBytes,
	}
}

func containerAndMachineAtPercent(containerPercent, machinePercent int64) memoryhealth.Sample {
	sample := containerAtPercent(containerPercent)
	sample.HostUsedBytes = percentOf(decimalMachineBytes, machinePercent)
	sample.HostTotalBytes = decimalMachineBytes

	return sample
}

func unlimitedContainerOnMachineAtPercent(containerPercent, machinePercent int64) memoryhealth.Sample {
	return memoryhealth.Sample{
		Source:         memoryhealth.SourceHostTotalNoCgroupLimit,
		UsedBytes:      percentOf(decimalMachineBytes, containerPercent),
		TotalBytes:     decimalMachineBytes,
		HostUsedBytes:  percentOf(decimalMachineBytes, machinePercent),
		HostTotalBytes: decimalMachineBytes,
	}
}

func unreadableContainerOnMachineAtPercent(machinePercent int64) memoryhealth.Sample {
	return memoryhealth.Sample{
		Source:         memoryhealth.SourceHostFallbackCgroupUnreadable,
		UsedBytes:      percentOf(decimalMachineBytes, machinePercent),
		TotalBytes:     decimalMachineBytes,
		HostUsedBytes:  percentOf(decimalMachineBytes, machinePercent),
		HostTotalBytes: decimalMachineBytes,
	}
}

func (j *memoryJudge) decideSample(sample memoryhealth.Sample) (resourcehealth.Verdict, memoryhealth.Details) {
	sample.Timestamp = j.sampleTime
	j.sampleTime = j.sampleTime.Add(time.Second)

	return memoryhealth.Decide(j.engine, sample)
}

func (j *memoryJudge) decideSampleRepeatedly(sample memoryhealth.Sample, samples int) (resourcehealth.Verdict, memoryhealth.Details) {
	verdict, details := j.decideSample(sample)
	for range samples - 1 {
		verdict, details = j.decideSample(sample)
	}

	return verdict, details
}

func (j *memoryJudge) decide(usedPercent int64) (resourcehealth.Verdict, memoryhealth.Details) {
	return j.decideSample(containerAtPercent(usedPercent))
}

func causeKindsOf(verdict resourcehealth.Verdict) []resourcehealth.CauseKind {
	kinds := make([]resourcehealth.CauseKind, len(verdict.Causes))
	for index, cause := range verdict.Causes {
		kinds[index] = cause.Kind
	}

	return kinds
}

func (j *memoryJudge) decideRepeatedly(usedPercent int64, samples int) (resourcehealth.Verdict, memoryhealth.Details) {
	verdict, details := j.decide(usedPercent)
	for range samples - 1 {
		verdict, details = j.decide(usedPercent)
	}

	return verdict, details
}

func usedFractionOf(details memoryhealth.Details) float64 {
	Expect(details.UsedRingActive).To(BeTrue())

	return details.AvgUsedFraction
}

var _ = Describe("Decide", func() {
	It("has not measured the memory after a single sample", func() {
		verdict, details := newMemoryJudge().decide(95)

		Expect(details.Measured()).To(BeFalse())
		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
	})

	It("is healthy below the degraded level", func() {
		verdict, details := newMemoryJudge().decideRepeatedly(79, 10)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
		Expect(verdict.Causes).To(BeEmpty())
		Expect(usedFractionOf(details)).To(BeNumerically("~", 0.79, 1e-9))
	})

	It("degrades once the windowed usage reaches the degraded level", func() {
		verdict, details := newMemoryJudge().decideRepeatedly(80, 2)

		Expect(details.Measured()).To(BeTrue())
		Expect(verdict.State).To(Equal(resourcehealth.StateDegraded))
		Expect(verdict.Causes).To(HaveLen(1))
		Expect(verdict.Causes[0].Kind).To(Equal(memoryhealth.CauseKindContainerLimitFull))
		Expect(verdict.Causes[0].Value).To(BeNumerically("~", 0.80, 1e-9))
	})

	It("does not degrade on one sample above the degraded level inside a lower window", func() {
		judge := newMemoryJudge()
		judge.decideRepeatedly(50, twoMinutesOfSamples)

		verdict, details := judge.decide(99)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
		Expect(usedFractionOf(details)).To(BeNumerically("<", 0.80))
	})

	It("does not degrade on a 15-second burst above the degraded level", func() {
		judge := newMemoryJudge()
		judge.decideRepeatedly(50, twoMinutesOfSamples)

		verdict, details := judge.decideRepeatedly(99, 15)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
		Expect(usedFractionOf(details)).To(BeNumerically("<", 0.80))
	})

	It("stays degraded while the windowed usage sits between the recovery and degraded levels", func() {
		judge := newMemoryJudge()
		judge.decideRepeatedly(90, twoMinutesOfSamples)

		verdict, details := judge.decideRepeatedly(77, twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateDegraded))
		Expect(usedFractionOf(details)).To(BeNumerically("~", 0.77, 1e-9))
	})

	It("averages the used bytes over the window", func() {
		judge := newMemoryJudge()
		judge.decideRepeatedly(90, twoMinutesOfSamples)

		_, details := judge.decideRepeatedly(30, twoMinutesOfSamples)

		Expect(details.UsedRingActive).To(BeTrue())
		Expect(details.AvgUsedBytes).To(BeNumerically("~", float64(decimalTotalBytes)*0.30, 1))
	})

	It("has no average of the used bytes after a single sample", func() {
		_, details := newMemoryJudge().decide(50)

		Expect(details.UsedRingActive).To(BeFalse())
		Expect(details.AvgUsedBytes).To(BeZero())
	})

	It("recovers once the windowed usage falls below the recovery level", func() {
		judge := newMemoryJudge()
		judge.decideRepeatedly(90, twoMinutesOfSamples)

		verdict, _ := judge.decideRepeatedly(70, twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
	})
})

var _ = Describe("Decide for the container and the machine", func() {
	It("degrades with host-memory-full when the machine is full and the container is below its limit", func() {
		verdict, details := newMemoryJudge().decideSampleRepeatedly(containerAndMachineAtPercent(50, 90), twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateDegraded))
		Expect(causeKindsOf(verdict)).To(ConsistOf(memoryhealth.CauseKindHostMemoryFull))
		Expect(verdict.Causes[0].Value).To(BeNumerically("~", 0.90, 1e-9))

		Expect(details.HostRingActive).To(BeTrue())
		Expect(details.AvgHostUsedFraction).To(BeNumerically("~", 0.90, 1e-9))
	})

	It("degrades with both causes when the container and the machine are full", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(containerAndMachineAtPercent(90, 90), twoMinutesOfSamples)

		Expect(causeKindsOf(verdict)).To(ConsistOf(memoryhealth.CauseKindContainerLimitFull, memoryhealth.CauseKindHostMemoryFull))
	})

	It("is healthy when the container and the machine are below the degraded level", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(containerAndMachineAtPercent(50, 50), twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
	})

	It("judges a container without a limit only against the full machine", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(unlimitedContainerOnMachineAtPercent(10, 90), twoMinutesOfSamples)

		Expect(causeKindsOf(verdict)).To(ConsistOf(memoryhealth.CauseKindHostMemoryFull))
	})
})

func containerUnderPressure(pressure float64) memoryhealth.Sample {
	sample := containerAtPercent(50)
	sample.Pressure = diagnosis.Known(pressure)

	return sample
}

var _ = Describe("Decide for memory pressure", func() {
	It("degrades with pressure once some avg60 passes 20 percent", func() {
		verdict, details := newMemoryJudge().decideSample(containerUnderPressure(0.25))

		Expect(causeKindsOf(verdict)).To(ConsistOf(memoryhealth.CauseKindMemoryPressure))
		Expect(verdict.Causes[0].Value).To(BeNumerically("~", 0.25, 1e-9))

		Expect(details.PressureSignalReady).To(BeTrue())
		Expect(details.PressureAvg60).To(BeNumerically("~", 0.25, 1e-9))
	})

	It("stays healthy below 20 percent", func() {
		verdict, _ := newMemoryJudge().decideSample(containerUnderPressure(0.15))

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
	})

	It("stays degraded until the pressure falls below 12 percent", func() {
		judge := newMemoryJudge()
		judge.decideSample(containerUnderPressure(0.25))

		stillDegraded, _ := judge.decideSampleRepeatedly(containerUnderPressure(0.15), twoMinutesOfSamples)
		Expect(causeKindsOf(stillDegraded)).To(ConsistOf(memoryhealth.CauseKindMemoryPressure))

		recovered, _ := judge.decideSampleRepeatedly(containerUnderPressure(0.10), twoMinutesOfSamples)
		Expect(recovered.State).To(Equal(resourcehealth.StateHealthy))
	})
})

func containerWithNewOomKills(newOomKills float64) memoryhealth.Sample {
	sample := containerAtPercent(50)
	sample.NewOomKills = diagnosis.Known(newOomKills)

	return sample
}

var _ = Describe("Decide for OOM kills", func() {
	It("degrades with oom-kill on a new OOM kill", func() {
		judge := newMemoryJudge()
		judge.decideSample(containerWithNewOomKills(0))

		verdict, details := judge.decideSample(containerWithNewOomKills(1))

		Expect(causeKindsOf(verdict)).To(ConsistOf(memoryhealth.CauseKindOomKill))

		Expect(details.OomSignalReady).To(BeTrue())
		Expect(details.OomKillsLastHour).To(Equal(1.0))
	})

	It("counts every OOM kill in the window", func() {
		judge := newMemoryJudge()
		judge.decideSample(containerWithNewOomKills(2))

		_, details := judge.decideSample(containerWithNewOomKills(1))

		Expect(details.OomKillsLastHour).To(Equal(3.0))
	})

	It("stays degraded for an hour after an OOM kill, then recovers", func() {
		judge := newMemoryJudge()
		judge.decideSample(containerWithNewOomKills(1))

		stillDegraded, _ := judge.decideSampleRepeatedly(containerWithNewOomKills(0), oneHourOfSamples)
		Expect(causeKindsOf(stillDegraded)).To(ConsistOf(memoryhealth.CauseKindOomKill))

		recovered, _ := judge.decideSampleRepeatedly(containerWithNewOomKills(0), twoMinutesOfSamples)
		Expect(recovered.State).To(Equal(resourcehealth.StateHealthy))
	})

	It("passes the OOM kills since container start through after the hour has passed", func() {
		sample := containerWithNewOomKills(0)
		sample.OomKillsSinceContainerStart = 4

		verdict, details := newMemoryJudge().decideSampleRepeatedly(sample, twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
		Expect(details.OomKillsSinceContainerStart).To(Equal(int64(4)))
	})

	It("is healthy without OOM kills", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(containerWithNewOomKills(0), twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
	})
})

var _ = Describe("Decide's cause order", func() {
	It("ranks an OOM kill first, then pressure, then a full limit", func() {
		judge := newMemoryJudge()
		sample := containerAndMachineAtPercent(95, 50)
		sample.Pressure = diagnosis.Known(0.90)
		sample.NewOomKills = diagnosis.Known(0)
		judge.decideSampleRepeatedly(sample, twoMinutesOfSamples)

		sample.NewOomKills = diagnosis.Known(1)
		verdict, _ := judge.decideSample(sample)

		Expect(causeKindsOf(verdict)).To(Equal([]resourcehealth.CauseKind{
			memoryhealth.CauseKindOomKill,
			memoryhealth.CauseKindMemoryPressure,
			memoryhealth.CauseKindContainerLimitFull,
		}))
	})
})

type causeShape struct {
	Instrument  string
	Unit        resourcehealth.Unit
	Attribution resourcehealth.Attribution
}

func causeShapesOf(verdict resourcehealth.Verdict) map[resourcehealth.CauseKind]causeShape {
	shapes := make(map[resourcehealth.CauseKind]causeShape, len(verdict.Causes))
	for _, cause := range verdict.Causes {
		shapes[cause.Kind] = causeShape{Instrument: cause.Instrument, Unit: cause.Unit, Attribution: cause.Attribution}
	}

	return shapes
}

var _ = Describe("Decide's cause details", func() {
	It("names the instrument, unit and attribution of every cause", func() {
		judge := newMemoryJudge()
		sample := containerAndMachineAtPercent(95, 95)
		sample.Pressure = diagnosis.Known(0.90)
		sample.NewOomKills = diagnosis.Known(0)
		judge.decideSampleRepeatedly(sample, twoMinutesOfSamples)

		sample.NewOomKills = diagnosis.Known(1)
		verdict, _ := judge.decideSample(sample)

		Expect(causeShapesOf(verdict)).To(Equal(map[resourcehealth.CauseKind]causeShape{
			memoryhealth.CauseKindOomKill:            {Instrument: "oom-kills-last-hour", Unit: "kills", Attribution: resourcehealth.AttributionContainer},
			memoryhealth.CauseKindMemoryPressure:     {Instrument: "memory-pressure-avg60", Unit: "fraction", Attribution: resourcehealth.AttributionContainer},
			memoryhealth.CauseKindContainerLimitFull: {Instrument: "container-used-fraction", Unit: "fraction", Attribution: resourcehealth.AttributionContainer},
			memoryhealth.CauseKindHostMemoryFull:     {Instrument: "host-used-fraction", Unit: "fraction", Attribution: resourcehealth.AttributionHost},
		}))
	})

	It("takes the verdict's attribution from the first cause", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(containerAndMachineAtPercent(50, 95), twoMinutesOfSamples)

		Expect(causeKindsOf(verdict)).To(Equal([]resourcehealth.CauseKind{memoryhealth.CauseKindHostMemoryFull}))
		Expect(verdict.Attribution).To(Equal(resourcehealth.AttributionHost))
	})

	It("leaves the attribution empty on a healthy verdict", func() {
		verdict, _ := newMemoryJudge().decideSampleRepeatedly(containerAndMachineAtPercent(50, 50), twoMinutesOfSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateHealthy))
		Expect(verdict.Attribution).To(BeEmpty())
	})
})

var _ = Describe("Details.Measured", func() {
	It("needs the container and limit windows when a limit applies", func() {
		details := memoryhealth.Details{LimitApplies: true, UsedRingActive: true, HostRingActive: true, HostTotalBytes: 8}

		Expect(details.Measured()).To(BeFalse())
	})

	It("needs only the machine window when no limit applies", func() {
		details := memoryhealth.Details{LimitApplies: false, UsedRingActive: false, HostRingActive: true, HostTotalBytes: 8}

		Expect(details.Measured()).To(BeTrue())
	})

	It("is not measured without a limit while the machine window is filling", func() {
		details := memoryhealth.Details{LimitApplies: false, UsedRingActive: true, HostRingActive: false, HostTotalBytes: 8}

		Expect(details.Measured()).To(BeFalse())
	})
})

var _ = Describe("Decide's container usage", func() {
	DescribeTable("applies when the cgroup is readable",
		func(sample memoryhealth.Sample) {
			_, details := newMemoryJudge().decideSample(sample)

			Expect(details.ContainerUsageReadable).To(BeTrue())
		},
		Entry("with a limit", containerAndMachineAtPercent(50, 50)),
		Entry("without a limit", unlimitedContainerOnMachineAtPercent(10, 50)),
	)

	It("leaves the container's usage empty and judges the machine when the cgroup is unreadable", func() {
		_, details := newMemoryJudge().decideSampleRepeatedly(unreadableContainerOnMachineAtPercent(50), twoMinutesOfSamples)

		Expect(details.UsedRingActive).To(BeFalse())
		Expect(details.AvgUsedBytes).To(BeZero())
		Expect(details.AvgUsedFraction).To(BeZero())
		Expect(details.HostRingActive).To(BeTrue())
		Expect(details.AvgHostUsedFraction).To(BeNumerically("~", 0.5, 1e-9))
		Expect(details.Measured()).To(BeTrue())
	})

	It("does not apply when the cgroup is unreadable", func() {
		_, details := newMemoryJudge().decideSample(unreadableContainerOnMachineAtPercent(50))

		Expect(details.ContainerUsageReadable).To(BeFalse())
	})
})
