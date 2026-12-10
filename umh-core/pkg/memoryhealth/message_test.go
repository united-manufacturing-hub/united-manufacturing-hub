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

package memoryhealth

import (
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

const (
	twoGiB     = 2 * bytesPerGiB
	sixteenGiB = 16 * bytesPerGiB
)

func limitDetails(avgLimitUsedFraction float64) Details {
	return Details{
		LimitApplies:         true,
		TotalBytes:           twoGiB,
		HostTotalBytes:       sixteenGiB,
		AvgUsedFraction:      avgLimitUsedFraction,
		AvgUsedBytes:         avgLimitUsedFraction * twoGiB,
		UsedRingActive:       true,
		AvgLimitUsedFraction: avgLimitUsedFraction,
		LimitRingActive:      true,
		AvgHostUsedFraction:  0.41,
		HostRingActive:       true,
		PressureApplies:      true,
		PressureAvg60:        0.03,
		PressureSignalReady:  true,
		OomKillsApply:        true,
		OomKillsLastHour:     0,
		OomSignalReady:       true,
	}
}

func noLimitDetails(avgHostUsedFraction float64) Details {
	details := limitDetails(0)
	details.LimitApplies = false
	details.TotalBytes = sixteenGiB
	details.AvgLimitUsedFraction = 0
	details.LimitRingActive = false
	details.AvgHostUsedFraction = avgHostUsedFraction

	return details
}

func degradedBy(causes ...resourcehealth.Cause) resourcehealth.Verdict {
	return resourcehealth.Verdict{State: resourcehealth.StateDegraded, Causes: causes}
}

func messageLines(message string) []string {
	return strings.Split(message, "\n")
}

func technicalDetailsLines(message string) []string {
	_, table, found := strings.Cut(message, technicalDetailsLabel)
	Expect(found).To(BeTrue())

	return strings.Split(table, "\n")
}

var _ = Describe("ComposeMessage for a degraded verdict", func() {
	DescribeTable("opens with the headline of the top-ranked cause",
		func(kind resourcehealth.CauseKind, expectedHeadline string) {
			message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: kind, Value: 0.9}), limitDetails(0.9))

			Expect(messageLines(message)[0]).To(Equal(expectedHeadline))
		},
		Entry("oom-kill", CauseKindOomKill, headlineOomKill),
		Entry("memory-pressure", CauseKindMemoryPressure, headlinePressure),
		Entry("container-limit-full", CauseKindContainerLimitFull, headlineLimitFull),
		Entry("host-memory-full", CauseKindHostMemoryFull, headlineHostFull),
	)

	It("explains a full container limit with its numbers and a remedy", func() {
		message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindContainerLimitFull, Value: 0.86}), limitDetails(0.86))

		Expect(messageLines(message)[1]).To(Equal(fmt.Sprintf(detailLimitFull, 86, "2.0 GiB")))
	})

	It("explains a full machine with its numbers and a remedy", func() {
		message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindHostMemoryFull, Value: 0.92}), noLimitDetails(0.92))

		Expect(messageLines(message)[1]).To(Equal(fmt.Sprintf(detailHostFull, 92, "16.0 GiB")))
	})

	It("explains pressure with the share of the minute spent waiting", func() {
		message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindMemoryPressure, Value: 0.25}), limitDetails(0.5))

		Expect(messageLines(message)[1]).To(Equal(fmt.Sprintf(detailPressure, 25)))
	})

	DescribeTable("explains OOM kills with their count",
		func(kills float64, expectedCount string) {
			details := limitDetails(0.5)
			details.OomKillsLastHour = kills

			message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindOomKill, Value: kills}), details)

			Expect(messageLines(message)[1]).To(Equal(fmt.Sprintf(detailOomKill, expectedCount)))
		},
		Entry("one kill", 1.0, "1 process"),
		Entry("several kills", 3.0, "3 processes"),
	)

	It("writes one paragraph per cause, the top-ranked first", func() {
		message := ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindOomKill, Value: 1}, resourcehealth.Cause{Kind: CauseKindMemoryPressure, Value: 0.25}), limitDetails(0.5))

		body, _, _ := strings.Cut(message, technicalDetailsLabel)
		Expect(body).To(Equal(headlineOomKill + "\n" + fmt.Sprintf(detailOomKill, "1 process") + "\n\n" + fmt.Sprintf(detailPressure, 25)))
	})

	It("writes one blended paragraph when the container and the machine are both full", func() {
		causes := degradedBy(resourcehealth.Cause{Kind: CauseKindContainerLimitFull, Value: 0.9}, resourcehealth.Cause{Kind: CauseKindHostMemoryFull, Value: 0.85})
		details := limitDetails(0.9)
		details.AvgHostUsedFraction = 0.85

		body, _, _ := strings.Cut(ComposeMessage(causes, details), technicalDetailsLabel)

		Expect(body).To(Equal(headlineLimitFull + "\n" + fmt.Sprintf(detailBothFull, 90, "2.0 GiB")))
	})
})

