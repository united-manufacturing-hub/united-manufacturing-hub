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

// Package actions contains implementations of the Action interface that create
// and manage protocol converter configurations in the UMH system.
//
// -----------------------------------------------------------------------------
// BUSINESS CONTEXT
// -----------------------------------------------------------------------------
// A Protocol Converter (PC) in UMH connects external data sources/sinks to the
// unified namespace using templated configurations. "Deploying" a protocol
// converter means:
//
//   1. Creating a new configuration entry with a YAML anchor template
//   2. Setting IP and PORT as template variables
//   3. Generating a UUID based on the component name
//   4. Adding the configuration to the central store
//
// The action creates a minimal protocol converter that can later be enhanced
// with actual dataflow component configurations through edit actions.
// -----------------------------------------------------------------------------

package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/variables"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/dataflowcomponent"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

// DeployProtocolConverterAction implements the Action interface for deploying a
// new Protocol Converter. All fields are immutable after construction to
// avoid race conditions.
type DeployProtocolConverterAction struct {
	configManager config.ConfigManager

	outboundChannel       chan *models.UMHMessage
	systemSnapshotManager *fsm.SnapshotManager // Snapshot Manager holds the latest system snapshot
	actionLogger          *zap.SugaredLogger
	fsmLogger             deps.FSMLogger

	userEmail string
	// Parsed request payload (only populated after Parse)
	payload models.ProtocolConverter

	actionUUID        uuid.UUID
	instanceUUID      uuid.UUID
	ignoreHealthCheck bool

	tickInterval time.Duration
	awaitTimeout time.Duration
}

// NewDeployProtocolConverterAction returns an un-parsed action instance.
func NewDeployProtocolConverterAction(userEmail string, actionUUID uuid.UUID, instanceUUID uuid.UUID, outboundChannel chan *models.UMHMessage, configManager config.ConfigManager, systemSnapshotManager *fsm.SnapshotManager) *DeployProtocolConverterAction {
	al := logger.For(logger.ComponentCommunicator).With("user", userEmail)

	return &DeployProtocolConverterAction{
		userEmail:             userEmail,
		actionUUID:            actionUUID,
		instanceUUID:          instanceUUID,
		outboundChannel:       outboundChannel,
		configManager:         configManager,
		actionLogger:          al,
		fsmLogger:             deps.NewFSMLogger(al),
		systemSnapshotManager: systemSnapshotManager,
	}
}

// Parse implements the Action interface by extracting protocol converter configuration from the payload.
func (a *DeployProtocolConverterAction) Parse(payload interface{}) error {
	a.ignoreHealthCheck = false

	// Parse the payload to get the protocol converter configuration
	parsedPayload, err := ParseActionPayload[models.ProtocolConverter](payload)
	if err != nil {
		// The Management Console builds the payload's shape, so a shape this cannot read is its bug.
		a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", err, "deploy_protocol_converter_parse_failed")

		return fmt.Errorf("failed to parse payload: %w", err)
	}

	a.payload = parsedPayload

	if parsedPayload.ReadDFC != nil && parsedPayload.ReadDFC.IgnoreErrors != nil {
		a.ignoreHealthCheck = *parsedPayload.ReadDFC.IgnoreErrors
	}
	// OR-merge: if either DFC requests skipping errors, skip the health-check wait for
	// the entire PC. This means a write DFC with IgnoreErrors=true also suppresses the
	// read DFC health check. This is intentional: the frontend sets IgnoreErrors when it
	// cannot guarantee a DFC will reach a healthy state (e.g. experimental outputs).
	if parsedPayload.WriteDFCPayload != nil && parsedPayload.WriteDFCPayload.IgnoreErrors != nil {
		a.ignoreHealthCheck = a.ignoreHealthCheck || *parsedPayload.WriteDFCPayload.IgnoreErrors
	}

	a.actionLogger.Debugf("Parsed DeployProtocolConverter action payload: name=%s, ip=%s, port=%d",
		a.payload.Name, a.payload.Connection.IP, a.payload.Connection.Port)

	return nil
}

