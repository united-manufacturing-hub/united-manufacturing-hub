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

package state_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	exampleparent "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/example/exampleparent"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/workers/example/exampleparent/state"
)

const stopListedChildrenCount = 2

var stopListedConfig = exampleparent.ExampleparentConfig{ChildrenCount: stopListedChildrenCount}

func stopListedSnapshot(observed fsmv2.Observation[exampleparent.ExampleparentStatus], base config.BaseDesiredState) fsmv2.Snapshot {
	return fsmv2.Snapshot{
		Observed: observed,
		Desired: &fsmv2.WrappedDesiredState[exampleparent.ExampleparentConfig]{
			BaseDesiredState: base,
			Config:           stopListedConfig,
		},
	}
}

var (
	stopListedIDSet = fsmv2.Observation[exampleparent.ExampleparentStatus]{
		Status:          exampleparent.ExampleparentStatus{ID: "parent"},
		ChildrenHealthy: 1,
	}
	stopListedRunningElapsed = fsmv2.Observation[exampleparent.ExampleparentStatus]{
		MetricsEmbedder: deps.MetricsEmbedder{Metrics: deps.MetricsContainer{Framework: deps.FrameworkMetrics{
			TimeInCurrentStateMs: (state.RunningDuration + time.Second).Milliseconds(),
		}}},
	}
	stopListedDisabled = config.BaseDesiredState{Disabled: true}
)

var _ = DescribeTable("a state of exampleparent that stops its children lists them with Enabled=false",
	func(stopState fsmv2.State[any, any], snap fsmv2.Snapshot) {
		result := stopState.Next(snap)

		Expect(result.Children).To(HaveLen(stopListedChildrenCount), "an empty list would delete the children")

		for _, child := range result.Children {
			Expect(child.Enabled).To(BeFalse(), "child %s is not stopped", child.Name)
		}
	},
	Entry("Stopped before its wait is over",
		&state.StoppedState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, config.BaseDesiredState{})),
	Entry("Stopped while disabled",
		&state.StoppedState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, stopListedDisabled)),
	Entry("TryingToStop while children still run",
		&state.TryingToStopState{}, stopListedSnapshot(stopListedIDSet, config.BaseDesiredState{})),
	Entry("TryingToStop before its stop action",
		&state.TryingToStopState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, config.BaseDesiredState{})),
	Entry("TryingToStart while disabled",
		&state.TryingToStartState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, stopListedDisabled)),
	Entry("Running while disabled",
		&state.RunningState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, stopListedDisabled)),
	Entry("Running after its running duration",
		&state.RunningState{}, stopListedSnapshot(stopListedRunningElapsed, config.BaseDesiredState{})),
	Entry("Degraded while disabled",
		&state.DegradedState{}, stopListedSnapshot(fsmv2.Observation[exampleparent.ExampleparentStatus]{}, stopListedDisabled)),
)
