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

// DeleteServiceDir deletes the service directory without a Library call, as a
// user with a shell in the container can.
func (f *Fake) DeleteServiceDir(name s6.ServiceName) {
	f.enter()
	defer f.leave()

	f.inject(Action{Service: name.String(), Detail: "delete the service directory"}, func() {
		f.deleteServiceDir(name.String())
	})
}

// DeleteLink deletes the service's link in the scan directory without a
// Library call.
func (f *Fake) DeleteLink(name s6.ServiceName) {
	f.enter()
	defer f.leave()

	f.inject(Action{Service: name.String(), Detail: "delete the link"}, func() {
		delete(f.links, name.String())
	})
}

// RestartContainer ends every process and removes every link. The service
// directories, the log directories and the faults of files stay. umh-core
// restarts with the container, so a test stops the code under test first.
func (f *Fake) RestartContainer() {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: "restart the container"}, func() {
		f.containerState = newContainerState()

		for _, dir := range f.serviceDirs {
			dir.lastCommands = [2]ActionKind{}
		}
	})
}
