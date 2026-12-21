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

package models_test

import (
	"encoding/json"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	benthossvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
)

var _ = Describe("FeatureUsage", func() {
	It("omits featureUsage from Core JSON when nil", func() {
		core := models.Core{
			FeatureUsage: nil,
		}

		data, err := json.Marshal(core)
		Expect(err).NotTo(HaveOccurred())

		var raw map[string]interface{}
		Expect(json.Unmarshal(data, &raw)).To(Succeed())

		Expect(raw).NotTo(HaveKey("featureUsage"))
	})

	It("ships no fsmv2CpuEnabled key", func() {
		usage := models.FeatureUsage{
			ConfigBackupEnabled: true,
		}

		data, err := json.Marshal(usage)
		Expect(err).NotTo(HaveOccurred())

		var raw map[string]json.RawMessage
		Expect(json.Unmarshal(data, &raw)).To(Succeed())

		Expect(raw).NotTo(HaveKey("fsmv2CpuEnabled"))
	})

	It("serializes the FSMv2 memory monitor flag under the JSON key fsmv2MemoryMonitorEnabled", func() {
		data, err := json.Marshal(models.FeatureUsage{FSMv2MemoryMonitorEnabled: true})
		Expect(err).NotTo(HaveOccurred())

		var raw map[string]interface{}
		Expect(json.Unmarshal(data, &raw)).To(Succeed())

		Expect(raw).To(HaveKeyWithValue("fsmv2MemoryMonitorEnabled", true))
	})

	// The telemetry key must carry what benthossvc.FSMv2BenthosMetricsEnabled()
	// reads, the function main.go fills this field from: unset reads as on,
	// false as off.
	DescribeTable("reporting USE_FSMV2_BENTHOS_METRICS under the JSON key fsmv2BenthosMetricsEnabled",
		func(value string, want bool) {
			prior, present := os.LookupEnv("USE_FSMV2_BENTHOS_METRICS")

			DeferCleanup(func() {
				if present {
					_ = os.Setenv("USE_FSMV2_BENTHOS_METRICS", prior)
				} else {
					_ = os.Unsetenv("USE_FSMV2_BENTHOS_METRICS")
				}
			})

			if value == "" {
				_ = os.Unsetenv("USE_FSMV2_BENTHOS_METRICS")
			} else {
				_ = os.Setenv("USE_FSMV2_BENTHOS_METRICS", value)
			}

			enabled, err := benthossvc.FSMv2BenthosMetricsEnabled()
			Expect(err).NotTo(HaveOccurred())

			data, err := json.Marshal(models.FeatureUsage{FSMv2BenthosMetricsEnabled: enabled})
			Expect(err).NotTo(HaveOccurred())

			var raw map[string]interface{}
			Expect(json.Unmarshal(data, &raw)).To(Succeed())

			Expect(raw).To(HaveKeyWithValue("fsmv2BenthosMetricsEnabled", want))
		},
		Entry("unset reads as on", "", true),
		Entry("false reads as off", "false", false),
	)

	It("serializes the historian adoption fields", func() {
		usage := models.FeatureUsage{
			HistorianConfigured:  true,
			HistorianBridgeCount: 3,
		}

		data, err := json.Marshal(usage)
		Expect(err).NotTo(HaveOccurred())

		var raw map[string]interface{}
		Expect(json.Unmarshal(data, &raw)).To(Succeed())

		Expect(raw).To(HaveKeyWithValue("historianConfigured", true))
		Expect(raw).To(HaveKeyWithValue("historianBridgeCount", float64(3)))
	})
})
