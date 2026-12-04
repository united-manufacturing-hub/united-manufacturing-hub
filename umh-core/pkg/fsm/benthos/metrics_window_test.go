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

package benthos

import (
	"context"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	fsmv2config "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/benthosmetrics"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/benthosmetrics/benthosmetricstest"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	s6fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/s6"
	fsmv2benthosmetrics "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/benthosmetrics"
	benthos_service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos_monitor"
	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

type storedScrape = fsmv2.Observation[simple.Status[fsmv2benthosmetrics.Scrape]]

// lastScrapeStore is the FSMv2 store as the Benthos FSM reads it: it holds
// the last Scrape the worker stored for one Benthos instance.
type lastScrapeStore struct {
	id   string
	last *storedScrape
}

func (s *lastScrapeStore) LoadObservedTyped(_ context.Context, _, id string, result any) error {
	if s.last == nil || id != s.id {
		return persistence.ErrNotFound
	}

	out, ok := result.(*storedScrape)
	if !ok {
		return nil
	}

	*out = *s.last

	return nil
}

func (s *lastScrapeStore) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return nil
}

var _ = Describe("The Benthos FSM's metric check with USE_FSMV2_BENTHOS_METRICS on", func() {
	// One Benthos flow runs with the flag on. Its output errors rise once,
	// and IsBenthosDegraded, the predicate behind the degraded state, gives
	// the metric check's reason at once and clears ten minutes after the
	// error, while the flow's lifetime counter still holds the five errors.
	It("degrades on new output errors and clears ten minutes after the last one", func() {
		prior, present := os.LookupEnv("USE_FSMV2_BENTHOS_METRICS")
		Expect(os.Setenv("USE_FSMV2_BENTHOS_METRICS", "true")).To(Succeed())
		DeferCleanup(func() {
			if present {
				_ = os.Setenv("USE_FSMV2_BENTHOS_METRICS", prior)
			} else {
				_ = os.Unsetenv("USE_FSMV2_BENTHOS_METRICS")
			}
		})

		server := benthosmetricstest.NewServer()
		DeferCleanup(server.Close)
		server.SetCounters(100, 80, 0)

		cfg := config.BenthosConfig{FSMInstanceConfig: config.FSMInstanceConfig{Name: "metrics-window-test"}}
		service := benthos_service.NewDefaultBenthosService(cfg.Name)
		instance := NewBenthosInstanceWithService(cfg, service)

		store := &lastScrapeStore{id: fsmv2config.ChildID(service.GetS6ServiceName(cfg.Name))}
		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(dynamicchildren.NewWriter(), store))
		DeferCleanup(func() { fsmv2client.SetClient(nil) })

		// The scrape clock and the FSM's tick time both step one second per
		// tick, so the ten-minute window runs without sleeping.
		start := time.Now().Truncate(time.Second)
		now := start
		tracker := benthosmetrics.NewTracker(func() time.Time { return now })

		// Every predicate before the metric check passes: S6 runs the
		// process, it has been up longer than the startup threshold, its log
		// is empty and its health checks have passed for longer than the
		// debounce.
		instance.ObservedState.ServiceInfo.S6FSMState = s6fsm.OperationalStateRunning
		instance.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo = s6service.ServiceInfo{
			Status:        s6service.ServiceUp,
			LastChangedAt: start.Add(-time.Hour),
			Uptime:        int64(time.Hour.Seconds()),
		}
		instance.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive = true
		instance.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady = true

		tick := uint64(1)
		instance.IsBenthosHealthchecksPassed(tick)
		tick += constants.BenthosHealthCheckStableDurationInTicks

		// degradedAt scrapes once at t, stores the result as the worker does,
		// and runs IsBenthosDegraded on that tick. The lifetime output error
		// counter goes to the FSMv1 metrics, which the check reads with the
		// flag off.
		degradedAt := func(t time.Time) (bool, string) {
			now = t
			tick++

			probes, sample, err := tracker.Scrape(context.Background(), int(server.Port()))
			Expect(err).NotTo(HaveOccurred(), "scrape at %v", t.Sub(start))

			store.last = &storedScrape{
				CollectedAt: t,
				Status: simple.Status[fsmv2benthosmetrics.Scrape]{
					Result: fsmv2benthosmetrics.Scrape{Probes: probes, Sample: sample},
				},
			}

			_, _, outputErrors := server.Counters()
			instance.ObservedState.ServiceInfo.BenthosStatus.BenthosMetrics = benthos_monitor.BenthosMetrics{
				Metrics: benthos_monitor.Metrics{
					Outputs: map[string]benthos_monitor.OutputInstance{"root.output": {Error: outputErrors}},
				},
			}

			return instance.IsBenthosDegraded(t, constants.BenthosLogWindow, tick)
		}

		degraded, reason := degradedAt(start)
		Expect(degraded).To(BeFalse(), "the first scrape is the baseline: %s", reason)

		// Five output errors arrive before the next scrape.
		server.SetCounters(100, 80, 5)

		errorSeenAt := start.Add(time.Second)
		degraded, reason = degradedAt(errorSeenAt)
		Expect(degraded).To(BeTrue(), "new output errors degrade the flow at once")
		Expect(reason).To(Equal("benthos reported 5 output errors in the last 10m, last one just now"))

		for t := errorSeenAt.Add(time.Second); !t.After(errorSeenAt.Add(benthosmetrics.ErrorWindow)); t = t.Add(time.Second) {
			degraded, reason = degradedAt(t)
			Expect(degraded).To(BeTrue(), "at %v after the error it is still in the window", t.Sub(errorSeenAt))
			Expect(reason).To(HavePrefix("benthos reported 5 output errors in the last 10m, last one "))
		}

		degraded, reason = degradedAt(errorSeenAt.Add(benthosmetrics.ErrorWindow + time.Second))
		Expect(degraded).To(BeFalse(),
			"the flow clears ten minutes after the error, without a restart: %s", reason)
	})
})
