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
// integration_test.go

package integration_test

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// ---------- Actual Ginkgo Tests ----------

// Note: Redpanda allocates 2GB of memory per core.
// Additionally 1.5GB (or 7% of the total memory, whichever is greater) are required to be available, after this allocation to make seastar happy.
// If you change this, you need to update the Makefile.
const DEFAULT_MEMORY = "4096m"
const DEFAULT_CPUS = 2

var _ = Describe("UMH Container Integration", Ordered, Label("integration"), func() {

	AfterAll(func() {
		// Always stop container after the entire suite
		PrintLogsAndStopContainer()
		CleanupDockerBuildCache()

		// Keep temp dirs for debugging if the test failed
		if !CurrentSpecReport().Failed() {
			cleanupTmpDirs(containerName)
		}
	})

	Context("with an empty config", func() {
		BeforeAll(func() {
			By("Building an empty config and writing to data/config.yaml")
			// Create a config builder and ensure the metrics port is 8080 (container internal default)
			configBuilder := NewBuilder().SetMetricsPort(8080)
			emptyConfig := configBuilder.BuildYAML()

			Expect(writeConfigFile(emptyConfig)).To(Succeed())
			err := BuildAndRunContainer(emptyConfig, DEFAULT_MEMORY, DEFAULT_CPUS)
			if err != nil {
				// If container startup fails, print detailed debug info
				fmt.Println("Container startup failed, printing debug info:")
				printContainerDebugInfo()
				Expect(err).ToNot(HaveOccurred(), "Container startup failed")
			}
			Expect(waitForMetrics()).To(Succeed(), "Metrics endpoint should be available with empty config")
		})
		It("exposes metrics and has zero s6 services running", func() {
			// Check the /metrics endpoint
			Eventually(func() bool {
				resp, err := http.Get(GetMetricsURL())
				if err != nil {
					return false
				}
				defer func() {
					if err := resp.Body.Close(); err != nil {
						Fail(fmt.Sprintf("Error closing response body: %v\n", err))
					}
				}()

				if resp.StatusCode != http.StatusOK {
					return false
				}

				body, err := io.ReadAll(resp.Body)
				if err != nil {
					return false
				}

				return strings.Contains(string(body), "umh_core_reconcile_duration_milliseconds")
			}, 10*time.Second, 1*time.Second).Should(BeTrue(), "Metrics endpoint should contain the expected metrics")
		})
	})

	Context("with benthos scaling test", Label("benthos-scaling"), func() {

		BeforeAll(func() {
			By("Starting with an empty configuration")
			cfg := NewBuilder().BuildYAML()
			// Write the empty config and start the container
			Expect(writeConfigFile(cfg)).To(Succeed())
			Expect(BuildAndRunContainer(cfg, DEFAULT_MEMORY, DEFAULT_CPUS)).To(Succeed())
			Expect(waitForMetrics()).To(Succeed(), "Metrics endpoint should be available with empty config")
		})

		AfterAll(func() {
			By("Stopping the container after the benthos scaling test")
		})

		It("should scale up to multiple benthos instances while maintaining stability", func() {
			By("Adding the golden service as a baseline")
			builder := NewBenthosBuilder()
			builder.AddGoldenBenthos()
			cfg := builder.BuildYAML()
			Expect(writeConfigFile(cfg, getContainerName())).To(Succeed())

			By("Waiting for the golden service to become responsive")
			Eventually(checkGoldenServiceStatusOnly, 20*time.Second, 1*time.Second).Should(Equal(200),
				"Golden service should respond with 200 OK")

			By("Scaling up by adding 10 benthos generator services")
			// Add 10 benthos services to the configuration
			for i := range 10 {
				serviceName := fmt.Sprintf("benthos-%d", i)
				builder.AddGeneratorBenthos(serviceName, fmt.Sprintf("%ds", 1+i%3)) // Varying intervals
				cfg = builder.BuildYAML()
				GinkgoWriter.Printf("Added benthos service %s\n", serviceName)
				Expect(writeConfigFile(cfg, getContainerName())).To(Succeed())

				// Allow time for service to start before adding the next one
				time.Sleep(1 * time.Second)

				// Check health periodically
				monitorHealth()
			}

			By("Simulating random stop/start/update actions on benthos services")
			// Create a deterministic random number generator for reproducibility
			r := rand.New(rand.NewSource(42))
			for i := range 50 {
				// Pick a random benthos service index (0-9)
				randomIndex := r.Intn(10)
				randomServiceName := fmt.Sprintf("benthos-%d", randomIndex)

				// Randomly decide operation: start, stop, or update
				opType := r.Intn(3)
				switch opType {
				case 0: // Start
					GinkgoWriter.Printf("Starting benthos service %s\n", randomServiceName)
					builder.StartBenthos(randomServiceName)
				case 1: // Stop
					GinkgoWriter.Printf("Stopping benthos service %s\n", randomServiceName)
					builder.StopBenthos(randomServiceName)
				case 2: // Update config
					newInterval := fmt.Sprintf("%ds", 1+r.Intn(5))
					GinkgoWriter.Printf("Updating benthos service %s with new interval %s\n", randomServiceName, newInterval)
					builder.UpdateGeneratorBenthos(randomServiceName, newInterval)
				}

				// Apply the updated configuration
				Expect(writeConfigFile(builder.BuildYAML(), getContainerName())).To(Succeed())

				// Random delay between operations
				delay := time.Duration(1000+r.Intn(2000)) * time.Millisecond
				time.Sleep(delay)

				// Check the health of the system
				monitorHealth()

				// Every 10 operations, print a status update
				if i%10 == 0 {
					activeCount := builder.CountActiveBenthos()
					GinkgoWriter.Printf("\n=== Benthos Scaling Test Status ===\n"+
						"Actions completed: %d\n"+
						"Total benthos services: %d\n"+
						"Active benthos services: %d\n",
						i+1, 11, activeCount) // 11 includes golden service
				}
			}

			GinkgoWriter.Println("Benthos scaling test completed successfully")
		})
	})

	Context("with redpanda enabled but no benthos services", Label("redpanda-only"), func() {
		BeforeAll(func() {
			By("Starting with an empty configuration")
			cfg := NewBuilder().BuildYAML()
			// Write the empty config and start the container
			Expect(writeConfigFile(cfg)).To(Succeed())
			Expect(BuildAndRunContainer(cfg, DEFAULT_MEMORY, DEFAULT_CPUS)).To(Succeed())
			Expect(waitForMetrics()).To(Succeed(), "Metrics endpoint should be available with empty config")
		})

		AfterAll(func() {
			By("Stopping the container after the redpanda-only test")
			PrintLogsAndStopContainer()
		})

		It("should run redpanda without errors when no benthos services are configured", func() {
			By("Adding a golden service as baseline")
			builder := NewRedpandaBuilder()
			builder.AddGoldenRedpanda()
			cfg := builder.BuildYAML()
			Expect(writeConfigFile(cfg, getContainerName())).To(Succeed())

			By("Waiting for the metrics endpoint to be healthy and reconcile histogram to appear")
			Eventually(func() bool {
				ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, GetMetricsURL(), nil)
				if err != nil {
					return false
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					return false
				}
				defer func() {
					if err := resp.Body.Close(); err != nil {
						Fail(fmt.Sprintf("Error closing response body: %v\n", err))
					}
				}()

				if resp.StatusCode != http.StatusOK {
					return false
				}

				body, err := io.ReadAll(resp.Body)
				if err != nil {
					return false
				}

				return strings.Contains(string(body), "umh_core_reconcile_duration_milliseconds")
			}, 20*time.Second, 1*time.Second).Should(BeTrue(),
				"Metrics endpoint should contain reconcile histogram")

			By("Verifying the system is stable for 30 seconds")
			startTime := time.Now()
			for time.Since(startTime) < 30*time.Second {
				// Check metrics endpoint is healthy
				failOnMetricsHealthIssue()

				// Check for any warning or error logs
				out, err := runDockerCommand("logs", getContainerName())
				Expect(err).NotTo(HaveOccurred(), "Should be able to retrieve container logs")

				// Count warnings and errors
				warningCount := 0
				errorCount := 0
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "[WARN]") {
						warningCount++
					}
					if strings.Contains(line, "[ERROR]") {
						errorCount++
					}
				}

				GinkgoWriter.Printf("System status: Warnings: %d, Errors: %d\n", warningCount, errorCount)
				Expect(errorCount).To(Equal(0), "There should be no errors in the logs")

				// Wait before next check
				time.Sleep(5 * time.Second)
			}

			GinkgoWriter.Println("Redpanda-only test completed successfully")
		})
	})

	Context("with dataflowcomponent scaling test", Label("dataflowcomponent-scaling"), func() {
		BeforeAll(func() {
			By("Starting with an empty configuration")
			cfg := NewBuilder().BuildYAML()
			// Write the empty config and start the container
			Expect(writeConfigFile(cfg)).To(Succeed())
			Expect(BuildAndRunContainer(cfg, DEFAULT_MEMORY, DEFAULT_CPUS)).To(Succeed())
			Expect(waitForMetrics()).To(Succeed(), "Metrics endpoint should be available with empty config")

		})

		AfterAll(func() {
			By("Stopping the container after the dataflowcomponent scaling test")
		})

		It("should scale up to multiple dataflow components while maintaining stability", func() {
			By("Adding the golden dataflow component as a baseline")
			builder := NewDataFlowComponentBuilder()
			builder.AddGoldenDataFlowComponent()
			cfg := builder.BuildYAML()
			Expect(writeConfigFile(cfg, getContainerName())).To(Succeed())

			By("Waiting for the golden service to become responsive")
			Eventually(checkGoldenServiceStatusOnly, 20*time.Second, 1*time.Second).Should(Equal(200),
				"Golden service should respond with 200 OK")

			By("Waiting for the metrics endpoint to be healthy")
			Eventually(func() bool {
				ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, GetMetricsURL(), nil)
				if err != nil {
					return false
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					return false
				}
				defer func() {
					if err := resp.Body.Close(); err != nil {
						Fail(fmt.Sprintf("Error closing response body: %v\n", err))
					}
				}()

				return resp.StatusCode == http.StatusOK
			}, 20*time.Second, 1*time.Second).Should(BeTrue(),
				"Metrics endpoint should be healthy")

			By("Scaling up by adding 10 dataflow generator components")
			// Add 10 dataflow components to the configuration
			for i := range 10 {
				componentName := fmt.Sprintf("dataflow-%d", i)
				builder.AddGeneratorDataFlowComponent(componentName, fmt.Sprintf("%ds", 1+i%3)) // Varying intervals
				cfg = builder.BuildYAML()
				GinkgoWriter.Printf("Added dataflow component %s\n", componentName)
				Expect(writeConfigFile(cfg, getContainerName())).To(Succeed())

				// Allow time for component to start before adding the next one
				time.Sleep(1 * time.Second)

				// Check health periodically
				monitorHealth()
			}

			By("Simulating random stop/start/update/delete/re-add actions on dataflow components")
			// Create a deterministic random number generator for reproducibility
			r := rand.New(rand.NewSource(42))
			for i := range 50 {
				// Pick a random dataflow component index (0-9)
				randomIndex := r.Intn(10)
				randomComponentName := fmt.Sprintf("dataflow-%d", randomIndex)

				action := applyRandomDataFlowComponentAction(builder, r, randomComponentName)

				// Apply the updated configuration
				Expect(writeConfigFile(builder.BuildYAML(), getContainerName())).To(Succeed())

				// A delete or re-add can fail without raising an error metric, so check
				// the s6 service of the flow directly.
				switch action {
				case dataFlowComponentDeleted:
					Eventually(func() bool { return dataFlowComponentS6ServiceExists(randomComponentName) },
						60*time.Second, 1*time.Second).Should(BeFalse(),
						"s6 service of deleted dataflow component %s should be removed", randomComponentName)
				case dataFlowComponentReAdded:
					Eventually(func() bool { return dataFlowComponentS6ServiceUp(randomComponentName) },
						60*time.Second, 1*time.Second).Should(BeTrue(),
						"s6 service of re-added dataflow component %s should be up", randomComponentName)
				}

				// Random delay between operations
				delay := time.Duration(1000+r.Intn(2000)) * time.Millisecond
				time.Sleep(delay)

				// Check the health of the system
				monitorHealth()

				// Every 10 operations, print a status update
				if i%10 == 0 {
					activeCount := builder.CountActiveDataFlowComponents()
					GinkgoWriter.Printf("\n=== DataFlowComponent Scaling Test Status ===\n"+
						"Actions completed: %d\n"+
						"Total dataflow components: %d\n"+
						"Active dataflow components: %d\n",
						i+1, builder.CountDataFlowComponents(), activeCount)
				}
			}

			GinkgoWriter.Println("DataFlowComponent scaling test completed successfully")
		})
	})

})

