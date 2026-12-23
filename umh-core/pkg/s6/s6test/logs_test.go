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
	"fmt"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

var _ = Describe("Log directories", func() {
	itInBubble("keeps the log directory and its config entry name when the service directory is removed", func() {
		_, library := newFake(s6test.Settings{})
		Expect(library.WriteConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		Expect(library.WriteLogConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())

		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())

		Expect(library.LogDirs(ctx)).To(Equal([]string{"benthos-a"}))
		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-a": "dataFlow/a"}))
	})

	itInBubble("removes the log directory of one service only", func() {
		_, library := newFake(s6test.Settings{})
		Expect(library.WriteLogConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		Expect(library.WriteLogConfigEntryName(ctx, serviceB, "dataFlow/b")).To(Succeed())

		Expect(library.RemoveLogs(ctx, serviceA)).To(Succeed())

		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-b": "dataFlow/b"}))
	})
})

var _ = Describe("LogRunScript", func() {
	itInBubble("writes into the log directory of the service, as the real library's script does", func() {
		fake, library := newFake(s6test.Settings{})

		script, err := library.LogRunScript(serviceA, 1<<20)
		Expect(err).NotTo(HaveOccurred())
		Expect(script).To(ContainSubstring(filepath.Join(s6.DefaultPaths().LogRoot, "benthos-a")))
		Expect(s6.NewLibraryProvider(s6.DefaultPaths()).Library(workerIdentity).LogRunScript(serviceA, 1<<20)).To(Equal(script))
		Expect(fake.Actions()).To(BeEmpty())
	})

	for _, size := range []int64{-1, 268435456} {
		itInBubble(fmt.Sprintf("refuses the file size %d", size), func() {
			_, library := newFake(s6test.Settings{})

			_, err := library.LogRunScript(serviceA, size)
			Expect(err).To(MatchError(s6.ErrLogFileSize))
		})
	}
})
