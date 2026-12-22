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
	"time"

	"github.com/getsentry/sentry-go"

	//nolint:revive // dot import for Ginkgo DSL
	. "github.com/onsi/ginkgo/v2"
	//nolint:revive // dot import for Gomega matchers
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

var _ = Describe("Error debouncing", func() {
	var (
		transport      *sentry.MockTransport
		log            *zap.SugaredLogger
		logs           *observer.ObservedLogs
		debounceBefore bool
		lastSentBefore time.Time
	)

	BeforeEach(func() {
		transport = &sentry.MockTransport{}
		client, err := sentry.NewClient(sentry.ClientOptions{
			Dsn:       "https://test@sentry.io/123",
			Transport: transport,
		})
		Expect(err).NotTo(HaveOccurred())

		sentry.CurrentHub().PushScope()
		sentry.CurrentHub().BindClient(client)

		core, observedLogs := observer.New(zapcore.ErrorLevel)
		logs = observedLogs
		log = zap.New(core).Sugar()

		errorLastSentMutex.Lock()
		lastSentBefore = errorLastSent
		errorLastSentMutex.Unlock()

		debounceBefore = shouldDebounceErrors
		shouldDebounceErrors = true
	})

	AfterEach(func() {
		sentry.CurrentHub().PopScope()

		shouldDebounceErrors = debounceBefore

		errorLastSentMutex.Lock()
		errorLastSent = lastSentBefore
		errorLastSentMutex.Unlock()
	})

	// setLastSent simulates an earlier error, such as a failed hardware ID
	// read, that was sent to Sentry at the given time.
	setLastSent := func(t time.Time) {
		errorLastSentMutex.Lock()
		errorLastSent = t
		errorLastSentMutex.Unlock()
	}

	Context("when another error was sent less than two hours ago", func() {
		BeforeEach(func() {
			setLastSent(time.Now().Add(-time.Minute))
		})

		It("still logs the error locally but sends no Sentry event", func() {
			reportError(errors.New("failed to shutdown metrics server"), log)

			Expect(logs.FilterMessage("failed to shutdown metrics server").Len()).To(Equal(1))
			Expect(transport.Events()).To(BeEmpty())
		})

		It("still logs an error with context locally but sends no Sentry event", func() {
			reportErrorWithContext(errors.New("failed to reconcile"), log, map[string]interface{}{"operation": "reconcile"})

			Expect(logs.FilterMessage("failed to reconcile").Len()).To(Equal(1))
			Expect(transport.Events()).To(BeEmpty())
		})
	})

	Context("when no error was sent in the last two hours", func() {
		BeforeEach(func() {
			setLastSent(time.Now().Add(-3 * time.Hour))
		})

		It("logs the error once and sends one Sentry event", func() {
			reportError(errors.New("failed to get hardware ID"), log)

			Expect(logs.FilterMessage("failed to get hardware ID").Len()).To(Equal(1))
			Expect(transport.Events()).To(HaveLen(1))
		})
	})
})
