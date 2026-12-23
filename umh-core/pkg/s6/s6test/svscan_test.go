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
	"io/fs"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

var _ = Describe("Links", func() {
	itInBubble("shows a link and whether its target exists", func() {
		_, library := newFake(s6test.Settings{})
		Expect(library.ReadLink(ctx, serviceA)).To(Equal(s6.LinkState{}))

		Expect(library.Link(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.ReadLink(ctx, serviceA)).To(Equal(s6.LinkState{Exists: true}))

		writeServiceFiles(library, serviceA)
		Expect(library.ReadLink(ctx, serviceA)).To(Equal(s6.LinkState{Exists: true, TargetExists: true}))
		Expect(library.Links(ctx)).To(Equal([]string{"benthos-a"}))

		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.ReadLink(ctx, serviceA)).To(Equal(s6.LinkState{}))
	})

	itInBubble("refuses a second link of the same name, as symlink(2) does", func() {
		_, library := newFake(s6test.Settings{})
		Expect(library.Link(ctx, workerIdentity, serviceA)).To(Succeed())

		Expect(library.Link(ctx, workerIdentity, serviceA)).To(MatchError(fs.ErrExist))
	})

	itInBubble("records the caller and the worker that asked for the link and the unlink", func() {
		fake, _ := newFake(s6test.Settings{})
		controller := fake.Library("scandir")

		Expect(controller.Link(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(controller.Unlink(ctx, "scandirworker", serviceA)).To(Succeed())

		actions := fake.Actions()
		Expect(actions).To(HaveLen(2))
		Expect(actions[0].Identity).To(Equal("scandir"))
		Expect(actions[0].RequestedBy).To(Equal(workerIdentity))
		Expect(actions[1].RequestedBy).To(Equal("scandirworker"))
	})
})

var _ = Describe("s6-svscan", func() {
	itInBubble("starts both supervisors of a linked service at a rescan and not before", func() {
		_, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)
		Expect(library.Link(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.SupervisorCount(ctx)).To(BeZero())

		Expect(library.Rescan(ctx)).To(Succeed())

		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeTrue())
		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.LogSupervisor)).To(BeTrue())
		Expect(library.SupervisorCount(ctx)).To(Equal(2))
	})

	itInBubble("starts no log supervisor for a service without a log subdirectory", func() {
		_, library := newFake(s6test.Settings{})
		writeFile(library, serviceA, s6.DirService, "run", "")
		linkAndRescan(library, serviceA)

		Expect(library.SupervisorCount(ctx)).To(Equal(1))
	})

	itInBubble("keeps the supervisors of an unlinked service at Rescan and ends them at RescanAndPrune", func() {
		_, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)
		linkAndRescan(library, serviceA)
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())

		Expect(library.Rescan(ctx)).To(Succeed())
		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		Expect(library.RescanAndPrune(ctx)).To(Succeed())
		Expect(library.SupervisorCount(ctx)).To(BeZero())
	})

	itInBubble("starts no supervisor while one link has no target", func() {
		_, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)
		Expect(library.Link(ctx, workerIdentity, serviceB)).To(Succeed())
		linkAndRescan(library, serviceA)

		Expect(library.SupervisorCount(ctx)).To(BeZero())
	})

	itInBubble("starts no service of a scan that finds more than the limit", func() {
		_, library := newFake(s6test.Settings{SupervisorLimit: 3})
		writeServiceFiles(library, serviceA)
		linkAndRescan(library, serviceA)
		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		writeServiceFiles(library, serviceB)
		linkAndRescan(library, serviceB)

		Expect(library.SupervisorCount(ctx)).To(Equal(2))
	})
})
