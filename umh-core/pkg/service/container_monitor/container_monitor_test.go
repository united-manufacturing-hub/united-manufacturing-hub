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

package container_monitor_test

import (
	"context"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/container_monitor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
)

var _ = Describe("Container Monitor Service", func() {
	var (
		service      *container_monitor.ContainerMonitorService
		mockFS       *filesystem.MockFileSystem
		ctx          context.Context
		testDataPath string
		err          error
	)

	BeforeEach(func() {
		mockFS = filesystem.NewMockFileSystem()
		ctx = context.Background()

		// Create a temporary directory for the test
		testDataPath, err = os.MkdirTemp("", "container-monitor-test")
		Expect(err).NotTo(HaveOccurred())

		// Create the service with the test data path
		service = container_monitor.NewContainerMonitorServiceWithPath(mockFS, testDataPath)
	})

	AfterEach(func() {
		// Clean up the temporary directory
		err := os.RemoveAll(testDataPath)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("GetStatus", func() {
		Context("with the mock filesystem", func() {
			It("should degrade CPU health when no CPU worker is running", func() {
				service = container_monitor.NewContainerMonitorServiceWithPath(mockFS, testDataPath)

				status, err := service.GetStatus(ctx)
				Expect(err).ToNot(HaveOccurred())
				Expect(status.CPU).ToNot(BeNil())
				Expect(status.CPUHealth).To(Equal(models.Degraded))
				Expect(status.OverallHealth).To(Equal(models.Degraded))
			})

			It("should contain memory metrics", func() {
				status, err := service.GetStatus(ctx)
				Expect(err).ToNot(HaveOccurred())
				Expect(status.Memory).ToNot(BeNil())
				Expect(status.Memory.CGroupTotalBytes).To(BeNumerically(">", 0))
			})

			It("should contain disk metrics", func() {
				Skip("Skipping disk metrics test as this cannot be mocked, gopsutil cannot be used with a mock")
				status, err := service.GetStatus(ctx)
				Expect(err).ToNot(HaveOccurred())
				Expect(status.Disk).ToNot(BeNil())
				Expect(status.Disk.DataPartitionTotalBytes).To(BeNumerically(">", 0))
			})

			It("should set architecture from runtime", func() {
				Skip("Skipping architecture test")
				status, err := service.GetStatus(ctx)
				Expect(err).ToNot(HaveOccurred())
				expectedArch := models.ContainerArchitecture(os.Getenv("GOARCH"))
				if expectedArch == "" {
					expectedArch = models.ArchitectureAmd64 // Default in most test environments
				}
				Expect(status.Architecture).To(Equal(expectedArch))
			})
		})
	})

	// This test is designed to be run manually to check real system metrics
	Describe("MANUAL_TEST: Real System Container Status", func() {
		BeforeEach(func() {
			Skip("This test is meant to be run manually. Remove this Skip() to run.")
		})

		It("should print real container metrics for manual inspection", func() {
			// Use the real filesystem implementation instead of mocks
			realFS := filesystem.NewDefaultService()
			realService := container_monitor.NewContainerMonitorServiceWithPath(realFS, "/workspaces/united-manufacturing-hub")

			container, err := realService.GetStatus(ctx)
			Expect(err).ToNot(HaveOccurred())
			Expect(container).ToNot(BeNil())

			// Print all metrics for manual inspection
			GinkgoWriter.Printf("\n=== CONTAINER MONITOR REAL METRICS ===\n")
			GinkgoWriter.Printf("Hardware ID: %s\n", container.Hwid)
			GinkgoWriter.Printf("Architecture: %s\n", container.Architecture)

			GinkgoWriter.Printf("\n--- CPU Metrics ---\n")
			if container.CPU != nil && container.CPU.CPUHealth != nil {
				GinkgoWriter.Printf("Avg Usage (cores): %.2f\n", container.CPU.CPUHealth.AvgUsageCores)
				GinkgoWriter.Printf("Logical CPUs: %.2f\n", container.CPU.CPUHealth.LogicalCpus)
			} else if container.CPU != nil {
				GinkgoWriter.Printf("CPU metrics unmeasured\n")
			} else {
				GinkgoWriter.Printf("CPU metrics unavailable\n")
			}

			GinkgoWriter.Printf("\n--- Memory Metrics ---\n")
			if container.Memory != nil {
				GinkgoWriter.Printf("CGroup Total: %d bytes (%.2f GB)\n",
					container.Memory.CGroupTotalBytes,
					float64(container.Memory.CGroupTotalBytes)/1024/1024/1024)
				GinkgoWriter.Printf("CGroup Used: %d bytes (%.2f GB)\n",
					container.Memory.CGroupUsedBytes,
					float64(container.Memory.CGroupUsedBytes)/1024/1024/1024)
				GinkgoWriter.Printf("Memory Usage: %.2f%%\n",
					float64(container.Memory.CGroupUsedBytes)/float64(container.Memory.CGroupTotalBytes)*100)
			} else {
				GinkgoWriter.Printf("Memory metrics unavailable\n")
			}

			GinkgoWriter.Printf("\n--- Disk Metrics ---\n")
			if container.Disk != nil {
				GinkgoWriter.Printf("Data Partition Total: %d bytes (%.2f GB)\n",
					container.Disk.DataPartitionTotalBytes,
					float64(container.Disk.DataPartitionTotalBytes)/1024/1024/1024)
				GinkgoWriter.Printf("Data Partition Used: %d bytes (%.2f GB)\n",
					container.Disk.DataPartitionUsedBytes,
					float64(container.Disk.DataPartitionUsedBytes)/1024/1024/1024)
				GinkgoWriter.Printf("Disk Usage: %.2f%%\n",
					float64(container.Disk.DataPartitionUsedBytes)/float64(container.Disk.DataPartitionTotalBytes)*100)
			} else {
				GinkgoWriter.Printf("Disk metrics unavailable - /data directory may not exist\n")
			}
			GinkgoWriter.Printf("=================================\n")
		})
	})
})