// Validate performs validation of the parsed payload.
func (a *DeployProtocolConverterAction) Validate() error {
	var missingField string

	switch {
	case a.payload.Name == "":
		missingField = "Name"
	case a.payload.Connection.IP == "":
		missingField = "Connection.IP"
	case a.payload.Connection.Port == 0:
		missingField = "Connection.Port"
	}

	if missingField != "" {
		err := errors.New("missing required field " + missingField)
		// The Management Console always sends these fields, so a missing one is its bug.
		a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", err, "deploy_protocol_converter_missing_field")

		return err
	}

	if err := config.ValidateComponentName(a.payload.Name); err != nil {
		return err
	}

	// Always validate the read DFC, even if it's nil (ignoreErrors will handle it)
	if err := validateReadProtocolConverterDFC(a.payload.ReadDFC); err != nil {
		return err
	}

	// Validate the write DFC, if present. Might not exist for read-only bridges
	if w := a.payload.WriteDFCPayload; w != nil {
		if err := validateWriteDFCConfig(&w.DataflowComponentWriteConfigInput, w.State); err != nil {
			return err
		}
	}

	return nil
}

// Execute implements the Action interface by creating the protocol converter configuration.
func (a *DeployProtocolConverterAction) Execute() (interface{}, map[string]interface{}, error) {
	a.actionLogger.Info("Executing DeployProtocolConverter action")

	// Send confirmation that action is starting
	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionConfirmed,
		"Starting deployment of Bridge: "+a.payload.Name, a.outboundChannel, models.DeployProtocolConverter)

	// Create the protocol converter config with template and variables
	pcConfig, err := a.createProtocolConverterConfig()
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to create protocol converter configuration: %v", err)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, a.outboundChannel, models.DeployProtocolConverter)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", err, "deploy_protocol_converter_create_config_failed",
			deps.String("name", a.payload.Name))

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	// currently, we canot reuse templates, so we need to create a new one
	pcConfig.ProtocolConverterServiceConfig.TemplateRef = pcConfig.Name

	// Add to configuration
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	currentConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to read current config: %v", err)
		SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, models.ErrRetryConfigReadFailed, nil, a.outboundChannel, models.DeployProtocolConverter, nil)
		a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", err, "deploy_protocol_converter_read_config_failed")

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	if err := writeTopicViolation(pcConfig, currentConfig); err != nil {
		errorMsg := fmt.Sprintf("Failed to deploy Bridge: %v", err)
		SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, models.ErrValidationFailed, nil, a.outboundChannel, models.DeployProtocolConverter, nil)

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		"Adding Bridge to configuration...", a.outboundChannel, models.DeployProtocolConverter)

	err = a.configManager.AtomicAddProtocolConverter(ctx, pcConfig)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to add Bridge: %v", err)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, a.outboundChannel, models.DeployProtocolConverter)
		a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", err, "deploy_protocol_converter_add_failed",
			deps.String("pcConfig", pcConfig.String()))

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	// Generate the UUID for the response
	pcUUID := dataflowcomponentserviceconfig.GenerateUUIDFromName(a.payload.Name)

	// Create response with the filled UUID
	response := models.ProtocolConverter{
		UUID:       &pcUUID,
		Name:       a.payload.Name,
		Location:   a.payload.Location,
		Connection: a.payload.Connection,
		// ReadDFC, WriteDFC, and TemplateInfo are nil as they will be added later
	}

	SendActionReplyV2(
		a.instanceUUID,
		a.userEmail,
		a.actionUUID,
		models.ActionExecuting,
		fmt.Sprintf(
			"Waiting for Bridge to be %s...",
			pcConfig.DesiredFSMState,
		),
		"",
		map[string]interface{}{"uuid": pcUUID.String()},
		a.outboundChannel,
		models.DeployProtocolConverter,
		nil,
	)

	// check against observedState
	if a.systemSnapshotManager != nil && !a.ignoreHealthCheck {
		errCode, lastSnapshot, flowsWithConfigError, err := a.waitForComponentToAppear(pcConfig)
		if err != nil {
			// err is already a self-contained user message, so send it as-is
			// instead of wrapping it again.
			// Config is kept (no rollback), so return the UUID. The frontend uses
			// it to offer fixing the persisted bridge from the editing view.
			SendActionReplyV2(
				a.instanceUUID,
				a.userEmail,
				a.actionUUID,
				models.ActionFinishedWithFailure,
				err.Error(),
				errCode,
				map[string]interface{}{"uuid": pcUUID.String()},
				a.outboundChannel,
				models.DeployProtocolConverter,
				nil,
			)

			stopCtx, stopCancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
			defer stopCancel()

			currentConfig, getErr := a.configManager.GetConfig(stopCtx, 0)
			if getErr != nil {
				a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", getErr, "deploy_protocol_converter_stop_on_failure_get_config_failed",
					deps.String("name", a.payload.Name))

				return nil, nil, err
			}

			var (
				pcToStop config.ProtocolConverterConfig
				found    bool
			)

			for _, pc := range currentConfig.ProtocolConverter {
				if dataflowcomponentserviceconfig.GenerateUUIDFromName(pc.Name) == pcUUID {
					pcToStop = pc
					found = true

					break
				}
			}

			if !found {
				// Bridge no longer exists (e.g. deleted during the wait): nothing to stop.
				return nil, nil, err
			}

			// Empty desired state ("") means active (pre-write flow), so gate vs
			// stopped rather than active to avoid treating an active flow as stopped.
			readActive := pcToStop.ProtocolConverterServiceConfig.ReadDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped
			writeActive := pcToStop.ProtocolConverterServiceConfig.WriteDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped
			activeFlows := dfcTypeFromPresence(readActive, writeActive)

			if activeFlows == DFCTypeEmpty {
				pcToStop.DesiredFSMState = protocolconverter.OperationalStateStopped
			} else {
				stopping := flowsToStop(flowsWithConfigError, lastSnapshot, activeFlows)
				if stopping.includesRead() {
					pcToStop.ProtocolConverterServiceConfig.ReadDFCDesiredState = protocolconverterserviceconfig.DFCDesiredStateStopped
				}

				if stopping.includesWrite() {
					pcToStop.ProtocolConverterServiceConfig.WriteDFCDesiredState = protocolconverterserviceconfig.DFCDesiredStateStopped

				}
			}

			if _, editErr := a.configManager.AtomicEditProtocolConverter(stopCtx, pcUUID, pcToStop); editErr != nil {
				a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", editErr, "deploy_protocol_converter_stop_on_failure_failed",
					deps.String("name", a.payload.Name))
			}

			return nil, nil, err
		}
	}

	var successMsg string
	if a.ignoreHealthCheck {
		successMsg = fmt.Sprintf(
			`Bridge deployed (health check skipped; state '%s' not verified)`,
			pcConfig.DesiredFSMState,
		)
	} else {
		successMsg = fmt.Sprintf(
			`Bridge was successfully deployed and reached the expected state '%s'`,
			pcConfig.DesiredFSMState,
		)
	}

	SendActionReply(
		a.instanceUUID,
		a.userEmail,
		a.actionUUID,
		models.ActionExecuting,
		successMsg,
		a.outboundChannel,
		models.DeployProtocolConverter,
	)

	return response, nil, nil
}

