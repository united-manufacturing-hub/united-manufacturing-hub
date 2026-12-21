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

package fsmv2nmap_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	fsmv2config "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/nmapserviceconfig"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
)

const unresolvableHost = "connection-check.invalid"

var nmapIdentity = deps.Identity{
	ID:            "nmap-001",
	Name:          "nmap",
	WorkerType:    fsmv2nmap.WorkerType,
	HierarchyPath: "parent(protocolconverter)/nmap-001(" + fsmv2nmap.WorkerType + ")",
}

func depsWithLogger(logger deps.FSMLogger) fsmv2nmap.Deps {
	return fsmv2nmap.NewDepsForTest(nmapIdentity, deps.NewBaseDependencies(logger, nil, nmapIdentity), nil)
}

func nopDeps() fsmv2nmap.Deps {
	return depsWithLogger(deps.NewNopFSMLogger())
}

type sentryEvent struct {
	feature deps.Feature
	message string
	fields  []deps.Field
}

type recordingLogger struct {
	deps.FSMLogger

	events *[]sentryEvent
}

func (l recordingLogger) With(fields ...deps.Field) deps.FSMLogger {
	return recordingLogger{FSMLogger: l.FSMLogger.With(fields...), events: l.events}
}

func (l recordingLogger) SentryWarn(feature deps.Feature, hierarchyPath, msg string, fields ...deps.Field) {
	*l.events = append(*l.events, sentryEvent{feature: feature, message: msg, fields: fields})
	l.FSMLogger.SentryWarn(feature, hierarchyPath, msg, fields...)
}

// newNmapConfig builds a valid config.NmapConfig pointing Poll at target:port.
func newNmapConfig(target string, port uint16) config.NmapConfig {
	return config.NmapConfig{
		NmapServiceConfig: nmapserviceconfig.NmapServiceConfig{
			Target: target,
			Port:   port,
		},
	}
}

// hostPort splits a "host:port" listener address into its host and uint16 port.
func hostPort(addr string) (string, uint16) {
	host, portStr, err := net.SplitHostPort(addr)
	Expect(err).NotTo(HaveOccurred())

	p, err := strconv.ParseUint(portStr, 10, 16)
	Expect(err).NotTo(HaveOccurred())

	return host, uint16(p)
}

func closedLoopbackPort() (string, uint16) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		Fail("listen on a free loopback port: " + err.Error())

		return "", 0
	}

	host, port := hostPort(ln.Addr().String())
	Expect(ln.Close()).To(Succeed())

	return host, port
}

func newPollDeps(m map[string]any) fsmv2nmap.Deps {
	id := deps.Identity{ID: "nmap-poll", WorkerType: fsmv2nmap.WorkerType}
	bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, id)

	return fsmv2nmap.NewDepsForTest(id, bd, m)
}

func nmapID() deps.Identity {
	return deps.Identity{
		ID:            "nmap-001",
		Name:          "nmap",
		WorkerType:    fsmv2nmap.WorkerType,
		HierarchyPath: "nmap-001(nmap)",
	}
}

type fakeDialer struct {
	addresses []string
	err       error
}

func (f *fakeDialer) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	f.addresses = append(f.addresses, address)

	if f.err != nil {
		return nil, f.err
	}

	oneEnd, otherEnd := net.Pipe()
	_ = otherEnd.Close()

	return oneEnd, nil
}

