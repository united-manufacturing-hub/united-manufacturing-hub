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

package generator

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/connection"
	dataflowcomponent "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/dataflowcomponent"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"go.uber.org/zap"
)

// ProtocolConvertersFromSnapshot converts an optional ManagerSnapshot — potentially
// holding **many** protocol converter instances — into a slice of models.Dfc with type "protocol-converter".
//
// If mgr is nil or no instance could be converted, an empty slice is
// returned.
func ProtocolConvertersFromSnapshot(
	mgr fsm.ManagerSnapshot,
	log *zap.SugaredLogger,
) []models.Dfc {
	if mgr == nil {
		return []models.Dfc{}
	}

	var out []models.Dfc

	for _, inst := range mgr.GetInstances() {
		if pc, err := buildProtocolConverterAsDfc(*inst, log); err == nil {
			out = append(out, pc)
		}
	}

	return out
}

// connectionVarPattern captures the variable name from a single-variable Nmap template action
// such as "{{ .IP }}".
var connectionVarPattern = regexp.MustCompile(`{{\s*\.(\w+)\s*}}`)

// resolveConnectionVar renders a single-variable Nmap template (e.g. "{{ .IP }}") against the
// bridge's user variables and returns the concrete value. The unrendered spec is returned when it
// is not a simple variable reference, or the variable is absent or not a string.
func resolveConnectionVar(spec string, userVars map[string]any) string {
	match := connectionVarPattern.FindStringSubmatch(spec)
	if len(match) <= 1 {
		return spec
	}

	userValue, ok := userVars[match[1]]
	if !ok {
		return spec
	}

	strValue, ok := userValue.(string)
	if !ok {
		return spec
	}

	return strValue
}

