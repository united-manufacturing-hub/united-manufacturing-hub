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

package s6

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Links in the scan directory", func() {
	ctx := context.Background()

	newLibraryWithScanDir := func() (*library, Paths) {
		library, paths := newTestLibrary()
		Expect(os.MkdirAll(paths.ScanDir, 0o755)).To(Succeed())

		return library, paths
	}

	It("links the service directory into the scan directory", func() {
		library, paths := newLibraryWithScanDir()
		writeRaw(paths, testService, "run", nil)

		Expect(library.Link(ctx, "benthos-a-gen1", testService)).To(Succeed())

		target, err := os.Readlink(filepath.Join(paths.ScanDir, "benthos-a"))
		Expect(err).NotTo(HaveOccurred())
		Expect(target).To(Equal(filepath.Join(paths.Repository, "benthos-a")))

		state, err := library.ReadLink(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(state).To(Equal(LinkState{Exists: true, TargetExists: true}))
	})

	It("reports a link without a target", func() {
		library, _ := newLibraryWithScanDir()
		Expect(library.Link(ctx, "benthos-a-gen1", testService)).To(Succeed())

		state, err := library.ReadLink(ctx, testService)

		Expect(err).NotTo(HaveOccurred())
		Expect(state).To(Equal(LinkState{Exists: true, TargetExists: false}))
	})

	It("reports a missing link", func() {
		library, _ := newLibraryWithScanDir()

		state, err := library.ReadLink(ctx, testService)

		Expect(err).NotTo(HaveOccurred())
		Expect(state).To(Equal(LinkState{}))
	})

	It("removes the link and keeps the service directory, and counts a missing link as removed", func() {
		library, paths := newLibraryWithScanDir()
		writeRaw(paths, testService, "run", nil)
		Expect(library.Link(ctx, "benthos-a-gen1", testService)).To(Succeed())

		Expect(library.Unlink(ctx, "benthos-a-gen1", testService)).To(Succeed())

		Expect(filepath.Join(paths.ScanDir, "benthos-a")).NotTo(BeAnExistingFile())
		Expect(filepath.Join(paths.Repository, "benthos-a")).To(BeADirectory())
		Expect(library.Unlink(ctx, "benthos-a-gen1", testService)).To(Succeed())
	})

	It("lists the entries of the scan directory", func() {
		library, _ := newLibraryWithScanDir()
		Expect(library.Link(ctx, "benthos-b-gen1", otherService)).To(Succeed())
		Expect(library.Link(ctx, "benthos-a-gen1", testService)).To(Succeed())

		names, err := library.Links(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(names).To(Equal([]string{"benthos-a", "benthos-b"}))
	})
})
