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

// TestNetworkConnection checks once whether a TCP port accepts connections. It
// runs an fsmv2 nmap worker for the target, replies with that worker's first
// scan, and removes the worker again.

package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// testNetworkConnectionTimeout bounds the whole check. The worker needs a few
// supervisor ticks to start, and its dial to a port that drops packets only
// ends at the collector's observation timeout (about 2s).
const testNetworkConnectionTimeout = 15 * time.Second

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

// Execute implements the Action interface. A closed port is a successful
// check: the reply says closed and why.
func (a *TestNetworkConnectionAction) Execute() (interface{}, map[string]interface{}, error) {
	port := uint16(a.payload.Port)

	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		fmt.Sprintf("Checking whether %s:%d accepts connections", a.payload.IP, port),
		a.outboundChannel, models.TestNetworkConnection)

	ctx, cancel := context.WithTimeout(context.Background(), testNetworkConnectionTimeout)
	defer cancel()

	// The action UUID keeps the worker's name unique, so two checks never
	// share a worker or read each other's scan.
	status, err := fsmv2nmap.CheckOnce(ctx, fsmv2client.GetClient(),
		"test-network-connection-"+a.actionUUID.String(), a.payload.IP, port)
	if err != nil {
		// The target's state never makes this fail, so it is an instance fault.
		CommunicatorFSMLogger().SentryWarn(deps.FeatureFSMv2, communicatorHierarchyPath, "test_network_connection_failed",
			deps.Err(err))

		message := fmt.Sprintf("Failed to check %s:%d: %v", a.payload.IP, port, err)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			message, a.outboundChannel, models.TestNetworkConnection)

		return nil, nil, errors.New(message)
	}

	result := models.TestNetworkConnectionResult{
		PortState: status.PortState,
		LatencyMs: status.LatencyMs,
		DialError: status.DialError,
	}
	if status.DialFailure != nil {
		result.DialFailure = string(*status.DialFailure)
	}

	// The terminal ActionFinishedSuccessfull reply is sent by the caller (see actions.go).
	return result, nil, nil
}