// buildProtocolConverterAsDfc translates one Protocol Converter FSMInstanceSnapshot into a models.Dfc
// with type "protocol-converter". It returns an error when the observed state cannot be interpreted.
func buildProtocolConverterAsDfc(
	instance fsm.FSMInstanceSnapshot,
	log *zap.SugaredLogger,
) (models.Dfc, error) {
	observed, ok := instance.LastObservedState.(*protocolconverter.ProtocolConverterObservedStateSnapshot)
	if !ok || observed == nil {
		return models.Dfc{}, fmt.Errorf("observed state %T is not ProtocolConverterObservedStateSnapshot", instance.LastObservedState)
	}

	// ---- health ---------------------------------------------------------
	healthCat := models.Neutral

	switch instance.CurrentState {
	case protocolconverter.OperationalStateActive:
		healthCat = models.Active
	case protocolconverter.OperationalStateDegradedConnection,
		protocolconverter.OperationalStateDegradedRedpanda,
		protocolconverter.OperationalStateDegradedDFC,
		protocolconverter.OperationalStateDegradedOther:
		healthCat = models.Degraded
	case protocolconverter.OperationalStateIdle:
		healthCat = models.Active
	}

	// Generate UUID from the protocol converter name
	uuid := dataflowcomponentserviceconfig.GenerateUUIDFromName(instance.ID)

	// Create connection info for protocol converter
	var connections []models.Connection

	if observed.ObservedProtocolConverterSpecConfig.Config.ConnectionServiceConfig.NmapTemplate != nil &&
		observed.ObservedProtocolConverterSpecConfig.Config.ConnectionServiceConfig.NmapTemplate.Target != "" {
		lastScan := observed.ServiceInfo.ConnectionObservedState.ServiceInfo.NmapObservedState.ServiceInfo.NmapStatus.LastScan

		var lastLatencyMs float64
		if lastScan != nil {
			lastLatencyMs = lastScan.PortResult.LatencyMs
		}

		specTarget := observed.ObservedProtocolConverterSpecConfig.Config.ConnectionServiceConfig.NmapTemplate.Target
		specPort := observed.ObservedProtocolConverterSpecConfig.Config.ConnectionServiceConfig.NmapTemplate.Port

		var target, port string

		if observed.ObservedProtocolConverterSpecConfig.Config.DataflowComponentWriteServiceConfig.WritesToHistorian() {
			resolved := observed.ServiceInfo.ConnectionObservedState.ObservedConnectionConfig.NmapServiceConfig
			if resolved.Target != "" {
				target = resolved.Target
				port = strconv.Itoa(int(resolved.Port))
			} else {
				target = specTarget
				port = specPort
			}
		} else {
			userVars := observed.ObservedProtocolConverterSpecConfig.Variables.User
			target = resolveConnectionVar(specTarget, userVars)
			port = resolveConnectionVar(specPort, userVars)
		}

		connection := models.Connection{
			Name: instance.ID + "-connection",
			UUID: dataflowcomponentserviceconfig.GenerateUUIDFromName(instance.ID + "-connection").String(), // Derive connection UUID from PC UUID
			URI:  fmt.Sprintf("%s:%s", target, port),
			Health: &models.Health{
				Message:       connectionHealthMessage(observed.ServiceInfo.ConnectionFSMState, target, port, lastScan),
				ObservedState: observed.ServiceInfo.ConnectionFSMState,
				DesiredState:  "up", // Connection desired state is typically "up"
				Category:      getHealthCategoryFromState(observed.ServiceInfo.ConnectionFSMState),
			},
			LastLatencyMs: lastLatencyMs,
		}
		connections = append(connections, connection)
	}

	// Check if the protocol converter is initialized by checking if a read dfc is present.
	isInitialized := false

	var input map[string]any
	if observed.ObservedProtocolConverterSpecConfig.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input != nil {
		input = observed.ObservedProtocolConverterSpecConfig.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input
	}

	if len(input) > 0 {
		isInitialized = true
	}

	readDesiredState := observed.ObservedProtocolConverterSpecConfig.ReadDFCDesiredState
	if readDesiredState == "" {
		readDesiredState = instance.DesiredState
	}

	writeDesiredState := observed.ObservedProtocolConverterSpecConfig.WriteDFCDesiredState
	if writeDesiredState == "" {
		writeDesiredState = instance.DesiredState
	}

	readFlowHealth := buildDFCFlowHealth(
		observed.ServiceInfo.DataflowComponentReadFSMState,
		readDesiredState,
	)
	writeFlowHealth := buildDFCFlowHealth(
		observed.ServiceInfo.DataflowComponentWriteFSMState,
		writeDesiredState,
	)

	inputType := dataflowcomponentserviceconfig.BenthosPluginName(input)
	outputType := observed.ObservedProtocolConverterSpecConfig.Config.DataflowComponentWriteServiceConfig.Destination.Protocol

	// No omitempty on DfcBridgeInfo fields: an unconfigured side must serialize as
	// "" (present). The frontend reads bridge.outputType == "" as "not configured";
	// omitting it would read as "absent" and fall back to the wrong render.
	var bridge *models.DfcBridgeInfo
	if inputType != "" || outputType != "" {
		bridge = &models.DfcBridgeInfo{
			InputType:  inputType,
			OutputType: outputType,
		}
	}

	// These two debug logs are the only signal for an operator whose bridge shows
	// "not configured" despite a configured side: a compound/malformed read input,
	// or a write side with no Destination.Protocol (Code-without-Protocol).
	if inputType == "" && len(input) > 0 {
		keys := make([]string, 0, len(input))
		for k := range input {
			keys = append(keys, k)
		}

		log.Debugf("protocol-converter %q: read input present but BenthosPluginName returned empty (compound or malformed input), keys=%v", instance.ID, keys)
	}

	// A Code-only write (Destination.Code set, Protocol empty) leaves outputType
	// empty, so a write-only Code bridge keeps Bridge nil above. That is deliberate:
	// there is no protocol id to report, and the frontend falls back to per-side
	// flow health, which renders the running write correctly. The MC editor can't
	// produce this (Protocol is a required field); it only arises from a
	// hand-edited config. Do not gate on HasOutput() to force a non-nil Bridge —
	// that emits outputType "" for a configured side, which renders as "add write flow".
	writeCfg := observed.ObservedProtocolConverterSpecConfig.Config.DataflowComponentWriteServiceConfig
	if outputType == "" && writeCfg.HasOutput() {
		log.Debugf("protocol-converter %q: write side configured (HasOutput) but Destination.Protocol empty — Code-without-Protocol, OutputType emitted as empty", instance.ID)
	}

	dfc := models.Dfc{
		Type:        models.DfcTypeProtocolConverter,
		UUID:        uuid.String(),
		Name:        &instance.ID,
		Connections: connections,
		Health: &models.Health{
			Message:       getProtocolConverterStatusMessage(instance.CurrentState, observed.ServiceInfo.StatusReason, observed.ServiceInfo.ConnectionFSMState, observed.ServiceInfo.ConnectionObservedState.ServiceInfo.NmapFSMState),
			ObservedState: instance.CurrentState,
			DesiredState:  instance.DesiredState,
			Category:      healthCat,
		},
		ReadFlowHealth:  readFlowHealth,
		WriteFlowHealth: writeFlowHealth,
		// Metrics are added below
		Metrics:       nil,
		Bridge:        bridge,
		IsInitialized: isInitialized,
	}

	svcInfo := observed.ServiceInfo
	avgReadThroughput := 0.0
	avgWriteThroughput := 0.0

	if readMetrics := svcInfo.DataflowComponentReadObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.BenthosMetrics.MetricsState; readMetrics != nil &&
		readMetrics.Input.LastCount > 0 {
		avgReadThroughput = readMetrics.Input.MessagesPerTick / constants.DefaultTickerTime.Seconds()
		if instance.DesiredState == dataflowcomponent.OperationalStateStopped ||
			observed.ObservedProtocolConverterSpecConfig.ReadDFCDesiredState == dataflowcomponent.OperationalStateStopped {
			avgReadThroughput = 0
		}
	}

	if writeMetrics := svcInfo.DataflowComponentWriteObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.BenthosMetrics.MetricsState; writeMetrics != nil &&
		writeMetrics.Output.LastCount > 0 {
		avgWriteThroughput = writeMetrics.Output.MessagesPerTick / constants.DefaultTickerTime.Seconds()
		if instance.DesiredState == dataflowcomponent.OperationalStateStopped ||
			observed.ObservedProtocolConverterSpecConfig.WriteDFCDesiredState == dataflowcomponent.OperationalStateStopped {
			avgWriteThroughput = 0
		}
	}

	if avgReadThroughput > 0 || avgWriteThroughput > 0 {
		dfc.Metrics = &models.DfcMetrics{
			AvgInputThroughputPerMinuteInMsgSec:  avgReadThroughput,
			AvgOutputThroughputPerMinuteInMsgSec: avgWriteThroughput,
		}
	}

	return dfc, nil
}

