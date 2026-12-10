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

package execution

import (
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

func (ae *ActionExecutor) TestSetMetricsInterval(d time.Duration) {
	ae.metricsInterval = d
}

func (ae *ActionExecutor) TestSetActionTimeout(actionID string, timeout time.Duration) {
	ae.mu.Lock()
	defer ae.mu.Unlock()

	ae.timeouts[actionID] = timeout
}

// TestRunCompletionCallback runs the callback set with SetOnActionComplete with result. DO NOT USE in production code.
func (ae *ActionExecutor) TestRunCompletionCallback(result deps.ActionResult) {
	ae.mu.Lock()
	callback := ae.onActionComplete
	ae.mu.Unlock()

	callback(result)
}
