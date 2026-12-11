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

package supervisor

import (
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

// armActionGate runs before the enqueue, so a completion that arrives at once still finds the action pending.
func (s *Supervisor[TObserved, TDesired]) armActionGate(workerCtx *WorkerContext[TObserved, TDesired], actionID string) {
	workerCtx.mu.Lock()
	defer workerCtx.mu.Unlock()

	workerCtx.pendingActionID = actionID
	workerCtx.actionFinishedAt = time.Time{}
}

func (s *Supervisor[TObserved, TDesired]) releaseActionGate(workerCtx *WorkerContext[TObserved, TDesired]) (blockedTicks int64) {
	workerCtx.mu.Lock()
	defer workerCtx.mu.Unlock()

	blockedTicks = workerCtx.gatingBlockedCount

	if !workerCtx.actionGateExitBlockedSince.IsZero() {
		workerCtx.actionGateExitBlockedEarlier += time.Since(workerCtx.actionGateExitBlockedSince)
		workerCtx.actionGateExitBlockedSince = time.Time{}
	}

	workerCtx.pendingActionID = ""
	workerCtx.actionFinishedAt = time.Time{}
	workerCtx.gatingExplainedOnce = false
	workerCtx.gatingBlockedCount = 0

	return blockedTicks
}

// recordActionResult records the result and its finish time in one step under
// w.mu, and startCollection takes a collection's start time and the recorded
// results in one step under the same lock. A result then appears exactly once,
// in the first observation that started after the action finished.
func (w *WorkerContext[TObserved, TDesired]) recordActionResult(result deps.ActionResult) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.actionHistory.Record(result)

	if result.ActionType != w.pendingActionID {
		return
	}

	// result.Timestamp is taken before the result is recorded, so a collection between them would miss it.
	w.actionFinishedAt = time.Now()
}

func (w *WorkerContext[TObserved, TDesired]) startCollection() (startedAt time.Time, actionHistory []deps.ActionResult) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	return time.Now(), w.actionHistory.Drain()
}

// collectionStartedAt falls back to the end of the collection for an observed state that does not record its start, which only test types not built on fsmv2.NewObservation do.
func collectionStartedAt(observed fsmv2.ObservedState) time.Time {
	startRecorder, recordsStart := observed.(interface{ GetCollectionStartedAt() time.Time })
	if !recordsStart {
		return observed.GetTimestamp()
	}

	startedAt := startRecorder.GetCollectionStartedAt()
	if startedAt.IsZero() {
		return observed.GetTimestamp()
	}

	return startedAt
}

func (s *Supervisor[TObserved, TDesired]) actionGateBlocks(workerCtx *WorkerContext[TObserved, TDesired], collectionStartedAt time.Time, stopsDuringExitDrain bool) bool {
	workerCtx.mu.RLock()
	pendingActionID := workerCtx.pendingActionID
	actionFinishedAt := workerCtx.actionFinishedAt
	workerCtx.mu.RUnlock()

	if pendingActionID == "" {
		return false
	}

	actionFinished := !actionFinishedAt.IsZero()
	if actionFinished && collectionStartedAt.After(actionFinishedAt) {
		blockedTicks := s.releaseActionGate(workerCtx)

		s.logger.Debug("action_gating_cleared",
			deps.String("action_id", pendingActionID),
			deps.Int64("waited_ticks", blockedTicks),
			deps.String("action_finished_at", actionFinishedAt.Format(time.RFC3339Nano)),
			deps.String("new_observation_collection_started_at", collectionStartedAt.Format(time.RFC3339Nano)))

		return false
	}

	if !stopsDuringExitDrain {
		s.recordActionGateBlocked(workerCtx, pendingActionID, actionFinishedAt, collectionStartedAt)

		return true
	}

	exitWait := s.actionGateExitWait(workerCtx)
	if exitWait < s.actionGateExitLimit() {
		s.recordActionGateBlocked(workerCtx, pendingActionID, actionFinishedAt, collectionStartedAt)

		return true
	}

	s.releaseActionGate(workerCtx)

	s.logger.SentryWarn(deps.FeatureFSMv2, workerCtx.identity.HierarchyPath, "action_gate_shutdown_escape",
		deps.String("action_id", pendingActionID),
		deps.Bool("action_finished", actionFinished),
		deps.Duration("waited", exitWait),
		deps.String("observation_collection_started_at", collectionStartedAt.Format(time.RFC3339Nano)))

	return false
}

// actionGateExitLimit is two observation timeouts, so a slow collector can still
// deliver an observation, and at most half of a leaf level's drain budget, so the
// stop states still run within that budget after the escape.
func (s *Supervisor[TObserved, TDesired]) actionGateExitLimit() time.Duration {
	return min(2*s.collectorHealth.observationTimeout, s.gracefulShutdownTimeout/2)
}

// actionGateExitWait adds the gate's current block to its earlier blocks of the worker, so an action a stopping worker starts during the exit does not wait for the limit again.
func (s *Supervisor[TObserved, TDesired]) actionGateExitWait(workerCtx *WorkerContext[TObserved, TDesired]) time.Duration {
	workerCtx.mu.Lock()
	defer workerCtx.mu.Unlock()

	if workerCtx.actionGateExitBlockedSince.IsZero() {
		workerCtx.actionGateExitBlockedSince = time.Now()
	}

	return workerCtx.actionGateExitBlockedEarlier + time.Since(workerCtx.actionGateExitBlockedSince)
}

func (s *Supervisor[TObserved, TDesired]) recordActionGateBlocked(workerCtx *WorkerContext[TObserved, TDesired], pendingActionID string, actionFinishedAt, collectionStartedAt time.Time) {
	workerCtx.mu.Lock()
	explained := workerCtx.gatingExplainedOnce
	workerCtx.gatingExplainedOnce = true
	workerCtx.gatingBlockedCount++
	blockedCount := workerCtx.gatingBlockedCount
	workerCtx.mu.Unlock()

	if !explained {
		s.logger.Debug("fsm_progression_paused",
			deps.Reason("waiting_for_fresh_observation"),
			deps.String("explanation", "FSM waits for an observation collected after the last action finished. "+
				"This log appears once per gating cycle."))
	}

	s.logTrace("action_gating_blocked",
		deps.String("action_id", pendingActionID),
		deps.Int64("blocked_count", blockedCount),
		deps.Bool("action_finished", !actionFinishedAt.IsZero()),
		deps.String("action_finished_at", actionFinishedAt.Format(time.RFC3339Nano)),
		deps.String("current_observation_collection_started_at", collectionStartedAt.Format(time.RFC3339Nano)))
}
