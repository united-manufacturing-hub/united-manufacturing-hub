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
	"io"
	"net"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/actions"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

var _ = Describe("TestNetworkConnection", func() {
	var outboundChannel chan *models.UMHMessage

	BeforeEach(func() {
		outboundChannel = make(chan *models.UMHMessage, 10)
	})

	newAction := func(payload map[string]interface{}) *actions.TestNetworkConnectionAction {
		action := actions.NewTestNetworkConnectionAction("test@example.com", uuid.New(), uuid.New(), outboundChannel)
		Expect(action.Parse(payload)).To(Succeed())

		return action
	}

	It("reports an open port and closes the connection without writing to it", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = listener.Close() }()

		received := make(chan []byte, 1)

		go func() {
			defer GinkgoRecover()

			conn, err := listener.Accept()
			Expect(err).NotTo(HaveOccurred())

			defer func() { _ = conn.Close() }()

			// ReadAll returns once the action closes its end (EOF).
			data, err := io.ReadAll(conn)
			Expect(err).NotTo(HaveOccurred())

			received <- data
		}()

		port := listener.Addr().(*net.TCPAddr).Port

		result, _, err := newAction(map[string]interface{}{"ip": "127.0.0.1", "port": port}).Execute()
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(HaveField("PortState", "open"))
		Expect(result).To(HaveField("DialFailure", BeEmpty()))
		Expect(result).To(HaveField("Message", BeEmpty()))
		Eventually(received).Should(Receive(BeEmpty()))
	})

	It("reports a refused connection as a closed port with a message for the user", func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		port := listener.Addr().(*net.TCPAddr).Port
		Expect(listener.Close()).To(Succeed())

		result, _, err := newAction(map[string]interface{}{"ip": "127.0.0.1", "port": port}).Execute()
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(HaveField("PortState", "closed"))
		Expect(result).To(HaveField("DialFailure", "refused"))
		Expect(result).To(HaveField("Message", ContainSubstring("refused the connection")))
	})

	It("reports a host name that does not resolve as a closed port", func() {
		result, _, err := newAction(map[string]interface{}{"ip": "no-such-host.invalid", "port": 502}).Execute()
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(HaveField("PortState", "closed"))
		Expect(result).To(HaveField("DialFailure", "dns_error"))
		Expect(result).To(HaveField("Message", ContainSubstring("could not be found")))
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
