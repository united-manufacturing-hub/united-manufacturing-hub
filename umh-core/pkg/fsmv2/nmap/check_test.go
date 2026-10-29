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

package fsmv2nmap

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
)

// scriptedReader answers each observation read with the next entry of reads,
// repeating the last one, and records the spec registered for ref at that
// moment, so a test can see what the worker ran with while it existed.
type scriptedReader struct {
	writer *dynamicchildren.Writer
	ref    dynamicchildren.Ref
	reads  []*fsmv2.Observation[simple.Status[NmapStatus]]
	seen   []config.ChildSpec
	calls  int
}

func (r *scriptedReader) LoadObservedTyped(_ context.Context, _, _ string, result any) error {
	if spec, ok := r.writer.Registry().Lookup(r.ref); ok {
		r.seen = append(r.seen, spec)
	}

	obs := r.reads[min(r.calls, len(r.reads)-1)]
	r.calls++

	if obs == nil {
		return persistence.ErrNotFound
	}

	*result.(*fsmv2.Observation[simple.Status[NmapStatus]]) = *obs

	return nil
}

func (*scriptedReader) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

var _ = Describe("CheckOnce", func() {
	const (
		name   = "test-network-connection-1"
		target = "192.0.2.1"
		port   = uint16(502)
	)

	ref := dynamicchildren.Ref{WorkerType: WorkerType, Name: name}

	observation := func(s NmapStatus) *fsmv2.Observation[simple.Status[NmapStatus]] {
		return &fsmv2.Observation[simple.Status[NmapStatus]]{
			CollectedAt: time.Now(),
			Status:      simple.Status[NmapStatus]{Result: s},
		}
	}

	var (
		writer *dynamicchildren.Writer
		reader *scriptedReader
		client *fsmv2client.FSMv2Client
	)

	BeforeEach(func() {
		writer = dynamicchildren.NewWriter()
		reader = &scriptedReader{writer: writer, ref: ref}
		client = fsmv2client.NewFSMv2Client(writer, reader)
	})

	It("returns the worker's first scan and removes the worker", func() {
		reader.reads = []*fsmv2.Observation[simple.Status[NmapStatus]]{
			nil,                       // not spawned yet
			observation(NmapStatus{}), // a poll error carries no port state
			observation(NmapStatus{Target: target, Port: port, PortState: "closed", DialError: "connection refused"}),
		}

		status, err := CheckOnce(context.Background(), client, name, target, port)
		Expect(err).NotTo(HaveOccurred())
		Expect(status.PortState).To(Equal("closed"))
		Expect(status.DialError).To(Equal("connection refused"))

		Expect(reader.seen).NotTo(BeEmpty())
		Expect(reader.seen[0].UserSpec.Config).To(ContainSubstring("target: " + target))
		Expect(reader.seen[0].UserSpec.Config).To(ContainSubstring("port: 502"))
		Expect(writer.Registry().Contains(ref)).To(BeFalse())
	})

	It("removes the worker when no scan arrives before the deadline", func() {
		reader.reads = []*fsmv2.Observation[simple.Status[NmapStatus]]{nil}

		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()

		_, err := CheckOnce(ctx, client, name, target, port)
		Expect(err).To(MatchError(context.DeadlineExceeded))
		Expect(reader.seen).NotTo(BeEmpty())
		Expect(writer.Registry().Contains(ref)).To(BeFalse())
	})

	It("fails without a client", func() {
		_, err := CheckOnce(context.Background(), nil, name, target, port)
		Expect(err).To(HaveOccurred())
	})
})