// createProtocolConverterConfig creates a ProtocolConverterConfig with templated configuration.
func (a *DeployProtocolConverterAction) createProtocolConverterConfig() (config.ProtocolConverterConfig, error) {
	return buildProtocolConverterConfig(a.payload)
}

// buildProtocolConverterConfig builds a ProtocolConverterConfig with templated
// configuration from a parsed protocol converter payload.
func buildProtocolConverterConfig(payload models.ProtocolConverter) (config.ProtocolConverterConfig, error) {
	userVars := buildUserScope(payload.TemplateInfo)

	var writeDFC dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput
	if w := payload.WriteDFCPayload; w != nil {
		writeDFC = w.DataflowComponentWriteConfigInput
	}

	// Resolve the connection template once from the write DFC. A bridge that writes to the
	// historian inherits the historian connection and stores no IP/PORT variables; any other
	// bridge uses the {{ .IP }}/{{ .PORT }} template and stores them. The same decision drives
	// both the variable merge and the stored connection template.
	connectionTemplate := newIPPortConnectionTemplate()
	if writesToHistorian(writeDFC) {
		connectionTemplate = historianConnectionTemplate()
	} else {
		userVars["IP"] = payload.Connection.IP
		userVars["PORT"] = strconv.FormatUint(uint64(payload.Connection.Port), 10)
	}

	tmpl := protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
		ConnectionServiceConfig:             connectionTemplate,
		DataflowComponentReadServiceConfig:  dataflowcomponentserviceconfig.DataflowComponentServiceConfig{},
		DataflowComponentWriteServiceConfig: writeDFC,
	}

	if payload.ReadDFC != nil {
		readSvcCfg, err := buildReadDFCServiceConfig(dfcToPayload(payload.ReadDFC), payload.Name)
		if err != nil {
			return config.ProtocolConverterConfig{}, err
		}

		tmpl.DataflowComponentReadServiceConfig = readSvcCfg
	}

	var readDFCDesiredState, writeDFCDesiredState string
	if payload.ReadDFC != nil {
		readDFCDesiredState = payload.ReadDFC.State
	}

	if payload.WriteDFCPayload != nil {
		writeDFCDesiredState = payload.WriteDFCPayload.State
	}

	spec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
		Config:               tmpl,
		Variables:            variables.VariableBundle{User: userVars},
		Location:             convertIntMapToStringMap(payload.Location),
		ReadDFCDesiredState:  readDFCDesiredState,
		WriteDFCDesiredState: writeDFCDesiredState,
	}

	return config.ProtocolConverterConfig{
		FSMInstanceConfig: config.FSMInstanceConfig{
			Name:            payload.Name,
			DesiredFSMState: protocolconverter.OperationalStateActive,
		},
		ProtocolConverterServiceConfig: spec,
	}, nil
}