var _ = Describe("Nmap Poll", func() {
	It("reports the port open when a TCP listener is accepting", func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = ln.Close() }()

		host, port := hostPort(ln.Addr().String())
		cfg := newNmapConfig(host, port)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(nil), cfg)
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal("open"))
		Expect(status.Port).To(Equal(port))
		Expect(status.IsRunning).To(BeTrue())
		Expect(status.LatencyMs).To(BeNumerically(">=", 0))
	})

	It("records the target and port it dialed", func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = ln.Close() }()

		host, p := hostPort(ln.Addr().String())
		cfg := newNmapConfig(host, p)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		st, err := fsmv2nmap.Poll(ctx, newPollDeps(nil), cfg)
		Expect(err).NotTo(HaveOccurred())

		Expect(st.Target).To(Equal(host), "Poll must record the target it dialed")
		Expect(st.Port).To(Equal(p), "Poll must record the port it dialed")
	})

	It("records the scan start time and the target on the open, refused and cancelled paths", func() {
		openListener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = openListener.Close() }()

		openHost, openPort := hostPort(openListener.Addr().String())

		refusedHost, refusedPort := closedLoopbackPort()

		before := time.Now()

		openCtx, cancelOpen := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelOpen()

		openStatus, err := fsmv2nmap.Poll(openCtx, newPollDeps(nil), newNmapConfig(openHost, openPort))
		Expect(err).NotTo(HaveOccurred())

		refusedCtx, cancelRefused := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancelRefused()

		refusedStatus, err := fsmv2nmap.Poll(refusedCtx, newPollDeps(nil), newNmapConfig(refusedHost, refusedPort))
		Expect(err).NotTo(HaveOccurred())

		cancelledCtx, cancelNow := context.WithCancel(context.Background())
		cancelNow()

		cancelledStatus, err := fsmv2nmap.Poll(cancelledCtx, newPollDeps(nil), newNmapConfig(openHost, openPort))
		Expect(err).To(HaveOccurred())

		after := time.Now()

		paths := map[string]fsmv2nmap.NmapStatus{
			"open":      openStatus,
			"refused":   refusedStatus,
			"cancelled": cancelledStatus,
		}

		for path, status := range paths {
			Expect(status.ScannedAt).To(BeTemporally(">=", before), "%s path must record when the dial started", path)
			Expect(status.ScannedAt).To(BeTemporally("<=", after), "%s path must record when the dial started", path)
			Expect(status.Target).NotTo(BeEmpty(), "%s path must record the target it dialed", path)
		}
	})

	It("reports a closed port without an error when the connection is refused", func() {
		// Bind a listener to grab a free loopback port, then close it so the
		// kernel answers the dial with a TCP RST (connection refused). A refused
		// connection is a legitimate scan outcome, not a poll failure, so Poll
		// returns a nil error.
		host, port := closedLoopbackPort()

		cfg := newNmapConfig(host, port)

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(nil), cfg)
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal("closed"))
		Expect(status.IsRunning).To(BeFalse())
	})

	It("reports a closed port without an error when the deadline is already exceeded", func() {
		// A deadline (the collector's ObservationTimeout) is not a shutdown: the
		// dial fails with context.DeadlineExceeded, which must fall through to a
		// closed port, not the cancelled-context error path. An expired deadline
		// makes DialContext fail deterministically without a network round-trip.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = ln.Close() }()

		host, port := hostPort(ln.Addr().String())
		cfg := newNmapConfig(host, port)

		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(nil), cfg)
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal("closed"))
		Expect(status.IsRunning).To(BeFalse())
	})

	It("records no dial error when the port is open", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = listener.Close() }()

		host, port := hostPort(listener.Addr().String())

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialError).To(BeEmpty())
	})

	It("records the dial error of a refused connection", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		host, port := hostPort(listener.Addr().String())
		Expect(listener.Close()).To(Succeed())

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialError).To(ContainSubstring(listener.Addr().String()))
		Expect(status.DialError).To(ContainSubstring("refused"))
	})

	It("names the address when the deadline hits while connecting", func() {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig("127.0.0.1", 1))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialError).To(ContainSubstring("127.0.0.1:1"))
		Expect(status.DialError).NotTo(ContainSubstring("lookup"))
	})

	It("names the lookup when the deadline hits while resolving the hostname", func() {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(unresolvableHost, 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialError).To(ContainSubstring("lookup " + unresolvableHost))
	})

	It("names the lookup when the hostname does not resolve", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(unresolvableHost, 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialError).To(ContainSubstring("lookup " + unresolvableHost))
	})

	It("records no dial failure when the port is open", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = listener.Close() }()

		host, port := hostPort(listener.Addr().String())

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(BeNil())
	})

	It("records a refused connection as refused", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		host, port := hostPort(listener.Addr().String())
		Expect(listener.Close()).To(Succeed())

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureRefused)))
	})

	It("records a deadline hit while connecting to an IP address as a connect timeout", func() {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig("127.0.0.1", 1))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureConnectTimeout)))
	})

	It("records a deadline hit while looking up a hostname as a DNS timeout", func() {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(unresolvableHost, 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureDNSTimeout)))
	})

	It("records a hostname that does not resolve as a DNS error", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, nopDeps(), newNmapConfig(unresolvableHost, 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureDNSError)))
	})

	It("reports an unclassified dial failure to Sentry under the nmap feature", func() {
		var events []sentryEvent

		recordingDeps := depsWithLogger(recordingLogger{FSMLogger: deps.NewNopFSMLogger(), events: &events})

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, recordingDeps, newNmapConfig("[malformed", 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureUnknown)))
		Expect(events).To(HaveLen(1))
		Expect(events[0].feature).To(Equal(deps.FeatureForWorker(fsmv2nmap.WorkerType)))

		for _, field := range events[0].fields {
			Expect(fmt.Sprint(field.Value)).NotTo(ContainSubstring("malformed"), "the target must not reach Sentry")
		}
	})

	It("reports a classified dial failure nowhere", func() {
		var events []sentryEvent

		recordingDeps := depsWithLogger(recordingLogger{FSMLogger: deps.NewNopFSMLogger(), events: &events})

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, recordingDeps, newNmapConfig(unresolvableHost, 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureDNSError)))
		Expect(events).To(BeEmpty())
	})

	It("records a connection the device resets as reset and reports it nowhere", func() {
		var events []sentryEvent

		resetError := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNRESET)}

		m := map[string]any{}

		var dialer fsmv2nmap.Dialer = &fakeDialer{err: resetError}
		fsmv2config.SetDependency(m, fsmv2nmap.DialerKey, dialer)

		logger := recordingLogger{FSMLogger: deps.NewNopFSMLogger(), events: &events}
		recordingDeps := fsmv2nmap.NewDepsForTest(nmapIdentity, deps.NewBaseDependencies(logger, nil, nmapIdentity), m)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, recordingDeps, newNmapConfig("192.168.189.70", 80))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.DialFailure).To(HaveValue(Equal(fsmv2nmap.DialFailureReset)))
		Expect(events).To(BeEmpty())
	})

	It("returns quickly with an error when the context is already cancelled", func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = ln.Close() }()

		host, port := hostPort(ln.Addr().String())
		cfg := newNmapConfig(host, port)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(nil), cfg)
		Expect(err).To(HaveOccurred())
		Expect(status.PortState).NotTo(Equal("open"))
	})
})

