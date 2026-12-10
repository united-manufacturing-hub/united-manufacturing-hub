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

package resourcehealth_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/diagnosis"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

const (
	signalHostFull       = "host-full"
	signalContainerFull  = "container-full"
	signalUndeclared     = "undeclared"
	signalUnnamed        = "unnamed"
	signalByContainer    = "host-full-by-container"
	signalByOther        = "host-full-by-other"
	instrumentHostUsed   = "host-used"
	instrumentLimitUsed  = "limit-used"
	instrumentUndeclared = "undeclared-used"
	instrumentUnnamed    = "unnamed-used"
	instrumentContainer  = "container-share"
	instrumentOther      = "other-share"
	unitFraction         = "fraction"
	unitRatio            = "ratio"

	kindHostFull      resourcehealth.CauseKind = "host-full"
	kindContainerFull resourcehealth.CauseKind = "container-full"
	kindUndeclared    resourcehealth.CauseKind = "undeclared"

	sampleInterval = time.Second
	windowSpan     = 10 * time.Second
	windowSamples  = 10
)

var firstSampleTime = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

var testCauseKinds = map[string]resourcehealth.CauseKind{
	signalHostFull:      kindHostFull,
	signalContainerFull: kindContainerFull,
	signalUndeclared:    kindUndeclared,
}

// usage holds one tick's reading for each test signal; zero means idle.
type usage struct {
	timestamp      time.Time
	hostUsed       float64
	limitUsed      float64
	undeclaredUse  float64
	unnamedUse     float64
	containerShare float64
	otherShare     float64
}

var halfFullMarks = diagnosis.Marks{
	Fire:     diagnosis.Mark{At: 0.5},
	Clear:    diagnosis.Mark{At: 0.4},
	Polarity: diagnosis.HigherIsWorse,
	Worst:    1.0,
}

func marksIn(unit string) diagnosis.Marks {
	marks := halfFullMarks
	marks.Unit = unit

	return marks
}

func usageSignal(name, instrument, unit string, tier, blame int, extract func(usage) float64) diagnosis.Signal[usage] {
	return diagnosis.Signal[usage]{
		Name:        name,
		Tier:        tier,
		Attribution: blame,
		DemoteSpan:  windowSpan,
		Instruments: []diagnosis.Instrument[usage]{{
			Measurement: diagnosis.Measurement[usage]{
				Name:      instrument,
				Extract:   func(sample usage) diagnosis.Reading { return diagnosis.Known(extract(sample)) },
				Span:      windowSpan,
				Reduction: diagnosis.Last,
			},
			Marks: marksIn(unit),
		}},
	}
}

func hostFullSignal() diagnosis.Signal[usage] {
	signal := usageSignal(signalHostFull, instrumentHostUsed, unitFraction, 1, resourcehealth.BlameHost,
		func(sample usage) float64 { return sample.hostUsed })
	signal.Refinements = []diagnosis.Signal[usage]{
		usageSignal(signalByContainer, instrumentContainer, unitFraction, 0, resourcehealth.BlameContainer,
			func(sample usage) float64 { return sample.containerShare }),
		usageSignal(signalByOther, instrumentOther, unitFraction, 1, resourcehealth.BlameUnknown,
			func(sample usage) float64 { return sample.otherShare }),
	}

	return signal
}

func newUsageEngine() *diagnosis.Engine[usage] {
	engine, err := diagnosis.NewEngine(diagnosis.Table[usage]{
		Interval: sampleInterval,
		Signals: []diagnosis.Signal[usage]{
			hostFullSignal(),
			usageSignal(signalContainerFull, instrumentLimitUsed, unitRatio, 0, resourcehealth.BlameContainer,
				func(sample usage) float64 { return sample.limitUsed }),
			usageSignal(signalUndeclared, instrumentUndeclared, unitFraction, 2, resourcehealth.BlameUnknown,
				func(sample usage) float64 { return sample.undeclaredUse }),
			usageSignal(signalUnnamed, instrumentUnnamed, unitFraction, 3, resourcehealth.BlameUnknown,
				func(sample usage) float64 { return sample.unnamedUse }),
		},
	})
	Expect(err).ToNot(HaveOccurred())

	return engine
}