// getUserEmail implements the Action interface by returning the user email associated with this action.
func (a *DeployProtocolConverterAction) getUserEmail() string {
	return a.userEmail
}

// getUuid implements the Action interface by returning the UUID of this action.
func (a *DeployProtocolConverterAction) getUuid() uuid.UUID {
	return a.actionUUID
}

// GetParsedPayload returns the parsed payload - exposed primarily for testing purposes.
func (a *DeployProtocolConverterAction) GetParsedPayload() models.ProtocolConverter {
	return a.payload
}

// waitForComponentToAppear polls live FSM state until the new component
// reaches the desired state, a flow logs a benthos config error, or the timeout hits.
// errCode tells the frontend whether a retry can help; err is the user-facing error.
func (a *DeployProtocolConverterAction) waitForComponentToAppear(pcConfig config.ProtocolConverterConfig) (
	errCode string,
	lastSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot,
	flowsWithConfigError DFCType,
	err error,
) {
	desiredState := pcConfig.DesiredFSMState

	tickInterval := a.tickInterval
	if tickInterval == 0 {
		tickInterval = constants.ActionTickerTime
	}

	timeoutDuration := a.awaitTimeout
	if timeoutDuration == 0 {
		timeoutDuration = constants.DataflowComponentWaitForActiveTimeout
	}

	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	timeout := time.After(timeoutDuration)
	startTime := time.Now()

	// Track last known blocking reason for timeout error message
	var lastStatusReason string

	// what the last tick saw, for deciding at timeout who must fix the bridge
	var (
		lastState                    string
		lastWriteFlowConfigErrorOnly bool
		scannedSinceStart            bool
		deviceUnreachable            bool
	)

	var sentReadLogs, sentWriteLogs []s6.LogEntry

	for {
		elapsed := time.Since(startTime)
		remaining := timeoutDuration - elapsed
		remainingSeconds := int(remaining.Seconds())

		select {
		case <-timeout:
			stateMessage := Label("deploy", a.payload.Name) + "timeout reached"
			SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting, stateMessage,
				a.outboundChannel, models.DeployProtocolConverter)

			// Config is kept on failure so the user does not lose it. The bridge
			// can be fixed from the editing view.
			errorMsg := fmt.Sprintf("Bridge '%s' did not reach state '%s' within the timeout period", a.payload.Name, desiredState)
			if lastStatusReason != "" {
				errorMsg = fmt.Sprintf("Bridge '%s' did not become healthy: %s", a.payload.Name, lastStatusReason)
			} else {
				errorMsg += ". Please check system load or component configuration and try again"
			}

			timeoutErr := errors.New(errorMsg)

			event := rolloutTimeoutSentryEvent("deploy_protocol_converter", lastState, nil, deviceUnreachable, !scannedSinceStart, lastWriteFlowConfigErrorOnly)
			if event != "" {
				a.fsmLogger.SentryError(deps.FeatureDeploymentSaveConfig, "", timeoutErr, event,
					deps.String("name", a.payload.Name),
					deps.String("pcConfig", pcConfig.String()),
					deps.String("desiredState", desiredState),
					deps.String("lastStatusReason", lastStatusReason))
			}

			return models.ErrDeployTimeout, lastSnapshot, DFCTypeEmpty, timeoutErr

		case <-ticker.C:
			// the snapshot manager holds the latest system snapshot which is asynchronously updated by the other goroutines
			// we need to get a deep copy of it to prevent race conditions
			systemSnapshot := a.systemSnapshotManager.GetDeepCopySnapshot()
			if protocolConverterManager, exists := systemSnapshot.Managers[constants.ProtocolConverterManagerName]; exists {
				instances := protocolConverterManager.GetInstances()
				found := false

				for _, instance := range instances {
					curName := instance.ID
					if curName != a.payload.Name {
						continue
					}

					found = true
					lastState = instance.CurrentState

					// Check if the protocol converter has reached the desired state
					// For "active" state: accept "active", "idle", or "starting_failed_dfc_missing" (empty bridges)
					// For "stopped" state: accept only "stopped"
					var acceptedStates []string

					switch desiredState {
					case dataflowcomponent.OperationalStateActive:
						// Note: starting_failed_dfc_missing is a valid state for empty bridges (no DFCs configured yet)
						// This allows the deploy → edit workflow where deploy creates an empty bridge and edit adds DFCs later
						acceptedStates = []string{
							protocolconverter.OperationalStateActive,
							protocolconverter.OperationalStateIdle,
							protocolconverter.OperationalStateStartingFailedDFCMissing,
						}
					case dataflowcomponent.OperationalStateStopped:
						acceptedStates = []string{
							protocolconverter.OperationalStateStopped,
						}
					}

					for _, acceptedState := range acceptedStates {
						if instance.CurrentState == acceptedState {
							return "", lastSnapshot, DFCTypeEmpty, nil
						}
					}

					// Get more detailed status information from the protocol converter snapshot
					currentStateReason := "current state: " + instance.CurrentState

					// Cast the instance LastObservedState to a protocolconverter instance
					pcSnapshot, ok := instance.LastObservedState.(*protocolconverter.ProtocolConverterObservedStateSnapshot)
					if ok && pcSnapshot != nil {
						lastSnapshot = pcSnapshot
						lastWriteFlowConfigErrorOnly = onlyWriteFlowConfigFails(pcConfig.ProtocolConverterServiceConfig, pcSnapshot)

						connection := pcSnapshot.ServiceInfo.ConnectionObservedState.ServiceInfo
						lastScan := connection.NmapObservedState.ServiceInfo.NmapStatus.LastScan
						// a scan from before this deploy may have checked an old endpoint
						scanIsFromThisDeploy := lastScan != nil && lastScan.Timestamp.After(startTime)

						if scanIsFromThisDeploy {
							scannedSinceStart = true
							deviceUnreachable = lastScan.PortResult.State != string(fsmv2nmap.PortStateOpen)
						}

						if pcSnapshot.ServiceInfo.StatusReason != "" {
							// Use the raw status reason from FSM - frontend will handle enhancement
							lastStatusReason = pcSnapshot.ServiceInfo.StatusReason
							currentStateReason = pcSnapshot.ServiceInfo.StatusReason
						}

						readLogs := flowBenthosLogs(pcSnapshot.ServiceInfo.DataflowComponentReadObservedState)
						writeLogs := flowBenthosLogs(pcSnapshot.ServiceInfo.DataflowComponentWriteObservedState)
						sentReadLogs = SendLimitedLogs(readLogs, sentReadLogs, a.instanceUUID, a.userEmail, a.actionUUID, a.outboundChannel, models.DeployProtocolConverter, remainingSeconds)
						sentWriteLogs = SendLimitedLogs(writeLogs, sentWriteLogs, a.instanceUUID, a.userEmail, a.actionUUID, a.outboundChannel, models.DeployProtocolConverter, remainingSeconds)

						if failure, failed := terminalFailure(a.payload.Name, pcSnapshot.ServiceInfo.Admission, readLogs, writeLogs, startTime); failed {
							// umh-core generates part of the config that benthos lints, so a
							// config error may be UMH's to fix.
							if failure.code == models.ErrConfigFileInvalid {
								a.fsmLogger.SentryWarn(deps.FeatureDeploymentSaveConfig, "", "deploy_protocol_converter_config_error",
									deps.String("name", a.payload.Name),
									deps.String("configError", failure.message))
							}

							return failure.code, lastSnapshot, failure.flows, errors.New(failure.message)
						}
					}

					stateMessage := RemainingPrefixSec(remainingSeconds) + currentStateReason
					SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
						stateMessage, a.outboundChannel, models.DeployProtocolConverter)
				}

				if !found {
					stateMessage := RemainingPrefixSec(remainingSeconds) + "waiting for it to appear in the config"
					SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
						stateMessage, a.outboundChannel, models.DeployProtocolConverter)
				}
			} else {
				stateMessage := RemainingPrefixSec(remainingSeconds) + "waiting for manager to initialise"
				SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
					stateMessage, a.outboundChannel, models.DeployProtocolConverter)
			}
		}
	}
}