var _ = Describe("Nmap Poll dependencies", func() {
	It("dials through the dialer stored under its dependency key", func() {
		host, port := closedLoopbackPort()

		fake := &fakeDialer{}

		m := map[string]any{}

		var dialer fsmv2nmap.Dialer = fake
		fsmv2config.SetDependency(m, fsmv2nmap.DialerKey, dialer)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(m), newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal(string(fsmv2nmap.PortStateOpen)),
			"Poll must dial through the dialer from the dependency map, which answers")
		Expect(fake.addresses).To(Equal([]string{net.JoinHostPort(host, strconv.Itoa(int(port)))}),
			"Poll must hand the map's dialer exactly the target address")
	})

	It("reports a closed port when the injected dialer fails", func() {
		fake := &fakeDialer{err: errors.New("connection refused")}

		m := map[string]any{}

		var dialer fsmv2nmap.Dialer = fake
		fsmv2config.SetDependency(m, fsmv2nmap.DialerKey, dialer)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		status, err := fsmv2nmap.Poll(ctx, newPollDeps(m), newNmapConfig("10.0.0.1", 502))
		Expect(err).NotTo(HaveOccurred(),
			"a failed dial is a scan outcome, not a poll failure")
		Expect(status.PortState).To(Equal(string(fsmv2nmap.PortStateClosed)))
		Expect(fake.addresses).To(Equal([]string{net.JoinHostPort("10.0.0.1", "502")}),
			"Poll must hand the map's dialer exactly the target address")
	})
})

