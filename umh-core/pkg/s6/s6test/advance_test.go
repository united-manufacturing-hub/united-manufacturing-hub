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

func actionsOfKind(fake *s6test.Fake, kind s6test.ActionKind) []s6test.Action {
	var found []s6test.Action

	for _, action := range fake.Actions() {
		if action.Kind == kind {
			found = append(found, action)
		}
	}

	return found
}

var _ = Describe("Changes that s6 makes on its own", func() {
	itInBubble("applies a change at the time it was due, also when no call was made since", func() {
		fake, library := newFake(s6test.Settings{})
		started := time.Now()

		linkAndRescan(library, serviceA)
		writeServiceFiles(library, serviceA)
		time.Sleep(time.Minute)

		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		starts := actionsOfKind(fake, s6test.ActionProcessStart)
		Expect(starts).To(HaveLen(2))
		Expect(starts[0].Time).To(Equal(started.Add(4 * time.Second)))
	})

	itInBubble("applies no change before it is due", func() {
		_, library := newFake(s6test.Settings{})
		linkAndRescan(library, serviceA)
		writeServiceFiles(library, serviceA)
		time.Sleep(4*time.Second - time.Nanosecond)

		Expect(library.SupervisorCount(ctx)).To(BeZero())
	})

	itInBubble("scans again 60 s after a scan that found too many services", func() {
		_, library := newFake(s6test.Settings{SupervisorLimit: 3})
		writeServiceFiles(library, serviceA)
		linkAndRescan(library, serviceA)
		writeServiceFiles(library, serviceB)
		linkAndRescan(library, serviceB)
		Expect(library.Unlink(ctx, workerIdentity, serviceB)).To(Succeed())
		Expect(library.RemoveServiceDir(ctx, serviceB)).To(Succeed())
		writeFile(library, serviceB, s6.DirService, "run", "")
		Expect(library.Link(ctx, workerIdentity, serviceB)).To(Succeed())

		time.Sleep(59 * time.Second)
		Expect(library.SupervisorCount(ctx)).To(Equal(2))

		time.Sleep(time.Second)
		Expect(library.SupervisorCount(ctx)).To(Equal(3))
	})
})
