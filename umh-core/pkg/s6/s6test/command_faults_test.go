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
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

const commandLimit = 5 * time.Second

// blockedCommands makes a command block and runs it.
var blockedCommands = map[string]func(ctx context.Context, fake *s6test.Fake, library s6.Library) error{
	"Stop on a full control FIFO": func(ctx context.Context, fake *s6test.Fake, library s6.Library) error {
		fake.Freeze(serviceA, s6.RoleSupervisor)
		fake.FillControlFIFO(serviceA, s6.MainSupervisor)

		return library.Stop(ctx, serviceA, s6.MainSupervisor)
	},
	"Rescan with s6-svscan stuck": func(ctx context.Context, fake *s6test.Fake, library s6.Library) error {
		fake.SetSvscanStuck(true)

		return library.Rescan(ctx)
	},
	"Rescan on a full control FIFO": func(ctx context.Context, fake *s6test.Fake, library s6.Library) error {
		fake.SetSvscanFrozen(true)
		fake.FillSvscanFIFO()

		return library.Rescan(ctx)
	},
}

var _ = Describe("A blocked command", func() {
	for _, name := range sortedKeys(blockedCommands) {
		runBlocked := blockedCommands[name]

		itInBubble(name+" returns when its context ends", func() {
			fake, library := newRunningService(s6test.Settings{})

			limited, cancel := context.WithTimeout(ctx, commandLimit)
			defer cancel()

			started := time.Now()

			Expect(runBlocked(limited, fake, library)).To(MatchError(context.DeadlineExceeded))
			Expect(time.Since(started)).To(Equal(commandLimit))
		})

		itInBubble(name+" returns the same error at once with BlockingCallsReturnAtOnce", func() {
			fake, library := newRunningService(s6test.Settings{BlockingCallsReturnAtOnce: true})
			started := time.Now()

			Expect(runBlocked(ctx, fake, library)).To(MatchError(context.DeadlineExceeded))
			Expect(time.Since(started)).To(BeZero())
		})
	}

	itInBubble("succeeds once the supervisor reads its control FIFO again", func() {
		fake, library := newRunningService(s6test.Settings{})

		limited, cancel := context.WithTimeout(ctx, longerThanAnyLimit)
		defer cancel()

		started := time.Now()

		time.AfterFunc(time.Second, func() { fake.Resume(serviceA, s6.RoleSupervisor) })

		Expect(blockedCommands["Stop on a full control FIFO"](limited, fake, library)).To(Succeed())
		Expect(time.Since(started)).To(Equal(time.Second))
		Expect(readStatus(library, serviceA).WantUp).To(BeFalse())
	})

	itInBubble("that ignores its cancellation returns only when the fault ends", func() {
		fake, library := newRunningService(s6test.Settings{BlockingCallsReturnAtOnce: true})

		limited, cancel := context.WithTimeout(ctx, commandLimit)
		defer cancel()

		fake.SetCommandsIgnoreCancellation(true)

		started := time.Now()

		time.AfterFunc(time.Minute, func() { fake.SetCommandsIgnoreCancellation(false) })

		Expect(library.Stop(limited, serviceA, s6.MainSupervisor)).To(MatchError(context.DeadlineExceeded))
		Expect(time.Since(started)).To(Equal(time.Minute))
		Expect(readStatus(library, serviceA).WantUp).To(BeTrue())
	})
})

var _ = Describe("A frozen s6-svscan", func() {
	itInBubble("accepts requests and handles them once it is resumed", func() {
		fake, library := newFake(s6test.Settings{})
		writeServiceFiles(library, serviceA)
		fake.SetSvscanFrozen(true)
		linkAndRescan(library, serviceA)

		time.Sleep(time.Minute)
		Expect(library.SupervisorCount(ctx)).To(BeZero())

		fake.SetSvscanFrozen(false)
		Expect(library.SupervisorCount(ctx)).To(Equal(2))
	})

	itInBubble("accepts 32,768 calls of RescanAndPrune", func() {
		fake, library := newFake(s6test.Settings{BlockingCallsReturnAtOnce: true})
		fake.SetSvscanFrozen(true)

		for range 32768 {
			Expect(library.RescanAndPrune(ctx)).To(Succeed())
		}

		Expect(library.Rescan(ctx)).To(MatchError(context.DeadlineExceeded))
	})
})
