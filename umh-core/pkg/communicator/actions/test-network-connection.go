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

// TestNetworkConnection checks once whether a TCP port accepts connections
// from this instance.

package actions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/sentry"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// testNetworkConnectionTimeout bounds the connection attempt, so a target that
// drops packets reports a timeout while the user still waits for the reply.
const testNetworkConnectionTimeout = 5 * time.Second

// TestNetworkConnectionAction implements the Action interface for checking
// whether a TCP port is open.
type TestNetworkConnectionAction struct {
	outboundChannel chan *models.UMHMessage

	payload models.TestNetworkConnectionPayload

	userEmail    string
	actionUUID   uuid.UUID
	instanceUUID uuid.UUID
}

// NewTestNetworkConnectionAction returns an un-parsed action instance.
func NewTestNetworkConnectionAction(
	userEmail string,
	actionUUID uuid.UUID,
	instanceUUID uuid.UUID,
	outboundChannel chan *models.UMHMessage,
) *TestNetworkConnectionAction {
	return &TestNetworkConnectionAction{
		userEmail:       userEmail,
		actionUUID:      actionUUID,
		instanceUUID:    instanceUUID,
		outboundChannel: outboundChannel,
	}
}

// Parse implements the Action interface. The payload's datasource field
// describes what the user connects to; the check is the same for every kind,
// so it is not read.
func (a *TestNetworkConnectionAction) Parse(payload interface{}) error {
	parsed, err := ParseActionPayload[models.TestNetworkConnectionPayload](payload)
	if err != nil {
		return fmt.Errorf("failed to parse payload: %w", err)
	}

	parsed.IP = strings.TrimSpace(parsed.IP)
	a.payload = parsed

	return nil
}

// Validate implements the Action interface. The target may be an IP address
// or a hostname.
func (a *TestNetworkConnectionAction) Validate() error {
	if a.payload.IP == "" {
		return errors.New("ip must not be empty")
	}

	if a.payload.Port < 1 || a.payload.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", a.payload.Port)
	}

	return nil
}

// getUserEmail implements the Action interface.
func (a *TestNetworkConnectionAction) getUserEmail() string {
	return a.userEmail
}

// getUuid implements the Action interface.
func (a *TestNetworkConnectionAction) getUuid() uuid.UUID {
	return a.actionUUID
}

// Execute implements the Action interface. It opens one TCP connection to the
// target and closes it without writing. A closed port is a successful check:
// the reply says closed and why.
func (a *TestNetworkConnectionAction) Execute() (interface{}, map[string]interface{}, error) {
	port := strconv.Itoa(int(a.payload.Port))

	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		fmt.Sprintf("Checking whether %s:%s accepts connections", a.payload.IP, port),
		a.outboundChannel, models.TestNetworkConnection)

	ctx, cancel := context.WithTimeout(context.Background(), testNetworkConnectionTimeout)
	defer cancel()

	start := time.Now()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(a.payload.IP, port))
	if err != nil {
		failure := fsmv2nmap.ClassifyDialError(err)
		if failure == fsmv2nmap.DialFailureUnknown {
			// The error text names the target, which must not reach Sentry.
			CommunicatorFSMLogger().SentryWarn(deps.FeatureTestNetworkConnection, communicatorHierarchyPath,
				"test_network_connection_dial_failure_unknown",
				deps.String("owner", "umh"),
				deps.String("error_types", sentry.ExtractErrorTypes(err)))
		}

		// The terminal ActionFinishedSuccessfull reply is sent by the caller (see actions.go).
		return models.TestNetworkConnectionResult{
			PortState:   string(fsmv2nmap.PortStateClosed),
			DialFailure: string(failure),
			Message:     failure.Message(a.payload.IP, port, ""),
		}, nil, nil
	}

	latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
	_ = conn.Close()

	return models.TestNetworkConnectionResult{
		PortState: string(fsmv2nmap.PortStateOpen),
		LatencyMs: latencyMs,
	}, nil, nil
}
