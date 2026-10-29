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

package actions_test

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/actions"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	nmapservice "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/nmap"
)

// nmapScanReader answers every observation read with scan, or with not found
// while scan is nil, and records which worker names were registered at the
// time of the read.
type nmapScanReader struct {
	writer *dynamicchildren.Writer
	scan   *fsmv2nmap.NmapStatus
	seen   []string
}

func (r *nmapScanReader) LoadObservedTyped(_ context.Context, _, _ string, result any) error {
	for _, spec := range r.writer.Registry().Specs() {
		r.seen = append(r.seen, spec.Name)
	}

	if r.scan == nil {
		return persistence.ErrNotFound
	}

	*result.(*fsmv2.Observation[simple.Status[fsmv2nmap.NmapStatus]]) = fsmv2.Observation[simple.Status[fsmv2nmap.NmapStatus]]{
		CollectedAt: time.Now(),
		Status:      simple.Status[fsmv2nmap.NmapStatus]{Result: *r.scan},
	}

	return nil
}

func (*nmapScanReader) LoadDesiredTyped(_ context.Context, _, _ string, _ any) error {
	return persistence.ErrNotFound
}

var _ = Describe("TestNetworkConnection", func() {
	var (
		outboundChannel chan *models.UMHMessage
		writer          *dynamicchildren.Writer
		reader          *nmapScanReader
		actionUUID      uuid.UUID
	)

	BeforeEach(func() {
		outboundChannel = make(chan *models.UMHMessage, 10)
		writer = dynamicchildren.NewWriter()
		reader = &nmapScanReader{writer: writer}
		actionUUID = uuid.New()
		fsmv2client.SetClient(fsmv2client.NewFSMv2Client(writer, reader))
	})

	AfterEach(func() {
		fsmv2client.SetClient(nil)
	})

	newAction := func(payload map[string]interface{}) *actions.TestNetworkConnectionAction {
		action := actions.NewTestNetworkConnectionAction("test@example.com", actionUUID, uuid.New(), outboundChannel)
		Expect(action.Parse(payload)).To(Succeed())

		return action
	}

	It("replies with the scan of a closed port and removes the worker", func() {
		refused := nmapservice.DialFailureRefused
		reader.scan = &fsmv2nmap.NmapStatus{PortState: "closed", DialFailure: &refused, DialError: "connection refused"}

		action := newAction(map[string]interface{}{"ip": "192.0.2.1", "port": 502, "datasource": "generic-asset"})
		Expect(action.Validate()).To(Succeed())

		result, _, err := action.Execute()
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(models.TestNetworkConnectionResult{
			PortState:   "closed",
			DialFailure: "refused",
			DialError:   "connection refused",
		}))

		Expect(reader.seen).To(ContainElement("test-network-connection-" + actionUUID.String()))
		Expect(writer.Registry().Specs()).To(BeEmpty())
	})

	It("replies with the latency of an open port", func() {
		reader.scan = &fsmv2nmap.NmapStatus{PortState: "open", LatencyMs: 1.5, IsRunning: true}

		result, _, err := newAction(map[string]interface{}{"ip": "192.0.2.1", "port": 502}).Execute()
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(models.TestNetworkConnectionResult{PortState: "open", LatencyMs: 1.5}))
	})

	It("fails without the fsmv2 runtime", func() {
		fsmv2client.SetClient(nil)

		result, _, err := newAction(map[string]interface{}{"ip": "192.0.2.1", "port": 502}).Execute()
		Expect(err).To(HaveOccurred())
		Expect(result).To(BeNil())
	})

	DescribeTable("rejects an invalid target",
		func(payload map[string]interface{}) {
			Expect(newAction(payload).Validate()).NotTo(Succeed())
		},
		Entry("empty ip", map[string]interface{}{"ip": "  ", "port": 502}),
		Entry("port 0", map[string]interface{}{"ip": "192.0.2.1", "port": 0}),
		Entry("port above 65535", map[string]interface{}{"ip": "192.0.2.1", "port": 70000}),
	)
})
