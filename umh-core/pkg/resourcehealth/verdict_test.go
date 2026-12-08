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
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
)

var degradedVerdict = resourcehealth.Verdict{
	State:       resourcehealth.StateDegraded,
	Attribution: resourcehealth.AttributionHost,
	Causes: []resourcehealth.Cause{{
		Kind:        kindHostFull,
		Instrument:  instrumentHostUsed,
		Unit:        unitFraction,
		Attribution: resourcehealth.AttributionHost,
		Value:       0.92,
	}},
}

var _ = Describe("Verdict JSON", func() {
	It("writes a healthy verdict as its state alone", func() {
		encoded, err := json.Marshal(resourcehealth.Verdict{State: resourcehealth.StateHealthy})
		Expect(err).ToNot(HaveOccurred())

		Expect(encoded).To(MatchJSON(`{"state":"healthy"}`))
	})

	It("writes a degraded verdict with its attribution and causes", func() {
		encoded, err := json.Marshal(degradedVerdict)
		Expect(err).ToNot(HaveOccurred())

		Expect(encoded).To(MatchJSON(`{
			"state": "degraded",
			"attribution": "host",
			"causes": [{"kind": "host-full", "instrument": "host-used", "unit": "fraction", "attribution": "host", "value": 0.92}]
		}`))
	})

	It("reads back the object it writes", func() {
		encoded, err := json.Marshal(degradedVerdict)
		Expect(err).ToNot(HaveOccurred())

		var decoded resourcehealth.Verdict
		Expect(json.Unmarshal(encoded, &decoded)).To(Succeed())

		Expect(decoded).To(Equal(degradedVerdict))
	})

	It("rejects a document that is not a verdict object", func() {
		var decoded resourcehealth.Verdict

		Expect(json.Unmarshal([]byte(`"degraded"`), &decoded)).ToNot(Succeed())
		Expect(json.Unmarshal([]byte(`42`), &decoded)).ToNot(Succeed())
	})
})