var _ = Describe("ComposeMessage for a healthy verdict", func() {
	It("states the container's budget against its limit", func() {
		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, limitDetails(0.55))

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyLimit, "1.1", "2.0 GiB", 55, "0.5 GiB")))
	})

	It("states the machine's budget without a limit", func() {
		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, noLimitDetails(0.41))

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyMachine, "6.6", "16.0 GiB", "6.2 GiB")))
	})

	It("says the container is close to degraded within the display band", func() {
		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, limitDetails(0.78))

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyLimitClose, "1.6", "2.0 GiB", 78)))
	})

	It("adds the OOM kills since container start to the healthy headline", func() {
		details := limitDetails(0.5)
		details.OomKillsSinceContainerStart = 4

		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, details)

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyLimit, "1.0", "2.0 GiB", 50, "0.6 GiB") + fmt.Sprintf(noteEarlierOomKills, "4 processes")))
	})

	It("leaves the healthy headline alone without OOM kills since container start", func() {
		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, limitDetails(0.5))

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyLimit, "1.0", "2.0 GiB", 50, "0.6 GiB")))
	})

	It("leaves the healthy headline alone when the OOM kill counter is unreadable", func() {
		details := limitDetails(0.5)
		details.OomKillsSinceContainerStart = 4
		details.OomKillsApply = false

		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, details)

		Expect(messageLines(message)[0]).To(Equal(fmt.Sprintf(headlineHealthyLimit, "1.0", "2.0 GiB", 50, "0.6 GiB")))
	})

	It("says it is starting up until the usage is measured", func() {
		details := limitDetails(0.5)
		details.UsedRingActive = false
		details.LimitRingActive = false

		message := ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, details)

		Expect(messageLines(message)[0]).To(Equal(memoryStartingUp))
		Expect(message).To(ContainSubstring(technicalDetailsLabel))
	})
})

var _ = Describe("the Technical Details table", func() {
	It("lists every rule with its value and the mark that would degrade it", func() {
		lines := technicalDetailsLines(ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, limitDetails(0.55)))

		Expect(lines).To(Equal([]string{
			labelInstanceMemory + " 55% of 2.0 GiB limit (degrades at 80%).",
			labelMachineMemory + " 41% of 16.0 GiB (degrades at 80%).",
			labelMemoryPressure + " 3% (degrades above 20%).",
			labelOomKills + " 0 in the last hour, 0 since container start (degrades at 1).",
		}))
	})

	It("states the mark that would clear a fired rule", func() {
		lines := technicalDetailsLines(ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindContainerLimitFull, Value: 0.86}), limitDetails(0.86)))

		Expect(lines[0]).To(Equal(labelInstanceMemory + " 86% of 2.0 GiB limit (recovers below 75%)."))
	})

	It("says why a rule does not run on this host", func() {
		details := noLimitDetails(0.41)
		details.PressureApplies = false
		details.PressureSignalReady = false

		lines := technicalDetailsLines(ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, details))

		Expect(lines[0]).To(Equal(labelInstanceMemory + " not measured (" + reasonNoMemoryLimit + ")."))
		Expect(lines[2]).To(Equal(labelMemoryPressure + " not measured (" + reasonNoPressureStats + ")."))
	})

	It("shows the OOM kills in the last hour next to those since container start", func() {
		details := limitDetails(0.55)
		details.OomKillsLastHour = 1
		details.OomKillsSinceContainerStart = 4

		lines := technicalDetailsLines(ComposeMessage(degradedBy(resourcehealth.Cause{Kind: CauseKindOomKill, Value: 1}), details))

		Expect(lines[3]).To(Equal(labelOomKills + " 1 in the last hour, 4 since container start (recovers at 0)."))
	})

	It("says a rule is still measuring while its window fills", func() {
		details := limitDetails(0.55)
		details.OomSignalReady = false

		lines := technicalDetailsLines(ComposeMessage(resourcehealth.Verdict{State: resourcehealth.StateHealthy}, details))

		Expect(lines[3]).To(Equal(labelOomKills + " not available (measuring)."))
	})
})

