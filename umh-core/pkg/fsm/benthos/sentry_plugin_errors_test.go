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

package benthos

import (
	"fmt"
	"time"

	gosentry "github.com/getsentry/sentry-go"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/united-manufacturing-hub/benthos-umh/pkg/umh/errclass/errfield"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/benthosserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	benthos_service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

// errorKinds returns the error kinds of found, in order.
func errorKinds(found []pluginErrorEvent) []string {
	kinds := make([]string, 0, len(found))
	for _, f := range found {
		kinds = append(kinds, f.errorKind)
	}

	return kinds
}

var _ = Describe("Benthos plugin error reporting", func() {
	var (
		now        time.Time
		window     time.Duration
		instanceID string
	)

	// entries turns lines into log entries one second apart, ending a minute
	// before now.
	entries := func(lines ...string) []s6service.LogEntry {
		logs := make([]s6service.LogEntry, 0, len(lines))
		for i, line := range lines {
			logs = append(logs, s6service.LogEntry{
				Timestamp: now.Add(-time.Minute - time.Duration(len(lines)-i)*time.Second),
				Content:   line,
			})
		}

		return logs
	}

	BeforeEach(func() {
		now = time.Now()
		window = 10 * time.Minute
		// The debouncer is package-wide, so each spec uses its own bridge.
		instanceID = fmt.Sprintf("bridge-%d", GinkgoRandomSeed()) + "-" + CurrentSpecReport().LeafNodeText
	})

	DescribeTable("which lines are queued",
		func(line string, wantKinds []string) {
			found, _ := pluginErrorsToReport("ads", "", instanceID, entries(line), time.Time{}, now, window)
			Expect(errorKinds(found)).To(Equal(wantKinds))
		},
		Entry("umh warning, which does not degrade", `level=warning msg="x" error_kind="ads::no_initial_samples" error_owner=umh path=root.input`, []string{"ads::no_initial_samples"}),
		Entry("unknown", `level=error msg="x" error_kind="ads::unclassified" error_owner=unknown path=root.input`, []string{"ads::unclassified"}),
		Entry("untagged degrading line of the input", `level=error msg="reading 4 symbols failed: boom" path=root.input`, []string{"ads::unclassified"}),
		Entry("untagged degrading warning of the input", `level=warning msg="failed to read from PLC" path=root.input`, []string{"ads::unclassified"}),
		Entry("untagged degrading line of the output", `level=error msg="failed to send message to kafka" path=root.output`, []string{}),
		Entry("untagged degrading line of a processor", `level=error msg="failed to process message" path=root.pipeline.processors.0`, []string{}),
		Entry("untagged degrading line of an input processor", `level=error msg="failed to process message" path=root.input.processors.0`, []string{}),
		Entry("tagged line of an output processor", `level=error msg="x" error_kind="ads::internal_bug" error_owner=umh path=root.output.processors.1`, []string{}),
		Entry("quoted path of the input", `level=error msg="x" error_kind="ads::internal_bug" error_owner=umh path="root.input"`, []string{"ads::internal_bug"}),
		Entry("untagged degrading line without a path", `Config lint error: unknown field`, []string{}),
		Entry("fields only inside msg of a processor line", `level=error msg="failed at path=root.input error_kind=ads::phantom_kind error_owner=umh" path=root.pipeline.processors.0`, []string{}),
		Entry("a key that only ends in error_kind", `level=warning msg="slow read" previous_error_kind=ads::read_gap path=root.input`, []string{}),
		Entry("user warning", `level=warning msg="x" error_kind="ads::batch_read_fallback" error_owner=user path=root.input`, []string{"ads::batch_read_fallback"}),
		Entry("user error", `level=error msg="x" error_kind="ads::connection_dropped" error_owner=user path=root.input`, []string{"ads::connection_dropped"}),
		Entry("untagged warning that does not degrade", `level=warning msg="slow read" path=root.input`, []string{}),
		Entry("info line with fields", `level=info msg="x" error_kind="ads::internal_bug" error_owner=umh path=root.input`, []string{}),
	)

	DescribeTable("which component's lines are queued",
		func(inputPlugin, outputPlugin, line string, wantKinds []string) {
			found, _ := pluginErrorsToReport(inputPlugin, outputPlugin, instanceID, entries(line), time.Time{}, now, window)
			Expect(errorKinds(found)).To(Equal(wantKinds))
		},
		Entry("write flow: tagged line of the output",
			"uns", "ads", `level=error msg="x" error_kind="ads::internal_bug" error_owner=umh path=root.output`, []string{"ads::internal_bug"}),
		Entry("write flow: untagged degrading line of the output",
			"uns", "ads", `level=error msg="failed to write to PLC" path=root.output`, []string{"ads::unclassified"}),
		Entry("write flow: degrading line of the input",
			"uns", "ads", `level=error msg="failed to consume from kafka" path=root.input`, []string{}),
		Entry("read flow: tagged line of the output",
			"ads", "uns", `level=error msg="x" error_kind="ads::internal_bug" error_owner=umh path=root.output`, []string{}),
	)

	It("tags the event with the plugin name and feature of the component that logged the line", func() {
		line := `level=error msg="failed to write to PLC" path=root.output`

		found, _ := pluginErrorsToReport("uns", "ads", instanceID, entries(line), time.Time{}, now, window)
		Expect(found).To(HaveLen(1))
		Expect(found[0].pluginName).To(Equal("ads"))
		Expect(found[0].feature).To(Equal("beckhoff-ads"))
		Expect(found[0].instanceID).To(Equal(instanceID))
	})

	It("queues each error_kind once per bridge within the debounce window", func() {
		line := `level=warning msg="x" error_kind="ads::read_gap" error_owner=umh path=root.input`

		found, _ := pluginErrorsToReport("ads", "", instanceID, entries(line, line), time.Time{}, now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::read_gap"}))

		found, _ = pluginErrorsToReport("ads", "", instanceID, entries(line), time.Time{}, now.Add(time.Minute), window)
		Expect(found).To(BeEmpty())

		found, _ = pluginErrorsToReport("ads", "", instanceID+"-other", entries(line), time.Time{}, now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::read_gap"}), "another bridge has its own debounce")
	})

	It("scans the window again after the wall clock steps back", func() {
		line := `level=warning msg="x" error_kind="ads::read_gap" error_owner=umh path=root.input`

		found, scannedUntil := pluginErrorsToReport("ads", "", instanceID, entries(line), now.Add(time.Hour), now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::read_gap"}))
		Expect(scannedUntil).To(BeTemporally("<", now))
	})

	It("queues two different error_kinds on one bridge within an hour", func() {
		first := entries(`level=warning msg="x" error_kind="ads::read_gap" error_owner=umh path=root.input`)
		found, scannedUntil := pluginErrorsToReport("ads", "", instanceID, first, time.Time{}, now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::read_gap"}))

		later := now.Add(5 * time.Minute)
		second := []s6service.LogEntry{first[0], {
			Timestamp: later.Add(-time.Second),
			Content:   `level=error msg="x" error_kind="ads::protocol_decode" error_owner=umh path=root.input`,
		}}
		found, _ = pluginErrorsToReport("ads", "", instanceID, second, scannedUntil, later, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::protocol_decode"}))
	})

	It("finds every reportable line, not only the first", func() {
		logs := entries(
			`level=error msg="PLC dropped an established connection, transport down" error_kind="ads::connection_dropped" error_owner=user path=root.input`,
			`level=error msg="session disconnected, reconnecting; no data is read until it succeeds" error_kind="ads::session_disconnected" error_owner=user path=root.input`,
			`level=warning msg="notification target symbol no longer in cache; skipping parse" error_kind="ads::symbol_cache_miss" error_owner=umh path=root.input`,
		)

		found, _ := pluginErrorsToReport("ads", "", instanceID, logs, time.Time{}, now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::connection_dropped", "ads::session_disconnected", "ads::symbol_cache_miss"}))
		Expect(found[2].triggerMessage).To(ContainSubstring("no longer in cache"))
	})

	It("scans only lines newer than scannedUntil and inside the window", func() {
		logs := []s6service.LogEntry{
			{Timestamp: now.Add(-20 * time.Minute), Content: `level=error msg="x" error_kind="ads::too_old" error_owner=umh path=root.input`},
			{Timestamp: now.Add(-3 * time.Minute), Content: `level=error msg="x" error_kind="ads::already_scanned" error_owner=umh path=root.input`},
			{Timestamp: now.Add(-1 * time.Minute), Content: `level=error msg="x" error_kind="ads::new" error_owner=umh path=root.input`},
			{Timestamp: now.Add(-30 * time.Second), Content: `level=info msg="newest line" path=root.input`},
		}

		found, scannedUntil := pluginErrorsToReport("ads", "", instanceID, logs, now.Add(-3*time.Minute), now, window)
		Expect(errorKinds(found)).To(Equal([]string{"ads::new"}))
		Expect(scannedUntil).To(Equal(now.Add(-30 * time.Second)))

		found, again := pluginErrorsToReport("ads", "", instanceID, logs, scannedUntil, now, window)
		Expect(found).To(BeEmpty())
		Expect(again).To(Equal(scannedUntil))
	})

	// The 8 message forms of UMH-CORE-45M (47 events), with the fields the
	// plugin adds after ENG-7561. Each form has its own error_kind, with
	// owner user.
	DescribeTable("UMH-CORE-45M message forms are queued under their own error_kind",
		func(line, wantKind string) {
			found, _ := pluginErrorsToReport("ads", "", instanceID, entries(line), time.Time{}, now, window)
			Expect(errorKinds(found)).To(Equal([]string{wantKind}))
			Expect(found[0].errorOwner).To(Equal(errfield.OwnerUser))
		},
		Entry("discovery timeout",
			`time="2026-10-27T09:20:23Z" level=error msg="Failed to connect to ads: [error_kind=ads::target_unreachable error_owner=user] connecting to PLC (10.0.0.1:48898): creating the ADS session failed: discovery failed: identify: read udp 0.0.0.0:48899: i/o timeout" @service=benthos label="" path=root.input`, "ads::target_unreachable"),
		Entry("heartbeat",
			`time="2026-10-27T09:20:23Z" level=warning msg="no notification heartbeat within the allowed window; re-subscribing" @service=benthos error_kind="ads::heartbeat_resubscribe" error_owner=user label="" path=root.input`, "ads::heartbeat_resubscribe"),
		Entry("connection dropped",
			`time="2026-10-26T20:19:14Z" level=error msg="PLC dropped an established connection, transport down" @service=benthos error=EOF error_kind="ads::connection_dropped" error_owner=user framesPeer=0 framesPrimary=5424830 label="" localPort=33770 path=root.input targetPort=801 uptime=152h5m40.294311809s`, "ads::connection_dropped"),
		Entry("session disconnected",
			`time="2026-10-26T20:19:14Z" level=error msg="session disconnected, reconnecting; no data is read until it succeeds" @service=benthos error_kind="ads::session_disconnected" error_owner=user flapCount=0 label="" path=root.input`, "ads::session_disconnected"),
		Entry("target port not found",
			`time="2026-10-27T09:20:23Z" level=error msg="send request failed" @service=benthos error="AMS router: 0x0006: target port not found, ADS server not started" error_kind="ads::target_port_not_found" error_owner=user label="" path=root.input`, "ads::target_port_not_found"),
		Entry("reconnect failing",
			`time="2026-10-27T09:20:23Z" level=warning msg="reconnect dial/start failed, retrying" @service=benthos attempt=3 error_kind="ads::reconnect_failing" error_owner=user label="" path=root.input`, "ads::reconnect_failing"),
		Entry("symbol not found",
			`time="2026-10-27T09:20:23Z" level=warning msg="error getting symbol for batch notification" @service=benthos error="ADS error 0x710: symbol not found" error_kind="ads::symbol_config" error_owner=user label="" path=root.input`, "ads::symbol_config"),
		Entry("route registration",
			`time="2026-10-27T09:20:23Z" level=error msg="connecting to PLC (10.0.0.1:48898): route registration failed with error code 1796; hint: set hostIP to the address the PLC sees" @service=benthos error_kind="ads::route_fault" error_owner=user label="" path=root.input`, "ads::route_fault"),
	)
})

// Sentry groups issues by the message, so it must vary only by error_kind.
var _ = Describe("Benthos plugin error message", func() {
	It("contains the error_kind and nothing else that varies", func() {
		Expect(pluginError("ads::symbol_config").Error()).To(Equal("benthos plugin error ads::symbol_config"))
	})
})

var _ = Describe("Benthos plugin error delivery to Sentry", func() {
	var transport *gosentry.MockTransport

	BeforeEach(func() {
		transport = &gosentry.MockTransport{}
		client, err := gosentry.NewClient(gosentry.ClientOptions{
			Dsn:       "https://test@sentry.io/123",
			Transport: transport,
		})
		Expect(err).NotTo(HaveOccurred())

		gosentry.CurrentHub().PushScope()
		gosentry.CurrentHub().BindClient(client)
		DeferCleanup(func() { gosentry.CurrentHub().PopScope() })
	})

	// eventsOf returns the Sentry events of one bridge; other specs may report
	// to Sentry too.
	eventsOf := func(instanceID string) []*gosentry.Event {
		var events []*gosentry.Event

		for _, e := range transport.Events() {
			if e.Tags["instance_id"] == instanceID {
				events = append(events, e)
			}
		}

		return events
	}

	It("sends one event per error_kind, with its owner", func() {
		now := time.Now()
		// The debouncer is package-wide, so the spec uses its own bridge.
		instanceID := fmt.Sprintf("bridge-delivery-%d", GinkgoRandomSeed())
		logs := []s6service.LogEntry{
			{Timestamp: now.Add(-2 * time.Minute), Content: `level=warning msg="timed out waiting for initial samples; 1 symbols not yet received: [MAIN.fTemp]" error_kind="ads::no_initial_samples" error_owner=umh path=root.input`},
			{Timestamp: now.Add(-time.Minute), Content: `level=warning msg="failed to resolve metadata for ADS symbol \"MAIN.fTemp\": ADS error 0x710: symbol not found" error_kind="ads::symbol_config" error_owner=user path=root.input`},
		}

		reportPluginErrorsAsync("ads", "", instanceID, logs, time.Time{}, now, 10*time.Minute, nil)

		eventsOfBridge := func() []*gosentry.Event { return eventsOf(instanceID) }

		Eventually(eventsOfBridge).Should(HaveLen(2))
		Consistently(eventsOfBridge, 200*time.Millisecond).Should(HaveLen(2))

		events := map[string]*gosentry.Event{}
		for _, e := range eventsOfBridge() {
			events[e.Tags["error.kind"]] = e
		}

		Expect(events).To(HaveKey("ads::symbol_config"))
		Expect(events["ads::symbol_config"].Tags).To(HaveKeyWithValue("error.owner", "user"))

		Expect(events).To(HaveKey("ads::no_initial_samples"))
		event := events["ads::no_initial_samples"]
		Expect(event.Message).To(Equal("benthos plugin error ads::no_initial_samples"))
		Expect(event.Exception).NotTo(BeEmpty())
		Expect(event.Exception[0].Type).To(Equal("benthos plugin error ads::no_initial_samples"))
		Expect(event.Fingerprint).To(ContainElement("trigger: ads::no_initial_samples"))
		Expect(event.Tags).To(HaveKeyWithValue("feature", "beckhoff-ads"))
		Expect(event.Tags).To(HaveKeyWithValue("error.kind", "ads::no_initial_samples"))
		Expect(event.Tags).To(HaveKeyWithValue("error.owner", "umh"))
		Expect(event.Contexts["extra"]).To(HaveKeyWithValue("log_message", []string{logs[0].Content}))
	})

	It("reports a tagged warning from IsBenthosLogsFine once, and a later line too", func() {
		cfg := config.BenthosConfig{
			FSMInstanceConfig:    config.FSMInstanceConfig{Name: fmt.Sprintf("logs-scan-test-ads-%d", GinkgoRandomSeed())},
			BenthosServiceConfig: benthosserviceconfig.BenthosServiceConfig{Input: map[string]any{"ads": map[string]any{}}},
		}
		instance := NewBenthosInstanceWithService(cfg, benthos_service.NewDefaultBenthosService(cfg.Name))

		start := time.Date(2026, 11, 13, 10, 22, 18, 500_000_000, time.UTC)
		now := start.Add(20 * time.Second)
		warning := s6service.LogEntry{
			Timestamp: start.Add(5 * time.Second),
			Content:   `level=warning msg="timed out waiting for initial samples; 1 symbols not yet received: [MAIN.fTemp]" @service=benthos error_kind="ads::no_initial_samples" error_owner=umh path=root.input`,
		}
		instance.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo = s6service.ServiceInfo{Status: s6service.ServiceUp, LastChangedAt: start, Uptime: 20}
		instance.ObservedState.ServiceInfo.BenthosStatus.BenthosLogs = []s6service.LogEntry{warning}

		kinds := func() []string {
			var kinds []string
			for _, e := range eventsOf(cfg.Name) {
				kinds = append(kinds, e.Tags["error.kind"])
			}

			return kinds
		}

		fine, _ := instance.IsBenthosLogsFine(now, constants.BenthosLogWindow)
		Expect(fine).To(BeTrue())
		Eventually(kinds).Should(Equal([]string{"ads::no_initial_samples"}))

		instance.IsBenthosLogsFine(now, constants.BenthosLogWindow)

		later := s6service.LogEntry{
			Timestamp: now.Add(5 * time.Second),
			Content:   `level=warning msg="x" @service=benthos error_kind="ads::read_gap" error_owner=umh path=root.input`,
		}
		instance.ObservedState.ServiceInfo.BenthosStatus.BenthosLogs = []s6service.LogEntry{warning, later}
		instance.IsBenthosLogsFine(now.Add(10*time.Second), constants.BenthosLogWindow)

		Eventually(kinds).Should(ConsistOf("ads::no_initial_samples", "ads::read_gap"))
		Consistently(kinds, 200*time.Millisecond).Should(HaveLen(2))
	})
})
