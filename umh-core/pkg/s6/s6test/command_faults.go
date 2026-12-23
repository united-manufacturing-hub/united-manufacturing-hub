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

import (
	"fmt"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// FillControlFIFO fills the control FIFO of the supervisor with bytes that s6
// ignores. A supervisor that runs empties it at once, so a test freezes the
// supervisor first. It reports whether the supervisor runs.
func (f *Fake) FillControlFIFO(name s6.ServiceName, kind s6.Supervisor) bool {
	return f.injectIntoProcess(name, supervisorRole(kind), "fill the control FIFO", func(target *process) {
		target.supervisor.control.fill(f.settings.FIFOCapacity)
	})
}

// FillSvscanFIFO fills the control FIFO of s6-svscan with bytes that s6
// ignores. A test freezes s6-svscan first, because it otherwise empties the
// FIFO at once.
func (f *Fake) FillSvscanFIFO() {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: "fill the control FIFO of s6-svscan"}, func() {
		f.svscan.control.fill(f.settings.FIFOCapacity)
	})
}

// SetSvscanFrozen sets whether s6-svscan is stopped, as by SIGSTOP. It then
// neither scans nor starts supervisors. s6-svscanctl still succeeds until the
// control FIFO is full.
func (f *Fake) SetSvscanFrozen(frozen bool) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("s6-svscan frozen: %t", frozen)}, func() { f.svscan.frozen = frozen })
}

// SetSvscanStuck sets whether s6-svscan is frozen and s6-svscanctl blocks.
func (f *Fake) SetSvscanStuck(stuck bool) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("s6-svscan stuck: %t", stuck)}, func() { f.svscan.stuck = stuck })
}

// SetCommandsIgnoreCancellation sets whether every s6-svc and s6-svscanctl
// blocks, also after its context has ended, until the fault is turned off.
// Settings.BlockingCallsReturnAtOnce does not change that.
func (f *Fake) SetCommandsIgnoreCancellation(ignore bool) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("commands ignore cancellation: %t", ignore)}, func() { f.commandsIgnoreCancellation = ignore })
}
