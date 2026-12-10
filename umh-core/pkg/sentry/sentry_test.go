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

package sentry

import (
	"errors"
	"fmt"
	"time"

	"github.com/getsentry/sentry-go"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
)

var _ = Describe("Sentry Integration", func() {
	var logger *zap.SugaredLogger

	BeforeEach(func() {
		// Create a test logger
		testLogger := zaptest.NewLogger(GinkgoT())
		logger = testLogger.Sugar()
	})

	Describe("Fingerprinting", func() {
		It("adds trigger to fingerprint when present in context", func() {
			testError := errors.New("test error")
			context := map[string]interface{}{
				"trigger": "IsBenthosS6Stopped_empty_state",
			}

			event := createSentryEventWithContext(sentry.LevelWarning, testError, context)

			Expect(event.Fingerprint).To(ContainElement("trigger: IsBenthosS6Stopped_empty_state"))
		})

		It("appends the fingerprint keys in a fixed order", func() {
			context := map[string]interface{}{
				"trigger":      "ads::symbol_config",
				"service_type": "benthos",
				"operation":    "ads_plugin_runtime_error",
				"fsm_type":     "benthosfsm",
				"instance_id":  "bridge-1",
			}

			// Map iteration order is random, so build the event many times.
			for range 50 {
				event := createSentryEventWithContext(sentry.LevelError, errors.New("benthos plugin error ads::symbol_config"), context)
				Expect(event.Fingerprint).To(Equal([]string{
					"{{ default }}",
					"level: error",
					"operation: ads_plugin_runtime_error",
					"fsm_type: benthosfsm",
					"service_type: benthos",
					"trigger: ads::symbol_config",
				}))
			}
		})
	})

	DescribeTable("getMeaningfulErrorTitle",
		func(message, title string) {
			Expect(getMeaningfulErrorTitle(errors.New(message))).To(Equal(title))
		},
		Entry("keeps an error kind with :: whole",
			"benthos plugin error ads::symbol_config", "benthos plugin error ads::symbol_config"),
		Entry("cuts at a single colon after an error kind",
			"benthos plugin error ads::symbol_config: detail", "benthos plugin error ads::symbol_config"),
	)

	It("Manually sends a test message to Sentry", func() {
		Skip("Skipping Sentry test")
		// Initialize Sentry with a test version
		InitSentry(constants.SentryTestVersion, false)

		// Generate a unique test message with timestamp
		testMessage := "Sentry test message at " + time.Now().Format(time.RFC3339)
		testError := errors.New(testMessage)

		By("Sending a warning via ReportIssue")
		ReportIssue(testError, IssueTypeWarning, logger)

		By("Sending an error via ReportIssue")
		ReportIssue(testError, IssueTypeError, logger)

		By("Sending a formatted message via ReportIssuef")
		ReportIssuef(IssueTypeWarning, logger, "Formatted test message: %s", testMessage)

		// Test context-based reporting
		context := map[string]interface{}{
			"test_id":     "test-1234",
			"environment": "test",
			"operation":   "sentry_test",
		}

		By("Sending an error with context via ReportIssueWithContext")
		ReportIssueWithContext(testError, IssueTypeError, logger, context)

		By("Sending a formatted message with context via ReportIssuefWithContext")
		ReportIssuefWithContext(
			IssueTypeWarning,
			logger,
			context,
			"Formatted context test message: %s",
			testMessage,
		)

		By("Testing FSM error reporting via ReportFSMErrorf")
		ReportFSMErrorf(
			logger,
			"test-fsm-instance",
			"test-fsm-type",
			"fsm_test",
			"FSM test error with message: %s",
			testMessage,
		)

		By("Testing service error reporting via ReportServiceErrorf")
		ReportServiceErrorf(
			logger,
			"test-service-instance",
			"test-service-type",
			"service_test",
			"Service test error with message: %s",
			testMessage,
		)

		// Flush to ensure messages are sent before test completes
		// Sleep to allow Sentry to process the messages
		time.Sleep(5 * time.Second)

		// This test doesn't actually assert anything as we're just checking
		// if messages appear in the Sentry dashboard
		Expect(true).To(BeTrue(), "Test completed - check Sentry dashboard for messages")

		// Print instructions for the user
		fmt.Println("\n==================================================")
		fmt.Println("Check your Sentry dashboard for these test messages:")
		fmt.Println("- Warning issue:", testError.Error())
		fmt.Println("- Error issue:", testError.Error())
		fmt.Println("- Formatted warning:", "Formatted test message: "+testMessage)
		fmt.Println("- Error with context:", testError.Error(), "with test_id=test-1234")
		fmt.Println("- Formatted warning with context:", "Formatted context test message: "+testMessage)
		fmt.Println("- FSM error:", "FSM test error with message: "+testMessage, "for instance=test-fsm-instance")
		fmt.Println("- Service error:", "Service test error with message: "+testMessage, "for service=test-service-instance")
		fmt.Println("==================================================")
	})
})