// getProtocolConverterStatusMessage returns a human-readable status message for the given state.
func getProtocolConverterStatusMessage(state string, statusReason string, connectionState string, nmapState string) string {
	baseMessage := ""
	connectionSuffix := ""

	// Get base message from protocol converter state
	switch state {
	case protocolconverter.OperationalStateActive:
		baseMessage = "Bridge is active and processing data"
	case protocolconverter.OperationalStateIdle:
		baseMessage = "Bridge is idle"
	case protocolconverter.OperationalStateStopped:
		baseMessage = "Bridge is stopped"
	case protocolconverter.OperationalStateDegradedConnection:
		baseMessage = "Bridge connection is degraded"
	case protocolconverter.OperationalStateDegradedRedpanda:
		baseMessage = "Bridge Redpanda connection is degraded"
	case protocolconverter.OperationalStateDegradedDFC:
		baseMessage = "Bridge data flow component is degraded"
	case protocolconverter.OperationalStateDegradedOther:
		baseMessage = "Bridge has other degradation issues"
	case protocolconverter.OperationalStateStartingFailedDFCMissing:
		baseMessage = "No DFC added yet"
	default:
		baseMessage = "Bridge state: " + state
	}

	// Add connection state information if available
	if connectionState != "" {
		switch connectionState {
		case connection.OperationalStateUp:
			if state == protocolconverter.OperationalStateActive {
				connectionSuffix = " with healthy connection"
			}
		case connection.OperationalStateDown:
			connectionSuffix = " - connection is down"
		case connection.OperationalStateDegraded:
			connectionSuffix = " - connection is unstable"
		case connection.OperationalStateStarting:
			connectionSuffix = " - connection is being established"
		default:
			// For specific error states or unknown states, include the raw connection state
			if connectionState != "unknown" && connectionState != "" {
				connectionSuffix = " - connection: " + connectionState
			}
		}
	}

	// Add Nmap state information if available
	if nmapState != "" {
		nmapSuffix := ""

		switch nmapState {
		case fsmv2nmap.OperationalStateOpen:
			nmapSuffix = " (port is open)"
		case fsmv2nmap.OperationalStateClosed:
			nmapSuffix = " (port is closed)"
		case fsmv2nmap.OperationalStateFiltered:
			nmapSuffix = " (port is filtered by firewall)"
		case fsmv2nmap.OperationalStateUnfiltered:
			nmapSuffix = " (port is unfiltered)"
		case fsmv2nmap.OperationalStateOpenFiltered:
			nmapSuffix = " (port is open or filtered)"
		case fsmv2nmap.OperationalStateClosedFiltered:
			nmapSuffix = " (port is closed or filtered)"
		case fsmv2nmap.OperationalStateStarting:
			nmapSuffix = " (nmap is starting)"
		case fsmv2nmap.OperationalStateStopped:
			nmapSuffix = " (nmap is stopped)"
		case fsmv2nmap.OperationalStateDegraded:
			nmapSuffix = " (nmap execution failed)"
		default:
			nmapSuffix = fmt.Sprintf(" (unexpected nmap state: %s)", nmapState)
		}

		// Only add nmap details if they add meaningful information
		if connectionSuffix == "" {
			connectionSuffix = nmapSuffix
		} else if nmapSuffix != "" {
			connectionSuffix += nmapSuffix
		}
	}

	return baseMessage + connectionSuffix + " - " + statusReason
}

