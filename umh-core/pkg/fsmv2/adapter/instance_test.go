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

package adapter

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	publicfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
)

// -----------------------------------------------------------------------------
// ASSUMED CONSTRUCTOR SIGNATURE (drives GREEN — implement EXACTLY this):
//
//	func newAdaptedInstance[TConfig, TStatus any](
//	    ref             dynamicchildren.Ref,
//	    cfg             TConfig,
//	    desiredState    string,
//	    minRequiredTime time.Duration,
//	    mapFresh        func(cfg TConfig, status TStatus) string,
//	    mapObserved     func(cfg TConfig, status TStatus) publicfsm.ObservedState,
//	    isDisabled      bool,
//	    log             deps.FSMLogger,
//	    states          StateVocabulary,
//	) *AdaptedInstance[TConfig, TStatus]
//
// Type param ORDER is [TConfig, TStatus] (matches the brief's
// WorkerManagerSpec[TConfig, TStatus]), NOT the old skeleton's [TStatus, TConfig].
//
// staleAfter is NOT a constructor parameter. Per the brief it is framework-owned:
//   staleAfter = fsmv2.MaxObservationAge of the registered interval, or of
//   fsmv2.DefaultObservationInterval when the worker type is unregistered.
// These specs use an UNREGISTERED worker type ("adapter-probe"), so staleAfter is
// the default interval's age, which the Fresh/Stale CollectedAt offsets below straddle.
//
// mapFresh / mapObserved take (cfg, status) ONLY — the verdict is NOT a mapper
// input. The framework reads the degraded verdict off the stored status via the
// adapter-defined HealthReporter interface, and the whole freshness resolution is
// framework-owned. mapFresh only handles the Fresh+healthy leaf.
// -----------------------------------------------------------------------------

// testConfig stands in for a domain TConfig flowing through the fsmv1 loop.
type testConfig struct {
	Target string
}

// probeStatus is the STORED status type (TStatus). It carries the health verdict
// and satisfies the adapter's HealthReporter interface structurally (value
// receiver), standing in for simple.Status[T] WITHOUT importing simple — the
// adapter is decoupled from simple.
type probeStatus struct {
	PortState string `json:"port_state"`
	Reason    string `json:"reason"`
	Degraded  bool   `json:"degraded"`
}

// HealthVerdict makes probeStatus a HealthReporter.
func (s probeStatus) HealthVerdict() (bool, string) { return s.Degraded, s.Reason }

// probeObserved is a concrete publicfsm.ObservedState returned by mapObserved.
type probeObserved struct {
	State string
}

func (probeObserved) IsObservedState() {}

// stubReader is a deps.StateReader the specs drive to return either a populated
// Observation[probeStatus], persistence.ErrNotFound (NotFound), or a
// generic error (Unknown). Mirrors fsmv2client's stubStateReader harness.
type stubReader struct {
	obs *fsmv2.Observation[probeStatus]
	err error
}

func (s *stubReader) LoadObservedTyped(_ context.Context, _, _ string, result any) error {
	if s.err != nil {
		return s.err
	}

	if s.obs == nil {
		return nil
	}

	out, ok := result.(*fsmv2.Observation[probeStatus])
	if !ok {
		return errors.New("stubReader: result is not *fsmv2.Observation[probeStatus]")
	}

	*out = *s.obs

	return nil
}

// LoadDesiredTyped reports that no desired state is saved.
func (*stubReader) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

// flipReader is a deps.StateReader whose reads alternate between a Fresh
// observation and an error (Unknown). It lets one spec interleave the two
// sides of the hold-last-status cache — the writes a Fresh read performs and
// the reads an Unknown read performs — across goroutines. Safe for concurrent
// use: only the call counter changes between reads.
type flipReader struct {
	obs   *fsmv2.Observation[probeStatus]
	calls atomic.Uint64
}

