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

package graphql

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// GHSA-33vc-2298-wqj8: github.com/coder/websocket before v1.8.16 stores every
// comma-separated token of the Connection header before it checks the
// handshake, so a header made of delimiters costs about 100 times its size.
var _ = Describe("GraphQL subscription handshake", func() {
	var (
		server *Server
		port   int
	)

	BeforeEach(func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())

		port = listener.Addr().(*net.TCPAddr).Port
		Expect(listener.Close()).To(Succeed())

		server, err = NewServer(&Resolver{}, &ServerConfig{Port: port}, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(server.Start(context.Background())).To(Succeed())

		Eventually(func() error {
			conn, dialErr := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if dialErr == nil {
				_ = conn.Close()
			}

			return dialErr
		}, 5*time.Second, 20*time.Millisecond).Should(Succeed())
	})

	AfterEach(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		Expect(server.Stop(ctx)).To(Succeed())
	})

	It("rejects a Connection header made of delimiters without allocating a multiple of its size", func() {
		const delimiters = 1000 * 1000 // just under net/http's default 1 MiB header limit

		request := "GET /graphql HTTP/1.1\r\n" +
			fmt.Sprintf("Host: 127.0.0.1:%d\r\n", port) +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade" + strings.Repeat(",", delimiters) + "\r\n" +
			"\r\n"

		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		Expect(err).NotTo(HaveOccurred())

		defer func() { _ = conn.Close() }()

		Expect(conn.SetDeadline(time.Now().Add(10 * time.Second))).To(Succeed())

		runtime.GC()

		var before runtime.MemStats
		runtime.ReadMemStats(&before)

		_, err = conn.Write([]byte(request))
		Expect(err).NotTo(HaveOccurred())
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		Expect(err).NotTo(HaveOccurred())

		_ = resp.Body.Close()

		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		allocated := after.TotalAlloc - before.TotalAlloc
		GinkgoWriter.Printf("handshake allocated %d MiB\n", allocated>>20)

		// The request lacks Sec-WebSocket-Version, so the WebSocket library
		// itself rejects it: this also shows the request reached its handshake
		// parsing rather than another listener on the port.
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
		// v1.8.15 allocates about 100 MiB here; v1.8.16 a few MiB, mostly
		// net/http reading the header itself.
		Expect(allocated).To(BeNumerically("<", 32<<20))
	})
})