// buildDFCFlowHealth creates a Health for an individual read or write data flow component.
// Returns nil if the flow has no FSM state (i.e., it is not configured).
func buildDFCFlowHealth(fsmState string, desiredState string) *models.Health {
	if fsmState == "" {
		return nil
	}

	return &models.Health{
		Message:       getDFCFlowStatusMessage(fsmState),
		ObservedState: fsmState,
		DesiredState:  desiredState,
		Category:      getDFCHealthCategory(fsmState),
	}
}

// getDFCFlowStatusMessage returns a human-readable status message for a DFC flow state.
func getDFCFlowStatusMessage(state string) string {
	switch state {
	case dataflowcomponent.OperationalStateActive:
		return "Flow is active and processing data"
	case dataflowcomponent.OperationalStateIdle:
		return "Flow is idle"
	case dataflowcomponent.OperationalStateStopped:
		return "Flow is stopped"
	case dataflowcomponent.OperationalStateStopping:
		return "Flow is stopping"
	case dataflowcomponent.OperationalStateStarting:
		return "Flow is starting"
	case dataflowcomponent.OperationalStateStartingFailed:
		return "Flow failed to start"
	case dataflowcomponent.OperationalStateDegraded:
		return "Flow is degraded"
	default:
		return "Flow state: " + state
	}
}

// getDFCHealthCategory maps a DFC FSM state to a HealthCategory.
func getDFCHealthCategory(state string) models.HealthCategory {
	switch state {
	case dataflowcomponent.OperationalStateActive, dataflowcomponent.OperationalStateIdle:
		return models.Active
	case dataflowcomponent.OperationalStateDegraded, dataflowcomponent.OperationalStateStartingFailed:
		return models.Degraded
	default:
		return models.Neutral
	}
}

func connectionHealthMessage(state string, target string, port string, lastScan *fsmv2nmap.NmapScanResult) string {
	connectionFailing := state == connection.OperationalStateDown || state == connection.OperationalStateDegraded
	if !connectionFailing {
		return state
	}

	if lastScan == nil {
		return state
	}

	if lastScan.DialFailure == nil {
		return state
	}

	return dialFailureMessage(*lastScan.DialFailure, target, port, lastScan.DialError)
}

func dialFailureMessage(failure fsmv2nmap.DialFailure, target string, port string, dialError string) string {
	switch failure {
	case fsmv2nmap.DialFailureDNSTimeout:
		return fmt.Sprintf("The lookup of %s timed out. Check the DNS server this instance uses.", target)
	case fsmv2nmap.DialFailureDNSError:
		return target + " could not be found. Check the host name in the bridge's connection, or use the IP address."
	case fsmv2nmap.DialFailureRefused:
		return fmt.Sprintf("The device at %s refused the connection on port %s. Check the port and that the device's server is running.", target, port)
	case fsmv2nmap.DialFailureUnreachable:
		return fmt.Sprintf("The device at %s can't be reached from this instance. Check the network route and the firewall.", target)
	case fsmv2nmap.DialFailureConnectTimeout:
		return fmt.Sprintf("The device at %s isn't responding on port %s. Check if it's powered on and connected to the network.", target, port)
	case fsmv2nmap.DialFailureReset:
		return fmt.Sprintf("The device at %s closed the connection on port %s right away. Check how many clients the device accepts at once, and the firewall.", target, port)
	default:
		return fmt.Sprintf("The connection check to %s:%s failed: %s", target, port, dialError)
	}
}

// getHealthCategoryFromState converts a FSM state string to models.HealthCategory.
func getHealthCategoryFromState(state string) models.HealthCategory {
	switch state {
	case connection.OperationalStateUp:
		return models.Active
	case connection.OperationalStateDown, connection.OperationalStateDegraded, connection.OperationalStateStopped:
		return models.Degraded
	case protocolconverter.OperationalStateIdle:
		return models.Active
	default:
		return models.Neutral
	}
}