var _ = Describe("the registered nmap worker type", func() {
	boundDepsOf := func(id deps.Identity, dependencies map[string]any) fsmv2nmap.Deps {
		w, err := factory.NewWorkerByType(fsmv2nmap.WorkerType, id, deps.NewNopFSMLogger(), nil, dependencies)
		Expect(err).NotTo(HaveOccurred(), "init() left an instantiable factory for the worker type")
		Expect(w).NotTo(BeNil(), "an instance exists, so the reads below are not vacuous")

		dp, ok := w.(fsmv2.DependencyProvider)
		Expect(ok).To(BeTrue(), "the worker reports the deps Poll receives")

		bound, ok := dp.GetDependenciesAny().(fsmv2nmap.Deps)
		Expect(ok).To(BeTrue(), "the framework binds newDeps' return, unwrapped")

		return bound
	}

	It("dials through the dialer stored in the dependency map the worker was built with", func() {
		// NewDepsForTest bypasses init(), so only this spec fails if init() drops NewDeps.
		host, port := closedLoopbackPort()

		fake := &fakeDialer{}

		m := map[string]any{}

		var dialer fsmv2nmap.Dialer = fake
		fsmv2config.SetDependency(m, fsmv2nmap.DialerKey, dialer)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		bound := boundDepsOf(nmapID(), m)

		status, err := fsmv2nmap.Poll(ctx, bound, newNmapConfig(host, port))
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal(string(fsmv2nmap.PortStateOpen)),
			"Poll must dial through the dialer NewDeps read from the map the worker was built with")
		Expect(fake.addresses).To(Equal([]string{net.JoinHostPort(host, strconv.Itoa(int(port)))}),
			"the map's dialer must receive exactly the target address")
	})

	It("gives each instance the BaseDependencies the framework built for it", func() {
		id := nmapID()

		bound := boundDepsOf(id, nil)

		Expect(bound.BaseDependencies).NotTo(BeNil(),
			"the collector reads framework telemetry off this, so the reads below are not vacuous")
		Expect(bound.GetWorkerType()).To(Equal(id.WorkerType),
			"newDeps kept the BaseDependencies the framework built for this instance")
		Expect(bound.GetWorkerID()).To(Equal(id.ID))
		Expect(bound.GetHierarchyPath()).To(Equal(id.HierarchyPath))
	})

	It("keeps the BaseDependencies it was handed rather than building its own logger", func() {
		id := nmapID()
		bd := deps.NewBaseDependencies(deps.NewNopFSMLogger(), nil, id)

		d := fsmv2nmap.NewDepsForTest(id, bd, nil)

		Expect(d.BaseDependencies).To(BeIdenticalTo(bd),
			"the deps carry the framework's own BaseDependencies, so the collector reads this worker's telemetry off the value Poll receives")
	})

	It("satisfies the injection interfaces supervisor/api.go asserts on the deps", func() {
		bound := boundDepsOf(nmapID(), nil)

		_, setsFrameworkState := any(bound).(interface{ SetFrameworkState(*deps.FrameworkMetrics) })
		Expect(setsFrameworkState).To(BeTrue(),
			"supervisor/api.go injects framework telemetry only into deps satisfying this")

		_, setsActionHistory := any(bound).(interface{ SetActionHistory([]deps.ActionResult) })
		Expect(setsActionHistory).To(BeTrue(),
			"supervisor/api.go injects action history only into deps satisfying this")
	})
})

var _ = Describe("Nmap registration", func() {
	It("registers the nmap worker type on import", func() {
		Expect(fsmv2.LookupInitialState("nmap")).NotTo(BeNil())
	})

	It("registers a positive observation interval for the nmap worker type", func() {
		interval, ok := fsmv2.ObservationIntervalFor("nmap")
		Expect(ok).To(BeTrue())
		Expect(interval).To(BeNumerically(">", 0))
	})
})

var _ = Describe("DialFailure.Message", func() {
	It("names the endpoint of an unknown failure without a dial error", func() {
		Expect(fsmv2nmap.DialFailureUnknown.Message("192.0.2.1", "502", "")).
			To(Equal("The connection check to 192.0.2.1:502 failed."))
	})
})