func causeKindOf(firedSignal diagnosis.Fired) resourcehealth.CauseKind {
	return testCauseKinds[firedSignal.Signal]
}

type usageJudge struct {
	engine     *diagnosis.Engine[usage]
	sampleTime time.Time
}

func newUsageJudge() *usageJudge {
	return &usageJudge{engine: newUsageEngine(), sampleTime: firstSampleTime}
}

// decideRepeatedly feeds the same reading for the given number of ticks and
// returns the last tick's verdict.
func (j *usageJudge) decideRepeatedly(sample usage, ticks int) resourcehealth.Verdict {
	var verdict resourcehealth.Verdict
	for range ticks {
		sample.timestamp = j.sampleTime
		j.sampleTime = j.sampleTime.Add(sampleInterval)
		fired, _ := j.engine.Observe(sample, diagnosis.NewEnvironment(), sample.timestamp)
		verdict = resourcehealth.BuildVerdict(j.engine, fired, causeKindOf)
	}

	return verdict
}

var _ = Describe("BuildVerdict", func() {
	It("returns a healthy verdict with no attribution and no causes when no signal fired", func() {
		verdict := newUsageJudge().decideRepeatedly(usage{hostUsed: 0.1, limitUsed: 0.1}, windowSamples)

		Expect(verdict).To(Equal(resourcehealth.Verdict{State: resourcehealth.StateHealthy}))
	})

	It("ranks the causes by tier and takes the verdict's attribution from the first cause", func() {
		verdict := newUsageJudge().decideRepeatedly(usage{hostUsed: 0.8, limitUsed: 0.7}, windowSamples)

		Expect(verdict).To(Equal(resourcehealth.Verdict{
			State:       resourcehealth.StateDegraded,
			Attribution: resourcehealth.AttributionContainer,
			Causes: []resourcehealth.Cause{
				{Kind: kindContainerFull, Instrument: instrumentLimitUsed, Unit: unitRatio, Attribution: resourcehealth.AttributionContainer, Value: 0.7},
				{Kind: kindHostFull, Instrument: instrumentHostUsed, Unit: unitFraction, Attribution: resourcehealth.AttributionHost, Value: 0.8},
			},
		}))
	})

	It("reports the current windowed value while the latch holds, not the value that fired", func() {
		judge := newUsageJudge()
		judge.decideRepeatedly(usage{hostUsed: 0.6}, windowSamples)

		verdict := judge.decideRepeatedly(usage{hostUsed: 0.9}, 1)

		Expect(verdict.Causes).To(HaveLen(1))
		Expect(verdict.Causes[0].Value).To(Equal(0.9))
	})

	It("names a signal that declared no blame as unknown", func() {
		verdict := newUsageJudge().decideRepeatedly(usage{undeclaredUse: 0.9}, windowSamples)

		Expect(verdict.Attribution).To(Equal(resourcehealth.AttributionUnknown))
		Expect(verdict.Causes).To(HaveLen(1))
		Expect(verdict.Causes[0].Attribution).To(Equal(resourcehealth.AttributionUnknown))
	})

	It("takes a cause's blame from the most urgent refinement that fired, in place of its signal's", func() {
		verdict := newUsageJudge().decideRepeatedly(usage{hostUsed: 0.8, containerShare: 0.9, otherShare: 0.9}, windowSamples)

		Expect(verdict.Attribution).To(Equal(resourcehealth.AttributionContainer))
		Expect(verdict.Causes).To(Equal([]resourcehealth.Cause{
			{Kind: kindHostFull, Instrument: instrumentHostUsed, Unit: unitFraction, Attribution: resourcehealth.AttributionContainer, Value: 0.8},
		}))
	})

	It("gives a fired signal that the causeKind function does not name a cause with an empty kind", func() {
		verdict := newUsageJudge().decideRepeatedly(usage{unnamedUse: 0.9}, windowSamples)

		Expect(verdict.State).To(Equal(resourcehealth.StateDegraded))
		Expect(verdict.Causes).To(HaveLen(1))
		Expect(verdict.Causes[0].Kind).To(BeEmpty())
	})
})
