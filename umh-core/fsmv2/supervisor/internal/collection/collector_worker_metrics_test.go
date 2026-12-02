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

package collection_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/internal/collection"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor/metrics"
)

const (
	exportTestWorkerType = "collectorexport"
	exportTestCounter    = "collector_export_test_counter"
	exportTestGauge      = "collector_export_test_gauge"
)

// workerSeriesValues returns the values of the umh_fsmv2_worker_<name> series of hierarchyPath in the default
// Prometheus registry. A series is a counter or a gauge, and the getter of the other kind returns 0.
func workerSeriesValues(name, hierarchyPath string) []float64 {
	families, err := prometheus.DefaultGatherer.Gather()
	ExpectWithOffset(1, err).NotTo(HaveOccurred())

	var values []float64

	for _, family := range families {
		if family.GetName() != "umh_fsmv2_worker_"+name {
			continue
		}

		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "hierarchy_path" && label.GetValue() == hierarchyPath {
					values = append(values, metric.GetCounter().GetValue()+metric.GetGauge().GetValue())
				}
			}
		}
	}

	return values
}

var _ = Describe("Collector worker-metrics export", func() {
	It("puts the metrics a worker records on /metrics after a collection", func() {
		identity := deps.Identity{
			ID:            "collector-export",
			Name:          "collector-export",
			WorkerType:    exportTestWorkerType,
			HierarchyPath: "collector-export(" + exportTestWorkerType + ")",
		}

		bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, identity)
		bd.MetricsRecorder().IncrementCounter(exportTestCounter, 4)
		bd.MetricsRecorder().SetGauge(exportTestGauge, 2.5)

		handle := metrics.ClaimWorkerMetrics(identity.HierarchyPath)
		DeferCleanup(handle.Release)

		c := collection.NewCollector[fsmv2.Observation[struct{}]](collection.CollectorConfig[fsmv2.Observation[struct{}]]{
			Worker:               &wrappingTestWorker{baseDeps: bd, observed: fsmv2.NewObservation(struct{}{})},
			Identity:             identity,
			WorkerMetrics:        handle,
			Store:                supervisor.CreateTestTriangularStoreForWorkerType(exportTestWorkerType),
			Logger:               deps.NewNopFSMLogger(),
			ObservationInterval:  time.Hour,
			ObservationTimeout:   3 * time.Second,
			DesiredStateProvider: wrappingDesiredProvider(),
		})

		Expect(c.Start(context.Background())).To(Succeed())
		DeferCleanup(c.Stop, context.Background())
		Expect(c.CollectFinalObservation(context.Background())).To(Succeed())

		Expect(workerSeriesValues(exportTestCounter, identity.HierarchyPath)).To(ConsistOf(4.0))
		Expect(workerSeriesValues(exportTestGauge, identity.HierarchyPath)).To(ConsistOf(2.5))
	})
})
