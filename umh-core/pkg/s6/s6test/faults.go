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

import "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"

// inject records a fault and applies it.
func (f *Fake) inject(service string, detail string, apply func()) {
	f.record(Action{Kind: ActionFault, Service: service, Detail: detail})
	apply()
}

// injectIntoProcess applies a fault to the oldest process of the service with
// the role. It reports false, and records nothing, when there is none.
func (f *Fake) injectIntoProcess(name s6.ServiceName, role s6.ProcessRole, detail string, apply func(target *process)) bool {
	f.enter()
	defer f.leave()

	for _, candidate := range f.processes {
		if candidate.dir.name == name.String() && candidate.role == role {
			f.inject(name.String(), detail+" "+string(role), func() { apply(candidate) })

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
