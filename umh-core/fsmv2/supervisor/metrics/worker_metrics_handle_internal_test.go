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

package metrics

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

const (
	handleTestPath          = "handle-internal-test(worker)"
	handleTestGauge         = "handle_internal_test_gauge"
	handleTestGaugeMetric   = "umh_fsmv2_worker_" + handleTestGauge
	handleTestCounter       = "handle_internal_test_counter"
	handleTestCounterMetric = "umh_fsmv2_worker_" + handleTestCounter
)

var _ = Describe("WorkerMetricsHandle", func() {
	var (
		registry *prometheus.Registry
		exporter *WorkerMetricsExporter
	)

	BeforeEach(func() {
		registry = prometheus.NewRegistry()
		exporter = newWorkerMetricsExporter(registry)
	})

	seriesValues := func(metricName string) []float64 {
		families, err := registry.Gather()
		ExpectWithOffset(1, err).NotTo(HaveOccurred())

		var values []float64

		for _, family := range families {
			if family.GetName() != metricName {
				continue
			}

			for _, metric := range family.GetMetric() {
				if metric.GetGauge() != nil {
					values = append(values, metric.GetGauge().GetValue())
				}

				if metric.GetCounter() != nil {
					values = append(values, metric.GetCounter().GetValue())
				}
			}
		}

		return values
	}

	exportGauge := func(handle *WorkerMetricsHandle, value float64) {
		exporter.export(handle, &deps.Metrics{Gauges: map[string]float64{handleTestGauge: value}})
	}

	exportCounter := func(handle *WorkerMetricsHandle, value int64) {
		exporter.export(handle, &deps.Metrics{Counters: map[string]int64{handleTestCounter: value}})
	}

	It("deletes the series on release", func() {
		worker := exporter.claim(handleTestPath)
		exportGauge(worker, 1)
		exportCounter(worker, 1)

		worker.Release()

		Expect(seriesValues(handleTestGaugeMetric)).To(BeEmpty())
		Expect(seriesValues(handleTestCounterMetric)).To(BeEmpty())
	})

	It("drops an export that arrives after release", func() {
		removedWorker := exporter.claim(handleTestPath)
		exportGauge(removedWorker, 1)

		removedWorker.Release()
		exportGauge(removedWorker, 1)

		Expect(seriesValues(handleTestGaugeMetric)).To(BeEmpty())
	})

	It("keeps a worker added again at the same path from the removed worker's exports and release", func() {
		removedWorker := exporter.claim(handleTestPath)
		addedWorker := exporter.claim(handleTestPath)
		exportGauge(addedWorker, 1)

		exportGauge(removedWorker, 99)
		removedWorker.Release()

		Expect(seriesValues(handleTestGaugeMetric)).To(ConsistOf(1.0))
	})

	It("starts a worker added again at the same path from its own counter values", func() {
		removedWorker := exporter.claim(handleTestPath)
		exportCounter(removedWorker, 100)
		removedWorker.Release()

		addedWorker := exporter.claim(handleTestPath)
		exportCounter(addedWorker, 3)

		Expect(seriesValues(handleTestCounterMetric)).To(ConsistOf(3.0))
	})

	It("deletes the previous owner's series and counter values when a new worker claims the path", func() {
		previousOwner := exporter.claim(handleTestPath)
		exportGauge(previousOwner, 5)
		exportCounter(previousOwner, 100)

		newOwner := exporter.claim(handleTestPath)
		Expect(seriesValues(handleTestGaugeMetric)).To(BeEmpty())

		exportCounter(newOwner, 3)

		Expect(seriesValues(handleTestCounterMetric)).To(ConsistOf(3.0))
	})
})