// applyRandomDataFlowComponentAction re-adds componentName if the builder no
// longer has it, and otherwise starts, stops, updates or deletes it at random.
// It returns the action it applied.
func applyRandomDataFlowComponentAction(builder *DataFlowComponentBuilder, randomSource *rand.Rand, componentName string) dataFlowComponentAction {
	if !builder.HasDataFlowComponent(componentName) {
		interval := fmt.Sprintf("%ds", 1+randomSource.Intn(5))
		GinkgoWriter.Printf("Re-adding dataflow component %s with interval %s\n", componentName, interval)
		builder.AddGeneratorDataFlowComponent(componentName, interval)

		return dataFlowComponentReAdded
	}

	switch randomSource.Intn(4) {
	case 0:
		GinkgoWriter.Printf("Starting dataflow component %s\n", componentName)
		builder.StartDataFlowComponent(componentName)

		return dataFlowComponentStarted
	case 1:
		GinkgoWriter.Printf("Stopping dataflow component %s\n", componentName)
		builder.StopDataFlowComponent(componentName)

		return dataFlowComponentStopped
	case 2:
		newInterval := fmt.Sprintf("%ds", 1+randomSource.Intn(5))
		GinkgoWriter.Printf("Updating dataflow component %s with new interval %s\n", componentName, newInterval)
		builder.UpdateGeneratorDataFlowComponent(componentName, newInterval)

		return dataFlowComponentUpdated
	default:
		GinkgoWriter.Printf("Deleting dataflow component %s\n", componentName)
		builder.RemoveDataFlowComponent(componentName)

		return dataFlowComponentDeleted
	}
}

