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
	"sync"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
)

// pendingAction is the action the gate waits for. It exists only while an action is pending.
type pendingAction struct {
	finishedAt   time.Time
	name         string
	blockedTicks int64
}

// actionGate holds the pending action and the worker's action history. One
// mutex covers both, so recordResult and startCollection each take one
// consistent step.
type actionGate struct {
	pending *pendingAction
	history *deps.InMemoryActionHistoryRecorder
	mu      sync.Mutex
}

func newActionGate(history *deps.InMemoryActionHistoryRecorder) *actionGate {
	return &actionGate{history: history}
}

// arm runs before the enqueue, so a completion that arrives at once still finds the action pending.
func (g *actionGate) arm(actionName string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.pending = &pendingAction{name: actionName}
}

func (g *actionGate) release() (blockedTicks int64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.pending == nil {
		return 0
	}

	blockedTicks = g.pending.blockedTicks
	g.pending = nil

	return blockedTicks
}

// recordResult records the result and its finish time in one step, and
// startCollection takes a collection's start time and the recorded results in
// one step under the same lock. A result then appears exactly once, in the
// first observation that started after the action finished.
func (g *actionGate) recordResult(result deps.ActionResult) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.history.Record(result)

	if g.pending == nil {
		return
	}

	// result.Timestamp is taken before the result is recorded, so a collection between them would miss it.
	g.pending.finishedAt = time.Now()
}

func (g *actionGate) startCollection() (startedAt time.Time, actionHistory []deps.ActionResult) {
	g.mu.Lock()
	defer g.mu.Unlock()

	return time.Now(), g.history.Drain()
}

func (g *actionGate) pendingSnapshot() (pendingAction, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.pending == nil {
		return pendingAction{}, false
	}

	return *g.pending, true
}

func (g *actionGate) hasPending() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.pending != nil
}

func (g *actionGate) recordBlocked() (blockedTicks int64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.pending == nil {
		return 0
	}

	g.pending.blockedTicks++

	return g.pending.blockedTicks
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

func (s *Supervisor[TObserved, TDesired]) actionGateBlocks(workerCtx *WorkerContext[TObserved, TDesired], collectionStartedAt time.Time) bool {
	gate := workerCtx.actionGate

	pending, isPending := gate.pendingSnapshot()
	if !isPending {
		return false
	}

	actionFinished := !pending.finishedAt.IsZero()
	if actionFinished && collectionStartedAt.After(pending.finishedAt) {
		blockedTicks := gate.release()

		s.logger.Debug("action_gating_cleared",
			deps.String("action_id", pending.name),
			deps.Int64("waited_ticks", blockedTicks),
			deps.String("action_finished_at", pending.finishedAt.Format(time.RFC3339Nano)),
			deps.String("new_observation_collection_started_at", collectionStartedAt.Format(time.RFC3339Nano)))

		return false
	}

	s.recordActionGateBlocked(gate, pending, collectionStartedAt)

	return true
}

func (s *Supervisor[TObserved, TDesired]) recordActionGateBlocked(gate *actionGate, pending pendingAction, collectionStartedAt time.Time) {
	blockedTicks := gate.recordBlocked()

	if blockedTicks == 1 {
		s.logger.Debug("fsm_progression_paused",
			deps.Reason("waiting_for_fresh_observation"),
			deps.String("explanation", "FSM waits for an observation collected after the last action finished. "+
				"This log appears once per gating cycle."))
	}

	s.logTrace("action_gating_blocked",
		deps.String("action_id", pending.name),
		deps.Int64("blocked_count", blockedTicks),
		deps.Bool("action_finished", !pending.finishedAt.IsZero()),
		deps.String("action_finished_at", pending.finishedAt.Format(time.RFC3339Nano)),
		deps.String("current_observation_collection_started_at", collectionStartedAt.Format(time.RFC3339Nano)))
}
