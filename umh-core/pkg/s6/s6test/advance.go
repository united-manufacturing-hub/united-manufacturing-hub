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

package s6test

import "time"

// A dueTime is the earliest of the times given to consider.
type dueTime struct {
	time  time.Time
	found bool
}

func (d *dueTime) consider(candidate time.Time) {
	if !d.found || candidate.Before(d.time) {
		d.time = candidate
		d.found = true
	}
}

// advanceTo applies every change that was due up to now, in time order. Every
// change made meanwhile sees the time it was due as f.now.
func (f *Fake) advanceTo(now time.Time) {
	for {
		due := f.nextDue()
		if !due.found || due.time.After(now) {
			break
		}

		f.now = due.time
		f.settle()
	}

	if now.After(f.now) {
		f.now = now
	}
}

// settle makes every change that s6 makes at f.now.
func (f *Fake) settle() {
	for f.stepSvscan() || f.stepSupervisors() || f.stepProcesses() {
	}
}

// nextDue returns the time of the next change that s6 makes without a call.
// It is after f.now, because settle made every change that was due.
func (f *Fake) nextDue() dueTime {
	var due dueTime

	f.considerSvscan(&due)

	for _, supervisor := range f.supervisors {
		f.considerSupervisor(&due, supervisor)
	}

	for _, candidate := range f.processes {
		if candidate.canExit() {
			due.consider(candidate.exit.Time)
		}
	}

	return due
}

func (f *Fake) considerSvscan(due *dueTime) {
	if f.svscan.frozen || f.svscan.stuck {
		return
	}

	if !f.svscan.scanAt.IsZero() {
		due.consider(f.svscan.scanAt)
	}

	for _, service := range f.svscan.services {
		if service.active && service.supervisor == nil {
			due.consider(service.startAt)
		}
	}
}
