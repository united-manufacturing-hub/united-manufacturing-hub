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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
)

// parentDirectiveKind is what a parent requires of the worker of a child
// supervisor. A later kind includes the earlier ones: a deletion is also a stop.
type parentDirectiveKind int

const (
	parentDirectiveNone parentDirectiveKind = iota
	parentDirectiveStop
	parentDirectiveDelete
)

// parentDirective is the parent's stop or deletion of this supervisor. It only
// rises and is never cleared, so a worker that a restart, a reset or a retried
// re-add creates afterwards gets it too.
type parentDirective struct {
	kind parentDirectiveKind
	// since is when kind was raised to its current value.
	since time.Time
}

func (d parentDirective) stops() bool {
	return d.kind >= parentDirectiveStop
}

func (d parentDirective) deletes() bool {
	return d.kind == parentDirectiveDelete
}

// writeParentDirective sets ShutdownRequested on target for a stop, and also
// Deleted for a deletion. target is a typed desired state or a
// lifecycleFlagsDocument.
func writeParentDirective[TTarget any](directive parentDirective, target *TTarget) {
	if !directive.stops() {
		return
	}

	if requestable, ok := shutdownRequestable(target); ok {
		requestable.SetShutdownRequested(true)
	}

	if !directive.deletes() {
		return
	}

	if marked, ok := deletable(target); ok {
		marked.SetDeleted(true)
	}
}

// lifecycleFlagsDocument is a desired state document that writeParentDirective
// writes into.
type lifecycleFlagsDocument persistence.Document

func (d lifecycleFlagsDocument) SetShutdownRequested(requested bool) {
	d[FieldShutdownRequested] = requested
}

func (d lifecycleFlagsDocument) IsDeleted() bool {
	return d[FieldDeleted] == true
}

func (d lifecycleFlagsDocument) SetDeleted(deleted bool) {
	d[FieldDeleted] = deleted
}

// raiseParentDirective sets the parent's directive to kind unless it already
// is kind or a later one, and reports whether it changed.
func (s *Supervisor[TObserved, TDesired]) raiseParentDirective(kind parentDirectiveKind) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.parentDirective.kind >= kind {
		return false
	}

	s.parentDirective = parentDirective{kind: kind, since: time.Now()}

	return true
}

func (s *Supervisor[TObserved, TDesired]) currentParentDirective() parentDirective {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.parentDirective
}
