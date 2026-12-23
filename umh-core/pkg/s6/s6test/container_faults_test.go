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

package s6test_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

var _ = Describe("An external deletion", func() {
	itInBubble("of the service directory leaves the link and the running processes", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.DeleteServiceDir(serviceA)

		Expect(library.ServiceDirExists(ctx, serviceA)).To(BeFalse())
		Expect(library.ReadLink(ctx, serviceA)).To(Equal(s6.LinkState{Exists: true}))
		Expect(roles(library, serviceA)).To(HaveLen(4))
		Expect(actionsOfKind(fake, s6test.ActionRemoveServiceDir)).To(BeEmpty())
	})

	itInBubble("of the service directory lets a directory of the same name get its own supervisors", func() {
		fake, library := newRunningService(s6test.Settings{})
		oldPID := runningPID(library, serviceA)
		fake.DeleteServiceDir(serviceA)
		writeServiceFiles(library, serviceA)
		Expect(library.Rescan(ctx)).To(Succeed())

		Expect(library.SupervisorCount(ctx)).To(Equal(4))
		Expect(runningPID(library, serviceA)).NotTo(Or(BeZero(), Equal(oldPID)))
	})

	itInBubble("of the link leaves the supervisors until RescanAndPrune", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.DeleteLink(serviceA)

		Expect(library.Links(ctx)).To(BeEmpty())
		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		Expect(library.RescanAndPrune(ctx)).To(Succeed())
		Expect(library.SupervisorCount(ctx)).To(BeZero())
	})
})

var _ = Describe("A container restart", func() {
	itInBubble("keeps the service and log directories and drops processes and links", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		Expect(library.WriteLogConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		statusBefore := readStatus(library, serviceA)

		fake.RestartContainer()
		time.Sleep(time.Minute)

		Expect(library.Links(ctx)).To(BeEmpty())
		Expect(library.SupervisorCount(ctx)).To(BeZero())
		Expect(roles(library, serviceA)).To(BeEmpty())
		Expect(runningPID(library, serviceA)).To(BeZero())

		Expect(library.ReadConfigEntryName(ctx, serviceA)).To(Equal("dataFlow/a"))
		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-a": "dataFlow/a"}))
		Expect(readStatus(library, serviceA)).To(Equal(statusBefore))
	})

	itInBubble("lets the service start again after a new link", func() {
		fake, library := newRunningService(s6test.Settings{})
		send(library, serviceA, s6.Library.Start)
		fake.RestartContainer()
		linkAndRescan(library, serviceA)

		Expect(readStatus(library, serviceA).PID).To(Equal(runningPID(library, serviceA)))

		starts := actionsOfKind(fake, s6test.ActionProcessStart)
		Expect(starts[len(starts)-1].LastCommand).To(BeEmpty())
		Expect(starts[len(starts)-2].LastCommand).To(BeEmpty())
	})
})