// flowsToStop decides which dataflow components to flip to stopped after a failed deploy.
func flowsToStop(flowsWithConfigError DFCType, snapshot *protocolconverter.ProtocolConverterObservedStateSnapshot, activeFlows DFCType) DFCType {
	// A config error explains the failure, so stop only the flows that logged one.
	stopRead := activeFlows.includesRead() && flowsWithConfigError.includesRead()
	stopWrite := activeFlows.includesWrite() && flowsWithConfigError.includesWrite()

	if stopRead || stopWrite {
		return dfcTypeFromPresence(stopRead, stopWrite)
	}

	// No observed state: can't isolate the failure, so stop every active flow.
	if snapshot == nil {
		return activeFlows
	}

	// Otherwise stop the active flows that did not reach a healthy state.
	info := snapshot.ServiceInfo
	if activeFlows.includesRead() && !isDFCHealthy(info.DataflowComponentReadFSMState) {
		stopRead = true
	}

	if activeFlows.includesWrite() && !isDFCHealthy(info.DataflowComponentWriteFSMState) {
		stopWrite = true
	}

	// No active flow looks down, yet deploy failed: stop every active flow.
	if !stopRead && !stopWrite {
		return activeFlows
	}

	return dfcTypeFromPresence(stopRead, stopWrite)
}

// isDFCHealthy reports whether a dataflow component FSM state is healthy.
// Degraded is deliberately excluded: on a failed deploy a degraded flow should
// be stopped, not left running.
func isDFCHealthy(state string) bool {
	return state == dataflowcomponent.OperationalStateActive ||
		state == dataflowcomponent.OperationalStateIdle
}