var _ = Describe("BlockReason", func() {
	DescribeTable("writes the refusal of every cause that speaks, in rank order",
		func(causes []resourcehealth.Cause, sentence string) {
			Expect(BlockReason(causes)).To(Equal(sentence))
		},
		Entry("container limit full", []resourcehealth.Cause{{Kind: CauseKindContainerLimitFull}}, blockLimitFull),
		Entry("machine memory full", []resourcehealth.Cause{{Kind: CauseKindHostMemoryFull}}, blockHostFull),
		Entry("memory pressure", []resourcehealth.Cause{{Kind: CauseKindMemoryPressure}}, blockPressure),
		Entry("limit and machine both full: the machine remedy, as in the health paragraph",
			[]resourcehealth.Cause{{Kind: CauseKindContainerLimitFull}, {Kind: CauseKindHostMemoryFull}}, blockHostFull),
		Entry("machine and limit both full, the machine ranked first",
			[]resourcehealth.Cause{{Kind: CauseKindHostMemoryFull}, {Kind: CauseKindContainerLimitFull}}, blockHostFull),
		Entry("pressure and a full limit: both, the higher-ranked first",
			[]resourcehealth.Cause{{Kind: CauseKindMemoryPressure}, {Kind: CauseKindContainerLimitFull}}, blockPressure+blockJoin+blockLimitFull),
		Entry("pressure, a full limit and a full machine: the limit stays quiet",
			[]resourcehealth.Cause{{Kind: CauseKindMemoryPressure}, {Kind: CauseKindContainerLimitFull}, {Kind: CauseKindHostMemoryFull}},
			blockPressure+blockJoin+blockHostFull),
		Entry("a kind this version does not know", []resourcehealth.Cause{{Kind: resourcehealth.CauseKind("future-kind")}}, blockGeneric),
		Entry("two kinds this version does not know: the generic sentence once",
			[]resourcehealth.Cause{{Kind: resourcehealth.CauseKind("future-kind")}, {Kind: resourcehealth.CauseKind("other-kind")}}, blockGeneric),
		Entry("no cause", []resourcehealth.Cause{}, blockGeneric),
	)

	It("gives the OOM refusal the same process count as the health paragraph", func() {
		oomKills := resourcehealth.Cause{Kind: CauseKindOomKill, Value: 3}

		Expect(BlockReason([]resourcehealth.Cause{oomKills})).To(ContainSubstring(processCount(oomKills.Value)))
		Expect(ComposeMessage(degradedBy(oomKills), limitDetails(0.5))).To(ContainSubstring(processCount(oomKills.Value)))
	})

	It("lists OOM kills before pressure", func() {
		oomKills := resourcehealth.Cause{Kind: CauseKindOomKill, Value: 2}

		Expect(BlockReason([]resourcehealth.Cause{oomKills, {Kind: CauseKindMemoryPressure}})).To(Equal(
			fmt.Sprintf(blockOomKill, processCount(oomKills.Value)) + blockJoin + blockPressure))
	})
})
