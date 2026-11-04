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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

var _ = Describe("Benthos log classification", func() {
	DescribeTable("parseErrorFields",
		func(line, wantKind, wantOwner string) {
			errorKind, errorOwner := parseErrorFields(line)
			Expect(errorKind).To(Equal(wantKind))
			Expect(errorOwner).To(Equal(wantOwner))
		},
		Entry("quoted kind as the logfmt writer emits it",
			`time="2026-10-26T20:19:14Z" level=warning msg="timed out waiting for initial samples; 3 symbols not yet received: [MAIN.fTemp MAIN.fPress MAIN.bRun]" @service=benthos error_kind="ads::no_initial_samples" error_owner=umh label="" path=root.input`,
			"ads::no_initial_samples", errorOwnerUMH),
		Entry("quoted kind at the end of the line",
			`level=error msg="x" error_owner=user error_kind="ads::connection_dropped"`,
			"ads::connection_dropped", errorOwnerUser),
		Entry("quoted owner",
			`level=warning msg="x" error_kind="ads::symbol_config" error_owner="user"`,
			"ads::symbol_config", errorOwnerUser),
		Entry("logfmt fields after msg",
			`level=warning msg="timed out waiting for initial samples; 3 symbols not yet received: [MAIN.fTemp]" @service=benthos error_kind=ads::no_initial_samples error_owner=umh path=root.input`,
			"ads::no_initial_samples", errorOwnerUMH),
		Entry("fields at the end of the line",
			`level=error msg="PLC dropped an established connection, transport down" error_kind=ads::connection_dropped error_owner=user`,
			"ads::connection_dropped", errorOwnerUser),
		Entry("owner before kind",
			`level=warning msg="x" error_owner=user error_kind=ads::symbol_config`,
			"ads::symbol_config", errorOwnerUser),
		Entry("tokens inside the quoted msg of a Benthos connect error",
			`level=error msg="Failed to connect to ads: [error_kind=ads::target_unreachable error_owner=user] connecting to PLC (10.0.0.1:48898): creating the ADS session failed: dial tcp 10.0.0.1:48898: i/o timeout" @service=benthos`,
			"ads::target_unreachable", errorOwnerUser),
		Entry("kind with more than two segments",
			`level=error msg="x" error_kind=opcua::session::closed error_owner=unknown`,
			"opcua::session::closed", ErrorOwnerUnknown),
		Entry("valid kind without owner counts as unknown",
			`level=warning msg="x" error_kind=ads::read_gap`,
			"ads::read_gap", ErrorOwnerUnknown),
		Entry("an owner outside umh, user and unknown counts as unknown",
			`level=warning msg="x" error_kind=ads::read_gap error_owner=bug`,
			"ads::read_gap", ErrorOwnerUnknown),
		Entry("untagged line", `level=warning msg="failed to read"`, "", ""),
		Entry("kind without :: is invalid",
			`level=warning msg="x" error_kind=ads error_owner=user`, "", ""),
		Entry("kind with upper case is invalid",
			`level=warning msg="x" error_kind=ads::Symbol error_owner=user`, "", ""),
		Entry("owner without kind is ignored",
			`level=warning msg="x" error_owner=umh`, "", ""),
	)

	DescribeTable("IsLogsFine for a single line",
		func(line string, wantFine bool) {
			service := NewDefaultBenthosService("test")
			now := time.Now()
			logs := []s6service.LogEntry{{Timestamp: now.Add(-time.Minute), Content: line}}

			fine, entry := service.IsLogsFine(logs, now, 5*time.Minute)
			Expect(fine).To(Equal(wantFine))

			if !wantFine {
				Expect(entry.Content).To(Equal(line))
			}
		},
		// Degrade rule.
		Entry("user error degrades",
			`level=error msg="PLC dropped an established connection, transport down" error_kind="ads::connection_dropped" error_owner=user`, false),
		Entry("umh error degrades",
			`level=error msg="x" error_kind="ads::internal_bug" error_owner=umh`, false),
		Entry("untagged error degrades",
			`level=error msg="reading 4 symbols failed: boom"`, false),
		Entry("umh warning does not degrade",
			`level=warning msg="x" error_kind="ads::internal_bug" error_owner=umh`, true),
		Entry("unknown warning does not degrade",
			`level=warning msg="x" error_kind="ads::unclassified" error_owner=unknown`, true),
		Entry("warning with kind and no owner does not degrade",
			`level=warning msg="x" error_kind="ads::unclassified"`, true),
		Entry("user warning does not degrade",
			`level=warning msg="batch read returned no results for 4 symbols, falling back to individual reads" error_kind="ads::batch_read_fallback" error_owner=user`, true),
		Entry("tagged warning with a critical substring does not degrade",
			`level=warning msg="failed to resolve metadata for ADS symbol \"MAIN.fTemp\": ADS error 0x710: symbol not found" error_kind="ads::symbol_config" error_owner=user`, true),
		Entry("untagged warning with a critical substring degrades",
			`level=warning msg="failed to read from PLC" @service=benthos`, false),
		Entry("untagged warning without a critical substring does not degrade",
			`level=warning msg="slow read" @service=benthos`, true),
		Entry("info line with fields does not degrade",
			`level=info msg="x" error_kind="ads::internal_bug" error_owner=umh`, true),

		// The five ADS warnings from ENG-7454, tagged as the plugin tags them.
		// None of them degrades, whatever its owner.
		Entry("ADS: failed to resolve symbol metadata",
			`time="2026-10-26T20:19:14Z" level=warning msg="failed to resolve metadata for ADS symbol \"MAIN.fTemp\": ADS error 0x710: symbol not found" @service=benthos error_kind="ads::symbol_config" error_owner=user label="" path=root.input`, true),
		Entry("ADS: notification symbol skipped",
			`time="2026-10-26T20:19:14Z" level=warning msg="notification symbol \"MAIN.fTemp\" skipped (check symbol name): batch symbol unresolved" @service=benthos error_kind="ads::symbol_config" error_owner=user label="" path=root.input`, true),
		Entry("ADS: notification symbol rejected",
			`time="2026-10-26T20:19:14Z" level=warning msg="notification symbol \"MAIN.fTemp\" rejected by PLC: ADS error 0x710" @service=benthos error_kind="ads::symbol_config" error_owner=user label="" path=root.input`, true),
		Entry("ADS: no initial samples",
			`time="2026-10-26T20:19:14Z" level=warning msg="timed out waiting for initial samples; 3 symbols not yet received: [MAIN.fTemp MAIN.fPress MAIN.bRun]" @service=benthos error_kind="ads::no_initial_samples" error_owner=umh label="" path=root.input`, true),
		Entry("ADS: batch read gap",
			`time="2026-10-26T20:19:14Z" level=warning msg="batch read produced no value for symbol \"MAIN.fTemp\"; the other 3 symbols are unaffected: batch returned no result" @service=benthos error_kind="ads::read_gap" error_owner=umh label="" path=root.input`, true),

		// Untagged lines from older benthos-umh versions.
		Entry("untagged ADS: failed to resolve symbol metadata",
			`level=warning msg="Failed to resolve metadata for ADS symbol" @service=benthos`, true),
		Entry("untagged ADS: no initial samples",
			`level=warning msg="Timed out waiting for initial samples; 3 symbols not yet received" @service=benthos`, true),
	)

	It("ignores a degrading line outside the window", func() {
		service := NewDefaultBenthosService("test")
		now := time.Now()
		logs := []s6service.LogEntry{{
			Timestamp: now.Add(-10 * time.Minute),
			Content:   `level=error msg="x" error_kind="ads::internal_bug" error_owner=umh`,
		}}

		fine, _ := service.IsLogsFine(logs, now, 5*time.Minute)
		Expect(fine).To(BeTrue())
	})
})
