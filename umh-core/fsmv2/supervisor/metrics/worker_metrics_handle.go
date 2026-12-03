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
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

// WorkerMetricsHandle exports one worker's metrics to Prometheus under the worker's hierarchy path.
type WorkerMetricsHandle struct {
	exporter      *WorkerMetricsExporter
	hierarchyPath string
}

// NewWorkerMetricsHandle returns the handle through which the worker at hierarchyPath exports its metrics.
func NewWorkerMetricsHandle(hierarchyPath string) *WorkerMetricsHandle {
	return &WorkerMetricsHandle{exporter: workerMetricsExporter, hierarchyPath: hierarchyPath}
}

// Export exports observed's worker metrics. No-op if observed does not implement MetricsHolder.
func (h *WorkerMetricsHandle) Export(observed fsmv2.ObservedState) {
	holder, ok := observed.(deps.MetricsHolder)
	if !ok {
		return
	}

	metrics := holder.GetWorkerMetrics()
	if metrics.Counters == nil && metrics.Gauges == nil {
		return
	}

	h.exporter.export(h.hierarchyPath, &metrics)
}