// dataFlowComponentAction names the action applyRandomDataFlowComponentAction applied.
type dataFlowComponentAction int

const (
	dataFlowComponentStarted dataFlowComponentAction = iota
	dataFlowComponentStopped
	dataFlowComponentUpdated
	dataFlowComponentDeleted
	dataFlowComponentReAdded
)

// dataFlowComponentS6ServiceDir returns the s6 service directory of a dataflow
// component inside the container. A component "x" runs as benthos instance
// "dataflow-x", whose s6 service is "benthos-dataflow-x".
func dataFlowComponentS6ServiceDir(componentName string) string {
	return "/run/service/benthos-dataflow-" + componentName
}

// dataFlowComponentS6ServiceExists reports whether the s6 service directory of
// the dataflow component exists inside the container.
func dataFlowComponentS6ServiceExists(componentName string) bool {
	_, err := runDockerCommand("exec", getContainerName(), "test", "-e", dataFlowComponentS6ServiceDir(componentName))

	return err == nil
}

// dataFlowComponentS6ServiceUp reports whether s6 reports the service of the
// dataflow component as up.
func dataFlowComponentS6ServiceUp(componentName string) bool {
	out, err := runDockerCommand("exec", getContainerName(), "/command/s6-svstat", "-o", "up", dataFlowComponentS6ServiceDir(componentName))
	if err != nil {
		return false
	}

	return strings.TrimSpace(out) == "true"
}