func (f *flipReader) LoadObservedTyped(_ context.Context, _, _ string, result any) error {
	if f.calls.Add(1)%2 == 0 {
		return errors.New("transient store read boom")
	}

	if f.obs == nil {
		return nil
	}

	out, ok := result.(*fsmv2.Observation[probeStatus])
	if !ok {
		return errors.New("flipReader: result is not *fsmv2.Observation[probeStatus]")
	}

	*out = *f.obs

	return nil
}

// LoadDesiredTyped reports that no desired state is saved.
func (*flipReader) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

var _ = Describe("AdaptedInstance", func() {
	// Unregistered worker type → staleAfter uses the default observation interval.
	ref := dynamicchildren.Ref{WorkerType: "adapter-probe", Name: "probe-1"}

	cfg := testConfig{Target: "192.0.2.1"}

	mapFresh := func(_ testConfig, s probeStatus) string { return s.PortState }
	mapObserved := func(_ testConfig, s probeStatus) publicfsm.ObservedState {
		return probeObserved{State: s.PortState}
	}

	// newInstance builds the instance under test with today's four fsmv1 literals
	// as its declared vocabulary, so the adapter-decided resolution exits return
	// them. The words are inlined (not the package constants) so the specs see
	// stable values independent of any constant the implementation may later
	// delete.
	newInstanceFor := func(instanceRef dynamicchildren.Ref, desiredState string, isDisabled bool) *AdaptedInstance[testConfig, probeStatus] {
		return newAdaptedInstance(
			instanceRef, cfg, desiredState, 0, mapFresh, mapObserved, isDisabled, nil,
			StateVocabulary{
				Starting:       "starting",
				Degraded:       "degraded",
				Stopped:        "stopped",
				DesiredRunning: "running",
			},
			false,
		)
	}

	newInstance := func(desiredState string, isDisabled bool) *AdaptedInstance[testConfig, probeStatus] {
		return newInstanceFor(ref, desiredState, isDisabled)
	}

	// stageClient publishes a global client whose store returns the given
	// observation/error for ref.
	stageClient := func(obs *fsmv2.Observation[probeStatus], err error) *stubReader {
		writer := dynamicchildren.NewWriter()

		sr := &stubReader{obs: obs, err: err}
		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(writer, sr))

		return sr
	}

	freshObs := func(status probeStatus) *fsmv2.Observation[probeStatus] {
		return &fsmv2.Observation[probeStatus]{
			CollectedAt: time.Now().Add(-100 * time.Millisecond),
			Status:      status,
		}
	}

	AfterEach(func() {
		// Reset the process-scoped singleton so specs don't leak into each other.
		fsmv2client.SetClient(nil)
	})

	// --- GetCurrentFSMState resolution (brief precedence, one It per branch) ---

	It("isDisabled returns desiredState verbatim without reading the client", func() {
		// Even a degraded observation staged in the client must be ignored.
		stageClient(freshObs(probeStatus{PortState: "open", Degraded: true, Reason: "boom"}), nil)

		inst := newInstance("stopped", true)

		Expect(inst.GetCurrentFSMState()).To(Equal("stopped"))
	})

	It("a nil client with no prior state returns the Starting word", func() {
		fsmv2client.SetClient(nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("starting"))
	})

	It("a degraded verdict on a Fresh observation returns the Degraded word", func() {
		stageClient(freshObs(probeStatus{PortState: "open", Degraded: true, Reason: "boom"}), nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("degraded"))
	})

	It("Deleted (the worker was removed) returns the Starting word", func() {
		deletedAt := time.Now().Add(-time.Second)
		removed := freshObs(probeStatus{PortState: "open"})
		removed.DeletedAt = &deletedAt
		stageClient(removed, nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("starting"))
	})

	It("NotFound (store ErrNotFound) returns the Starting word", func() {
		stageClient(nil, persistence.ErrNotFound)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("starting"))
	})

	It("a Stale observation (older than staleAfter) returns the Degraded word", func() {
		stale := &fsmv2.Observation[probeStatus]{
			CollectedAt: time.Now().Add(-5 * time.Second), // > staleAfter of the default interval
			Status:      probeStatus{PortState: "open"},
		}
		stageClient(stale, nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("degraded"))
	})

	It("an unregistered worker type's observation stays fresh through one missed poll and one check that runs to the timeout", func() {
		worstGapOfAWorkingWorker := 2*fsmv2.DefaultObservationInterval + fsmv2.DefaultObservationTimeout
		stageClient(&fsmv2.Observation[probeStatus]{
			CollectedAt: time.Now().Add(-worstGapOfAWorkingWorker),
			Status:      probeStatus{PortState: "open"},
		}, nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("open"))
	})

	Context("for a worker type with a registered observation interval", func() {
		const registeredInterval = 2 * time.Second

		registeredRef := dynamicchildren.Ref{WorkerType: "adapter-probe-registered", Name: "probe-1"}

		observedAgo := func(age time.Duration) *fsmv2.Observation[probeStatus] {
			return &fsmv2.Observation[probeStatus]{
				CollectedAt: time.Now().Add(-age),
				Status:      probeStatus{PortState: "open"},
			}
		}

		BeforeEach(func() {
			fsmv2.RegisterObservationInterval(registeredRef.WorkerType, registeredInterval)
		})

		It("an observation two intervals old is Fresh and returns the mapFresh output", func() {
			stageClient(observedAgo(2*registeredInterval), nil)

			inst := newInstanceFor(registeredRef, "running", false)

			Expect(inst.GetCurrentFSMState()).To(Equal("open"))
		})

		It("an observation four intervals old is Stale and returns the Degraded word", func() {
			stageClient(observedAgo(4*registeredInterval), nil)

			inst := newInstanceFor(registeredRef, "running", false)

			Expect(inst.GetCurrentFSMState()).To(Equal("degraded"))
		})
	})

	It("a Fresh healthy observation returns the mapFresh output", func() {
		stageClient(freshObs(probeStatus{PortState: "open"}), nil)

		inst := newInstance("running", false)

		Expect(inst.GetCurrentFSMState()).To(Equal("open"))
	})

	It("Unknown-hold-last: a read hiccup returns the last mapped state, not a flap", func() {
		sr := stageClient(freshObs(probeStatus{PortState: "open"}), nil)

		inst := newInstance("running", false)

		// First tick: Fresh healthy → "open" (cached as lastState).
		Expect(inst.GetCurrentFSMState()).To(Equal("open"))

		// Second tick: store read errors → Unknown → hold last known "open".
		sr.err = errors.New("transient store read boom")

		Expect(inst.GetCurrentFSMState()).To(Equal("open"))
	})

	// --- GetLastObservedState ---

	It("GetLastObservedState maps a Fresh observation to the developer's type", func() {
		stageClient(freshObs(probeStatus{PortState: "open"}), nil)

		inst := newInstance("running", false)

		Expect(inst.GetLastObservedState()).To(Equal(probeObserved{State: "open"}))
	})

	It("GetLastObservedState returns the same developer type (empty) when non-Fresh", func() {
		stageClient(nil, persistence.ErrNotFound) // NotFound → zero observation

		inst := newInstance("running", false)

		// Same concrete type as the Fresh path, not a foreign framework struct, so
		// a consumer's type assertion holds on every tick.
		Expect(inst.GetLastObservedState()).To(Equal(probeObserved{State: ""}))
	})

	// --- the hold-last-status cache under concurrency ---

	// GetLastObservedState writes the cache on a Fresh read and reads it on
	// an Unknown read, so concurrent control-loop reads must go through the
	// instance mutex: without it, the interleaved cache writes and reads from
	// several goroutines are a data race that go test -race reports. The
	// assertion is about the cache's content — a filled cache holds "open"
	// across the interleaved failures — because the race itself is only
	// visible to the detector, not to the returned values.
	It("GetLastObservedState reads and writes the hold-last-status cache safely from several goroutines", func() {
		obs := freshObs(probeStatus{PortState: "open"})
		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(dynamicchildren.NewWriter(), &flipReader{obs: obs}))

		inst := newAdaptedInstance(
			ref, cfg, "running", 0, mapFresh, mapObserved, false, nil,
			StateVocabulary{
				Starting:       "starting",
				Degraded:       "degraded",
				Stopped:        "stopped",
				DesiredRunning: "running",
			},
			true, // HoldLastStatusOnUnknown: the cache is read and written
		)

		// Fill the cache with one good read, so every later Unknown re-maps
		// "open" instead of the zero status.
		Expect(inst.GetLastObservedState()).To(Equal(probeObserved{State: "open"}))

		const goroutines = 8
		const iterations = 100

		// Failures are collected and asserted in the spec goroutine: Ginkgo's
		// matchers are not safe to call from spawned goroutines.
		problems := make(chan string, goroutines*iterations)
		var wg sync.WaitGroup
		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func(mixStateReads bool) {
				defer wg.Done()
				for n := 0; n < iterations; n++ {
					observed, ok := inst.GetLastObservedState().(probeObserved)
					if !ok {
						problems <- "GetLastObservedState returned a foreign type"
						return
					}
					if observed.State != "open" {
						problems <- "a failed read must re-map the held status, got " + observed.State
						return
					}
					// The fsmv1 control loop mixes GetLastObservedState with
					// GetCurrentFSMState, which shares the same mutex; half the
					// goroutines do the same.
					if mixStateReads {
						_ = inst.GetCurrentFSMState()
					}
				}
			}(g%2 == 0)
		}
		wg.Wait()
		close(problems)

		var failures []string
		for msg := range problems {
			failures = append(failures, msg)
		}
		Expect(failures).To(BeEmpty(), "every read must re-map the held status")
	})

	// --- fsmv1 semantics ---

	It("SetDesiredFSMState returns a non-nil error (desired is config-driven)", func() {
		inst := newInstance("running", false)

		Expect(inst.SetDesiredFSMState("stopped")).To(HaveOccurred())
	})

	It("GetDesiredFSMState returns the configured desired state", func() {
		inst := newInstance("running", false)

		Expect(inst.GetDesiredFSMState()).To(Equal("running"))
	})

	It("Remove deletes the ref from the shared registry", func() {
		writer := dynamicchildren.NewWriter()
		Expect(writer.Upsert(ref, map[string]any{})).To(Succeed())
		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(writer, &stubReader{}))

		inst := newInstance("running", false)

		Expect(inst.Remove(context.Background())).To(Succeed())
		Expect(writer.Registry().Contains(ref)).To(BeFalse())
	})

	// --- no-op lifecycle (monitor-only) ---

	It("lifecycle methods are no-ops and Reconcile/CheckForCreation match the monitor contract", func() {
		inst := newInstance("running", false)

		Expect(inst.CreateInstance(context.Background(), nil)).To(Succeed())
		Expect(inst.StartInstance(context.Background(), nil)).To(Succeed())
		Expect(inst.StopInstance(context.Background(), nil)).To(Succeed())
		Expect(inst.RemoveInstance(context.Background(), nil)).To(Succeed())
		Expect(inst.UpdateObservedStateOfInstance(context.Background(), nil, publicfsm.SystemSnapshot{})).To(Succeed())

		Expect(inst.CheckForCreation(context.Background(), nil)).To(BeTrue())
		Expect(inst.IsTransientStreakCounterMaxed()).To(BeFalse())
		Expect(inst.GetMinimumRequiredTime()).To(Equal(time.Duration(0)))

		err, changed := inst.Reconcile(context.Background(), publicfsm.SystemSnapshot{}, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(changed).To(BeFalse())
	})
})

// Compile-time proof that AdaptedInstance satisfies the fsmv1 FSMInstance
// interface (which embeds FSMInstanceActions).
var _ publicfsm.FSMInstance = (*AdaptedInstance[testConfig, probeStatus])(nil)
