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

//go:build !darwin

package filesystem

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Disk usage verification", func() {
	It("reports the usage of the filesystem that holds the path", func() {
		usage, err := NewDefaultService().DiskUsage(context.Background(), GinkgoT().TempDir())

		Expect(err).NotTo(HaveOccurred())
		Expect(usage.TotalBytes).To(BeNumerically(">", 0))
		Expect(usage.UsedBytes).To(BeNumerically("<=", usage.TotalBytes))
	})

	It("reports the statfs-based usage of the path", func() {
		usage, err := macOSAdjustedDiskUsage(GinkgoT().TempDir())

		Expect(err).NotTo(HaveOccurred())
		Expect(usage.TotalBytes).To(BeNumerically(">", 0))
		Expect(usage.UsedBytes).To(BeNumerically("<=", usage.TotalBytes))
	})

	It("fails for a path that does not exist", func() {
		_, err := NewDefaultService().DiskUsage(context.Background(), "/no/such/path/exists")

		Expect(err).To(HaveOccurred())
	})
})
