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

package generator

import (
	"context"
	"fmt"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	fsmv2historian "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/historian"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"go.uber.org/zap"
)

var historianMaxObservationAge = fsmv2.MaxObservationAge(fsmv2historian.PollInterval)

// HistorianFromFSMv2 reads the historian monitor child's observed state from the
// fsmv2 store and maps it to models.Historian. It returns nil (omitting the
// section) when no historian is configured, the client is unavailable, no
// observation exists yet, the monitor was removed, or the read fails.
func HistorianFromFSMv2(ctx context.Context, log *zap.SugaredLogger) *models.Historian {
	client := fsmv2client.GetClient()
	if client == nil {
		return nil
	}

	obs, freshness, err := fsmv2client.GetFresh[simple.Status[fsmv2historian.TimescaleStatus]](ctx, client, fsmv2historian.Ref, historianMaxObservationAge)
	if err != nil {
		log.Warnw("historian status: failed to read observed state", "error", err)

		return nil
	}

	hasObservation := freshness == fsmv2client.Fresh || freshness == fsmv2client.Stale
	if !hasObservation {
		return nil
	}

	status := obs.Status
	result := status.Result

	// A stale observation is degraded regardless of its last-seen verdict: the
	// monitor stopped reporting, so the endpoint's reachability is unknown.
	degraded := status.Degraded || freshness == fsmv2client.Stale

	healthCat := models.Active
	observedState := "active"
	message := status.Reason

	if degraded {
		healthCat = models.Degraded
		observedState = "degraded"

		if freshness == fsmv2client.Stale {
			message = fmt.Sprintf("historian monitor observation is stale (older than %s)", historianMaxObservationAge)
		}
	}

	timescale := models.Timescale{
		Health: &models.Health{
			Message:       message,
			ObservedState: observedState,
			DesiredState:  "active",
			Category:      healthCat,
		},
		Host: result.Host,
		Port: result.Port,
	}

	if freshness == fsmv2client.Fresh {
		addCheckResult(&timescale, result)
		addDatabaseFigures(&timescale, result)
	}

	return &models.Historian{Timescale: timescale}
}

// addCheckResult copies the result of a connection check that is still fresh.
func addCheckResult(timescale *models.Timescale, result fsmv2historian.TimescaleStatus) {
	timescale.Reachable = &result.Reachable
	timescale.Auth = &result.Auth

	// Poll measures the latency only when the query succeeds; LatencyMs is 0 otherwise.
	latencyMeasured := result.Auth == models.TimescaleAuthValid
	if latencyMeasured {
		timescale.Latency = &result.LatencyMs
	}
}

// addDatabaseFigures copies the figures the monitor read and leaves the others
// absent, so the console never shows a figure nobody read.
func addDatabaseFigures(timescale *models.Timescale, result fsmv2historian.TimescaleStatus) {
	if result.DatabaseOccupiedDiskBytes != nil {
		timescale.DatabaseOccupiedDiskBytes = *result.DatabaseOccupiedDiskBytes
	}

	summary := result.Summary
	if summary == nil {
		return
	}

	timescale.TableNames = summary.TableNames
	timescale.Versions = summary.Versions
	timescale.HistorianOccupiedDiskBytes = summary.HistorianOccupiedDiskBytes
	timescale.DataSpanSeconds = summary.DataSpanSeconds
	timescale.JobCount = &summary.JobCount
	timescale.FailedJobCount = &summary.FailedJobCount
}
