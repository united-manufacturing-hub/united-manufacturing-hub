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

// inject records a fault and applies it.
func (f *Fake) inject(fault Action, apply func()) {
	fault.Kind = ActionFault
	f.record(fault)
	apply()
}

// injectIntoProcess applies a fault to the oldest process of the service with
// the role. It reports false, and records nothing, when there is none.
func (f *Fake) injectIntoProcess(name s6.ServiceName, role s6.ProcessRole, detail string, apply func(target *process)) bool {
	f.enter()
	defer f.leave()

	for _, candidate := range f.processes {
		if candidate.dir.name == name.String() && candidate.role == role {
			fault := Action{Service: name.String(), PID: candidate.pid, Role: role, Detail: detail}
			f.inject(fault, func() { apply(candidate) })

			return true
		}
	}

	return false
}

// KillProcess sends SIGKILL to the process of the service with the role, as
// the kernel does when it runs out of memory. It reports whether there was one.
func (f *Fake) KillProcess(name s6.ServiceName, role s6.ProcessRole) bool {
	return f.injectIntoProcess(name, role, "kill", f.kill)
}

// ExitMain makes the main process of the service exit with exitCode. It
// reports whether there was one.
func (f *Fake) ExitMain(name s6.ServiceName, exitCode int) bool {
	return f.injectIntoProcess(name, s6.RoleMain, "exit", func(target *process) {
		f.scheduleExit(target, f.now, s6.Exit{ExitCode: exitCode})
	})
}

// Freeze stops the process of the service with the role, as SIGSTOP does. It
// reports whether there was one.
func (f *Fake) Freeze(name s6.ServiceName, role s6.ProcessRole) bool {
	return f.injectIntoProcess(name, role, "freeze", func(target *process) { target.frozen = true })
}

// Resume lets a frozen process of the service continue. It reports whether
// there was a process with the role.
func (f *Fake) Resume(name s6.ServiceName, role s6.ProcessRole) bool {
	return f.injectIntoProcess(name, role, "resume", func(target *process) { target.frozen = false })
}

// IgnoreSIGTERM makes the process of the service with the role ignore SIGTERM
// until it exits. It reports whether there was one.
func (f *Fake) IgnoreSIGTERM(name s6.ServiceName, role s6.ProcessRole) bool {
	return f.injectIntoProcess(name, role, "ignore SIGTERM", func(target *process) { target.ignoresTerm = true })
}

// SetStuck sets whether the process of the service with the role is stuck in a
// kernel call, in which not even SIGKILL ends it. It reports whether there was
// one.
func (f *Fake) SetStuck(name s6.ServiceName, role s6.ProcessRole, stuck bool) bool {
	return f.injectIntoProcess(name, role, fmt.Sprintf("stuck in the kernel: %t", stuck), func(target *process) { target.stuck = stuck })
}

// SetFinishExits125 sets whether the finish script of the service exits with
// 125 from now on, by which it tells s6 not to start the process again.
func (f *Fake) SetFinishExits125(name s6.ServiceName, exits125 bool) {
	f.enter()
	defer f.leave()

	fault := Action{Service: name.String(), Detail: fmt.Sprintf("finish exits 125: %t", exits125)}
	f.inject(fault, func() { f.finishExits125[name.String()] = exits125 })
}
