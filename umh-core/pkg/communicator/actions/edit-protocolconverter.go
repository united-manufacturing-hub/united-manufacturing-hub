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

// Package actions contains implementations of the Action interface that edit
// protocol converter configurations, particularly for adding dataflow components
// to existing protocol converters.
//
// -----------------------------------------------------------------------------
// BUSINESS CONTEXT
// -----------------------------------------------------------------------------
// An existing Protocol Converter (PC) in UMH starts as a basic connection template.
// The edit action allows adding actual dataflow component configurations (read/write)
// to the protocol converter, effectively making it functional for data processing.
//
// The action follows a pattern similar to deploy-dataflowcomponent but operates
// on an existing protocol converter configuration instead of creating a new one.
// -----------------------------------------------------------------------------

package actions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tiendc/go-deepcopy"
	"go.uber.org/zap"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/nmapserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter/runtime_config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

var errBridgeNotFound = errors.New("not found")

// EditProtocolConverterAction implements the Action interface for editing
// protocol converter configurations, particularly for adding DFC configurations.
type EditProtocolConverterAction struct {
	configManager config.ConfigManager

	fsmLogger deps.FSMLogger
	// Sticky: compareSingleDFCConfig clears it only when a later render succeeds,
	// so a tick that never reaches a render keeps the captured cause.
	lastRenderErr error

	// lastFailedDFCType records which DFC (read/write) produced the most
	// recent render error. It is set alongside lastRenderErr and used to
	// embed the flow name in the prose of user-facing error messages without
	// prefixing the technical detail trail.
	lastFailedDFCType DFCType

	outboundChannel chan *models.UMHMessage
	location        map[int]string

	// Runtime observation for health checks
	systemSnapshotManager *fsm.SnapshotManager

	actionLogger *zap.SugaredLogger

	// readDFCSvcCfg is the built+validated read DFC service config, set in Parse.
	// nil means no read DFC was provided in the request.
	readDFCSvcCfg *dataflowcomponentserviceconfig.DataflowComponentServiceConfig
	// writeDFCInput is the raw template-string form of the write config, persisted to the spec.
	// nil means no write DFC was provided.
	writeDFCInput *dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput

	userEmail      string
	name           string // protocol converter name (optional for updates)
	dfcType        DFCType
	connectionPort string
	connectionIP   string
	readDFCState   string // desired state for the read DFC ("active" or "stopped"; empty = default active)
	writeDFCState  string // desired state for the write DFC ("active" or "stopped"; empty = default active)

	templateVars []models.ProtocolConverterVariable

	// tickInterval overrides the awaitRollout poll interval. Zero means
	// constants.ActionTickerTime; tests inject a shorter interval so the
	// fail-fast specs do not wait on the 1s production ticker.
	tickInterval time.Duration

	// awaitTimeout overrides the awaitRollout overall timeout. Zero means
	// constants.DataflowComponentWaitForActiveTimeout; tests inject a
	// shorter timeout so timeout-path specs do not wait the full 30s.
	awaitTimeout time.Duration

	actionUUID   uuid.UUID
	instanceUUID uuid.UUID

	// Parsed request payload (only populated after Parse)
	protocolConverterUUID uuid.UUID

	// only a scan started after this is evidence for the edited endpoint
	persistedAt time.Time

	// rolloutSentryReported tells Execute to skip the generic rollout_failed
	// Sentry event for this abort. Every awaitRollout abort path fires its own
	// dedicated event; only the render-failure paths (added for ENG-5103) set
	// this flag and suppress the generic event. The pre-existing paths (plain
	// timeout, Benthos config error) keep the generic event on top of their
	// dedicated one for continuity with established alerting.
	rolloutSentryReported bool

	ignoreHealthCheck bool
}

// NewEditProtocolConverterAction returns an un-parsed action instance.
func NewEditProtocolConverterAction(userEmail string, actionUUID uuid.UUID, instanceUUID uuid.UUID, outboundChannel chan *models.UMHMessage, configManager config.ConfigManager, systemSnapshotManager *fsm.SnapshotManager) *EditProtocolConverterAction {
	al := logger.For(logger.ComponentCommunicator)

	return &EditProtocolConverterAction{
		userEmail:             userEmail,
		actionUUID:            actionUUID,
		instanceUUID:          instanceUUID,
		outboundChannel:       outboundChannel,
		configManager:         configManager,
		systemSnapshotManager: systemSnapshotManager,
		actionLogger:          al,
		fsmLogger:             deps.NewFSMLogger(al),
	}
}

// Parse implements the Action interface by extracting the protocol converter UUID and
// dataflow component configuration from the payload.
func (a *EditProtocolConverterAction) Parse(payload interface{}) error {
	a.ignoreHealthCheck = false

	// Parse the payload directly as a complete ProtocolConverter object
	pcPayload, err := ParseActionPayload[models.ProtocolConverter](payload)
	if err != nil {
		return fmt.Errorf("failed to parse protocol converter payload: %w", err)
	}

	// Extract UUID
	if pcPayload.UUID == nil {
		return errors.New("missing required field UUID")
	}

	a.protocolConverterUUID = *pcPayload.UUID
	a.name = pcPayload.Name

	// Resolve user variables first — they are needed to render the Source.Topics template.
	if pcPayload.TemplateInfo != nil {
		a.templateVars = pcPayload.TemplateInfo.Variables
	} else {
		a.templateVars = make([]models.ProtocolConverterVariable, 0)
	}

	// Parse and build each DFC side independently.
	// Both sides follow the same pattern: wire format → built/rendered config → state + flags.
	if pcPayload.ReadDFC != nil {
		svcCfg, err := buildReadDFCServiceConfig(dfcToPayload(pcPayload.ReadDFC), pcPayload.Name)
		if err != nil {
			return fmt.Errorf("failed to build read DFC configuration: %w", err)
		}

		a.readDFCSvcCfg = &svcCfg

		a.readDFCState = pcPayload.ReadDFC.State
		if pcPayload.ReadDFC.IgnoreErrors != nil {
			a.ignoreHealthCheck = *pcPayload.ReadDFC.IgnoreErrors
		}
	}

	if pcPayload.WriteDFCPayload != nil {
		input := pcPayload.WriteDFCPayload.DataflowComponentWriteConfigInput
		a.writeDFCInput = &input
		a.writeDFCState = pcPayload.WriteDFCPayload.State
		// OR-merge: if either DFC requests skipping errors, skip the health-check wait
		// for the entire PC. See deploy-protocolconverter.go for the rationale.
		if pcPayload.WriteDFCPayload.IgnoreErrors != nil {
			a.ignoreHealthCheck = a.ignoreHealthCheck || *pcPayload.WriteDFCPayload.IgnoreErrors
		}
	}

	// Extract location
	if pcPayload.Location != nil {
		a.location = pcPayload.Location
	}

	a.connectionPort = strconv.Itoa(int(pcPayload.Connection.Port))
	a.connectionIP = pcPayload.Connection.IP

	// Determine dfcType by comparing incoming DFC configs against what is
	// currently deployed. Only DFCs that actually differ need redeployment.
	// Must run AFTER connectionPort/IP assigned since deriveDFCType reads them.
	a.dfcType = a.deriveDFCType()

	a.actionLogger.Debugf("Parsed EditProtocolConverter action payload: uuid=%s, name=%s, dfcType=%s, readDFCState=%s, writeDFCState=%s",
		a.protocolConverterUUID, a.name, a.dfcType, a.readDFCState, a.writeDFCState)

	return nil
}

// Validate performs validation of the parsed payload.
func (a *EditProtocolConverterAction) Validate() error {
	// Validate UUID and DFC type
	if a.protocolConverterUUID == uuid.Nil {
		return errors.New("missing or invalid protocol converter UUID")
	}

	if err := config.ValidateComponentName(a.name); err != nil {
		return err
	}

	if a.readDFCState != "" {
		if err := ValidateDataFlowComponentState(a.readDFCState); err != nil {
			return fmt.Errorf("invalid read DFC state: %w", err)
		}
	}

	// Validate write DFC state
	if err := validateWriteDFCConfig(a.writeDFCInput, a.writeDFCState); err != nil {
		return err
	}

	return nil
}

// Execute implements the Action interface by updating the protocol converter configuration
// with the provided dataflow component configuration.
func (a *EditProtocolConverterAction) Execute() (interface{}, map[string]interface{}, error) {
	a.actionLogger.Info("Executing EditProtocolConverter action")

	// Send confirmation that action is starting
	var confirmationMessage string
	if a.dfcType == DFCTypeEmpty {
		confirmationMessage = fmt.Sprintf("Starting edit of bridge %s to update connection and location", a.protocolConverterUUID)
	} else {
		confirmationMessage = fmt.Sprintf("Starting edit of bridge %s to add %s DFC", a.protocolConverterUUID, a.dfcType.String())
	}

	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionConfirmed,
		confirmationMessage, a.outboundChannel, models.EditProtocolConverter)

	// Apply mutations to create new spec
	newSpec, atomicEditUUID, err := a.applyMutation()
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to apply configuration mutation: %v", err)

		errCode := ""
		if errors.Is(err, errBridgeNotFound) {
			errCode = models.ErrBridgeNotFound
		}

		SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, errCode, nil, a.outboundChannel, models.EditProtocolConverter, nil)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", err, "edit_protocol_converter_apply_mutation_failed",
			deps.String("new pcConfig", newSpec.String()))

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	validateCtx, cancelValidate := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancelValidate()

	currentConfig, err := a.configManager.GetConfig(validateCtx, 0)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to read current config: %v", err)
		SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, models.ErrRetryConfigReadFailed, nil, a.outboundChannel, models.EditProtocolConverter, nil)

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	if err := a.editTopicViolation(newSpec, currentConfig); err != nil {
		errorMsg := fmt.Sprintf("Failed to update bridge: %v", err)
		SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, models.ErrValidationFailed, nil, a.outboundChannel, models.EditProtocolConverter, nil)

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	if a.dfcType != DFCTypeEmpty {
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
			fmt.Sprintf("Updating bridge configuration with %s DFC...", a.dfcType.String()),
			a.outboundChannel, models.EditProtocolConverter)
	} else {
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
			"Updating bridge configuration (connection and location only)...",
			a.outboundChannel, models.EditProtocolConverter)
	}

	oldConfig, err := a.persistConfig(atomicEditUUID, newSpec)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to persist configuration changes: %v", err)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, a.outboundChannel, models.EditProtocolConverter)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", err, "edit_protocol_converter_persist_config_failed",
			deps.String("new pcConfig", newSpec.String()),
			deps.String("old pcConfig", oldConfig.String()))

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	// Await rollout and perform health checks
	if a.systemSnapshotManager != nil && !a.ignoreHealthCheck {
		errCode, err := a.awaitRollout(oldConfig, newSpec)
		if err != nil {
			errorMsg := fmt.Sprintf("Failed during rollout: %v", err)
			SendActionReplyV2(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
				errorMsg, errCode, nil, a.outboundChannel, models.EditProtocolConverter, nil)
			// Every awaitRollout abort path fires its own dedicated Sentry
			// event. Only the render-failure paths (added for ENG-5103) set
			// rolloutSentryReported to suppress this generic event; the
			// pre-existing paths (plain timeout, Benthos config error) keep
			// it on top for continuity with established alerting.
			if !a.rolloutSentryReported {
				a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", err, "edit_protocol_converter_rollout_failed",
					deps.String("new pcConfig", newSpec.String()),
					deps.String("old pcConfig", oldConfig.String()))
			}

			return nil, nil, fmt.Errorf("%s", errorMsg)
		}

		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
			"Bridge successfully updated", a.outboundChannel, models.EditProtocolConverter)
	}

	newUUID := dataflowcomponentserviceconfig.GenerateUUIDFromName(a.name)
	response := map[string]any{
		"uuid": newUUID,
	}

	return response, nil, nil
}

// editTopicViolation returns the write topic violation of newSpec within currentConfig
// when the edit is its cause: the edit supplies the write config, or it changes what the
// existing topics are checked against, such as the bridge location, a variable, or the
// state of a stopped write flow. A violation the bridge already had does not block an
// unrelated edit.
func (a *EditProtocolConverterAction) editTopicViolation(newSpec config.ProtocolConverterConfig, currentConfig config.FullConfig) error {
	if a.writeDFCInput != nil {
		return writeTopicViolation(newSpec, currentConfig)
	}

	for _, pc := range currentConfig.ProtocolConverter {
		if dataflowcomponentserviceconfig.GenerateUUIDFromName(pc.Name) == a.protocolConverterUUID {
			return introducedWriteTopicViolation(pc, newSpec, currentConfig, currentConfig)
		}
	}

	return writeTopicViolation(newSpec, currentConfig)
}

// applyMutation analyzes the current configuration and applies the necessary mutations
// to create the new protocol converter specification. It handles child/root relationships,
// variable merging, and DFC configuration updates.
// Returns the new spec, the atomic edit UUID, and any error.
// Read/write DFC configs are read from a.readDFCSvcCfg and a.writeDFCInput respectively.
func (a *EditProtocolConverterAction) applyMutation() (config.ProtocolConverterConfig, uuid.UUID, error) {
	// Get current configuration
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	currentConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		return config.ProtocolConverterConfig{}, uuid.Nil, fmt.Errorf("failed to get current configuration: %w", err)
	}

	// Find the protocol converter in the configuration
	var targetPC config.ProtocolConverterConfig

	found := false

	for _, pc := range currentConfig.ProtocolConverter {
		pcID := dataflowcomponentserviceconfig.GenerateUUIDFromName(pc.Name)
		if pcID == a.protocolConverterUUID {
			targetPC = pc
			found = true

			break
		}
	}

	if !found {
		return config.ProtocolConverterConfig{}, uuid.Nil, fmt.Errorf("bridge with UUID %s %w", a.protocolConverterUUID, errBridgeNotFound)
	}

	// Currently, we cannot reuse templates, so we need to create a new one
	targetPC.ProtocolConverterServiceConfig.TemplateRef = a.name
	targetPC.Name = a.name

	// Determine which instance to modify and which UUID to use for atomic operation.
	// TemplateRef is always set to Name (line above), so stand-alone is the only case.
	var (
		instanceToModify = targetPC
		atomicEditUUID   = a.protocolConverterUUID
	)

	inheritsConnection := a.inheritsHistorianConnection(targetPC.ProtocolConverterServiceConfig.Config.DataflowComponentWriteServiceConfig)

	connectionTemplate := newIPPortConnectionTemplate()
	if inheritsConnection {
		connectionTemplate = historianConnectionTemplate()
	}

	instanceToModify.ProtocolConverterServiceConfig.Variables.User = a.mergeUserVariables(
		targetPC.ProtocolConverterServiceConfig.Variables.User,
		inheritsConnection,
	)

	// Apply read DFC config if provided.
	if a.readDFCSvcCfg != nil {
		instanceToModify.ProtocolConverterServiceConfig.Config.DataflowComponentReadServiceConfig = *a.readDFCSvcCfg
	}

	// Apply write DFC config when the Destination field was explicitly included in the payload
	// (non-nil, even if empty). A nil Destination means a state-only change; the existing
	// config is preserved. An explicitly empty Destination ({}) clears the write DFC output.
	if a.writeDFCInput != nil {
		instanceToModify.ProtocolConverterServiceConfig.Config.DataflowComponentWriteServiceConfig = *a.writeDFCInput
	}

	instanceToModify.ProtocolConverterServiceConfig.Config.ConnectionServiceConfig = connectionTemplate

	instanceToModify.ProtocolConverterServiceConfig.Location = convertIntMapToStringMap(a.location)

	// Only update the per-DFC desired states if the user provided new values.
	if a.readDFCState != "" {
		instanceToModify.ProtocolConverterServiceConfig.ReadDFCDesiredState = a.readDFCState
	}

	if a.writeDFCState != "" {
		instanceToModify.ProtocolConverterServiceConfig.WriteDFCDesiredState = a.writeDFCState
	}

	// The PC is always active so that the connection monitor stays alive.
	// Individual DFC states are tracked separately; the bridge (and its
	// connection monitor) is only torn down when the bridge itself is removed.
	instanceToModify.DesiredFSMState = protocolconverter.OperationalStateActive

	return instanceToModify, atomicEditUUID, nil
}

// persistConfig performs the atomic configuration update operation.
// Returns the old configuration for potential rollback operations.
func (a *EditProtocolConverterAction) persistConfig(atomicEditUUID uuid.UUID, newSpec config.ProtocolConverterConfig) (config.ProtocolConverterConfig, error) {
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	oldConfig, err := a.configManager.AtomicEditProtocolConverter(ctx, atomicEditUUID, newSpec)
	if err != nil {
		return config.ProtocolConverterConfig{}, fmt.Errorf("failed to update protocol converter: %w", err)
	}

	a.persistedAt = time.Now()

	// deep copy the old config therefore setup a full config
	// this may seem hacky but like that we can reuse the Clone() function
	// and we do not need to implement a custom Clone() function for the ProtocolConverterConfig
	fullConfig := config.FullConfig{
		ProtocolConverter: []config.ProtocolConverterConfig{oldConfig},
	}

	copiedConfig := fullConfig.Clone()
	oldConfig = copiedConfig.ProtocolConverter[0]
	// remove the location and location_path from the user variables
	// Check if User map exists before trying to delete from it
	if oldConfig.ProtocolConverterServiceConfig.Variables.User != nil {
		delete(oldConfig.ProtocolConverterServiceConfig.Variables.User, "location")
		delete(oldConfig.ProtocolConverterServiceConfig.Variables.User, "location_path")
	}

	return oldConfig, nil
}

// awaitRollout waits until checkRollout reports that the edit has rolled out on
// the bridge, and rolls the edit back when the timeout hits or checkRollout
// finds a failure that waiting cannot fix.
//
// Unlike deploy operations, this method does not remove the component on timeout since it's an edit operation.
// The error code is sent to the frontend to allow it to determine if the action can be retried or not.
// The error message is sent to the frontend to allow the user to see the error message.
func (a *EditProtocolConverterAction) awaitRollout(
	rollbackConfig config.ProtocolConverterConfig,
	rolloutConfig config.ProtocolConverterConfig,
) (string, error) {
	sendProgress := func(message string) {
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
			message, a.outboundChannel, models.EditProtocolConverter)
	}

	sendProgress(fmt.Sprintf("Waiting for bridge %s to be %s...", a.name, protocolconverter.OperationalStateActive))

	tickInterval := a.tickInterval
	if tickInterval == 0 {
		tickInterval = constants.ActionTickerTime
	}

	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	timeoutInterval := a.awaitTimeout
	if timeoutInterval == 0 {
		timeoutInterval = constants.DataflowComponentWaitForActiveTimeout
	}

	timeout := time.After(timeoutInterval)
	startTime := time.Now()
	timeoutDuration := timeoutInterval

	var (
		lastReadLogs  []s6.LogEntry
		lastWriteLogs []s6.LogEntry
		renderFails   renderFailStreak
		lastProgress  string
	)

	// An edit that names an IP or changes the stored port waits for a scan of
	// the endpoint it persisted. Any other edit is exempt, so a bridge whose
	// target is unreachable stays editable, including the edit that stops its
	// flows (ENG-5858).
	oldPort := rollbackConfig.ProtocolConverterServiceConfig.Variables.User["PORT"]
	newPort := rolloutConfig.ProtocolConverterServiceConfig.Variables.User["PORT"]
	checkConnection := a.connectionIP != "" || fmt.Sprint(oldPort) != fmt.Sprint(newPort)

	for {
		elapsed := time.Since(startTime)
		remaining := timeoutDuration - elapsed
		remainingSeconds := int(remaining.Seconds())

		select {
		case <-timeout:
			return a.rollBackOnTimeout(rollbackConfig, lastProgress)

		case <-ticker.C:
			// Get a deep copy of the system snapshot to prevent race conditions
			systemSnapshot := a.systemSnapshotManager.GetDeepCopySnapshot()

			protocolConverterManager, exists := systemSnapshot.Managers[constants.ProtocolConverterManagerName]
			if !exists {
				sendProgress(RemainingPrefixSec(remainingSeconds) + "waiting for bridge manager to initialise")

				continue
			}

			found := false

			for _, instance := range protocolConverterManager.GetInstances() {
				if instance.ID != a.name {
					continue
				}

				pcSnapshot, ok := instance.LastObservedState.(*protocolconverter.ProtocolConverterObservedStateSnapshot)
				if !ok {
					sendProgress(RemainingPrefixSec(remainingSeconds) + "waiting for state info of bridge instance")

					continue
				}

				found = true

				check := a.checkRollout(rolloutConfig, checkConnection, instance.CurrentState, pcSnapshot, startTime, &renderFails)
				lastProgress = check.progress

				if check.isRolledOut {
					if check.progress != "" {
						sendProgress(RemainingPrefixSec(remainingSeconds) + check.progress)
					}

					return "", nil
				}

				lastReadLogs = SendLimitedLogs(check.readLogs, lastReadLogs, a.instanceUUID, a.userEmail, a.actionUUID, a.outboundChannel, models.EditProtocolConverter, remainingSeconds)
				lastWriteLogs = SendLimitedLogs(check.writeLogs, lastWriteLogs, a.instanceUUID, a.userEmail, a.actionUUID, a.outboundChannel, models.EditProtocolConverter, remainingSeconds)

				if check.persistentRenderErr != nil {
					return a.rollBackOnRenderFailure(rollbackConfig, check.persistentRenderErr)
				}

				if check.flowConfigError != nil {
					return a.rollBackOnFlowConfigError(rollbackConfig, *check.flowConfigError)
				}

				sendProgress(RemainingPrefixSec(remainingSeconds) + check.progress)
			}

			if !found {
				sendProgress(RemainingPrefixSec(remainingSeconds) + "waiting for bridge to appear in the system")
			}
		}
	}
}

// maxIdenticalRenderFails is how many ticks in a row the flow config may fail
// to render with the same error before the edit is rolled back. A deterministic
// render error repeats identically every tick, so waiting for the timeout
// cannot fix it (ENG-5103).
const maxIdenticalRenderFails = 3

// rolloutCheck is what checkRollout found on one tick.
type rolloutCheck struct {
	isRolledOut bool
	// progress is the reply for this tick: what the edit waits for, or, once
	// rolled out, an optional confirmation. The timeout message names the last
	// one.
	progress string
	// readLogs and writeLogs are the edited flows' logs, read while the flow
	// config is applied but the bridge is not healthy yet, to show the user.
	readLogs  []s6.LogEntry
	writeLogs []s6.LogEntry
	// persistentRenderErr and flowConfigError are failures that waiting cannot
	// fix: the edit is rolled back.
	persistentRenderErr error
	flowConfigError     *flowConfigError
}

// checkRollout reports whether the edit has rolled out on a bridge in state
// pcState with the observed pcSnapshot. The edit has rolled out once these
// checks pass, in this order:
//
//  1. If checkConnection is set, a scan after the edit reached the endpoint
//     the edit persisted.
//  2. A connection-only edit (DFCTypeEmpty) needs nothing more than a running bridge.
//  3. The edited flows run the flow config the edit persisted.
//  4. The bridge is active or idle, or the edit is a read-flow edit on a bridge
//     that only its write flow keeps degraded.
//
// While the bridge is not healthy yet, an edited flow that logs a config error
// fails the edit.
func (a *EditProtocolConverterAction) checkRollout(
	rolloutConfig config.ProtocolConverterConfig,
	checkConnection bool,
	pcState string,
	pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot,
	startTime time.Time,
	renderFails *renderFailStreak,
) rolloutCheck {
	// Runs before the flow config check, so a bridge whose target was never
	// dialed is reported as a connection problem rather than a dataflow
	// component one.
	if checkConnection {
		if reason := a.connectionCheckWait(rolloutConfig, pcSnapshot); reason != "" {
			return rolloutCheck{progress: reason}
		}
	}

	if a.dfcType == DFCTypeEmpty {
		// starting_failed_dfc_missing counts: a bridge may have no flows yet.
		if slices.Contains([]string{
			protocolconverter.OperationalStateActive,
			protocolconverter.OperationalStateIdle,
			protocolconverter.OperationalStateStartingFailedDFCMissing,
		}, pcState) {
			return rolloutCheck{isRolledOut: true}
		}

		return rolloutCheck{progress: fmt.Sprintf("waiting for state to become %s (current: %s)", protocolconverter.OperationalStateActive, pcState)}
	}

	flowConfigApplied, renderErr := a.compareProtocolConverterDFCConfig(pcSnapshot)
	if renderFails.record(renderErr) >= maxIdenticalRenderFails {
		return rolloutCheck{persistentRenderErr: renderErr}
	}

	if !flowConfigApplied {
		// The FSM status reason can stay empty for many ticks, so the first
		// line of a render error names the cause right away. The full error
		// follows once, in the message that ends the edit.
		notYetMsg := fmt.Sprintf(
			"%s not yet applied. State: %s, Status reason: %s",
			a.dfcType.flowName(),
			pcState,
			pcSnapshot.ServiceInfo.StatusReason,
		)

		if renderErr != nil {
			firstLine, _, _ := strings.Cut(renderErrUserDetail(renderErr), "\n")
			notYetMsg += "; Render failed: " + firstLine
		}

		return rolloutCheck{progress: notYetMsg}
	}

	bridgeHealthy := slices.Contains([]string{
		protocolconverter.OperationalStateActive,
		protocolconverter.OperationalStateIdle,
	}, pcState)

	if bridgeHealthy || readEditOnBridgeDegradedByWriteFlow(a.dfcType, a.readDFCState, pcState, pcSnapshot) {
		return rolloutCheck{
			isRolledOut: true,
			progress: fmt.Sprintf(
				"bridge successfully activated with state '%s', %s DFC configuration verified",
				pcState,
				a.dfcType.String(),
			),
		}
	}

	check := rolloutCheck{progress: "current state: " + pcState}
	if pcSnapshot.ServiceInfo.StatusReason != "" {
		check.progress = pcSnapshot.ServiceInfo.StatusReason
	}

	check.readLogs, check.writeLogs = editedFlowLogs(a.dfcType, pcSnapshot)
	if configError, found := findFlowConfigError(check.readLogs, check.writeLogs, startTime); found {
		check.flowConfigError = &configError
	}

	return check
}

// renderFailStreak counts the consecutive flow config comparisons that failed
// to render with the same error. Any comparison without a render failure,
// including one that skips the render because Benthos is stopped or
// restarting, resets it. Ticks that skip the comparison entirely (manager
// missing, instance missing, or no observed state) leave it untouched, so
// identical failures spanning such gaps still count as consecutive.
type renderFailStreak struct {
	lastErrMsg string
	count      int
}

// record adds the render error of one comparison, nil when it rendered, and
// returns the length of the streak.
func (s *renderFailStreak) record(renderErr error) int {
	switch {
	case renderErr == nil:
		*s = renderFailStreak{}
	case renderErr.Error() == s.lastErrMsg:
		s.count++
	default:
		*s = renderFailStreak{lastErrMsg: renderErr.Error(), count: 1}
	}

	return s.count
}

// rollBackOnTimeout rolls the edit back because it did not roll out in time.
func (a *EditProtocolConverterAction) rollBackOnTimeout(rollbackConfig config.ProtocolConverterConfig, lastProgress string) (string, error) {
	rollbackErr := a.rollbackEdit(rollbackConfig)
	if rollbackErr != nil {
		a.actionLogger.Errorf("Failed to rollback to previous configuration: %v", rollbackErr)
		stateMessage := fmt.Sprintf("Bridge '%s' edit timeout reached. It did not become %s in time. Rolling back to previous configuration failed: %v", a.name, protocolconverter.OperationalStateActive, rollbackErr)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", rollbackErr, "edit_protocol_converter_rollback_failed",
			deps.String("rollbackConfig", rollbackConfig.String()))

		return models.ErrRetryRollbackTimeout, fmt.Errorf("%s", stateMessage)
	}

	stateMessage := fmt.Sprintf("Bridge '%s' edit timeout reached. It did not become %s in time. Rolled back to previous configuration", a.name, protocolconverter.OperationalStateActive)
	// Only the first line: a status reason can carry a rendered config snippet,
	// and the root cause below already names a render error in full.
	if lastCheck, _, _ := strings.Cut(lastProgress, "\n"); lastCheck != "" {
		stateMessage += fmt.Sprintf(" (last check: %s)", lastCheck)
	}

	if a.lastRenderErr != nil {
		stateMessage += fmt.Sprintf(" (root cause: %v)", a.lastRenderErr)
	}

	a.fsmLogger.SentryWarn(deps.FeatureDisableReadFlows, "", "edit_protocol_converter_rollback_on_timeout",
		deps.String("rollbackConfig", rollbackConfig.String()),
		deps.String("desiredPCState", protocolconverter.OperationalStateActive),
	)

	return models.ErrRetryRollbackTimeout, fmt.Errorf("%s", stateMessage)
}

// rollBackOnRenderFailure rolls the edit back because its flow config failed
// to render the same way on maxIdenticalRenderFails ticks in a row.
func (a *EditProtocolConverterAction) rollBackOnRenderFailure(rollbackConfig config.ProtocolConverterConfig, renderErr error) (string, error) {
	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		Label("edit", a.name)+"persistent render failure detected. Rolling back...",
		a.outboundChannel, models.EditProtocolConverter)

	// Both outcomes fire a dedicated Sentry event, so Execute skips its generic one.
	a.rolloutSentryReported = true
	flowName := a.lastFailedDFCType.flowName()
	detail := renderErrUserDetail(renderErr)
	sentryFields := []deps.Field{
		deps.String("protocolConverter", a.name),
		deps.String("protocolConverterUUID", a.protocolConverterUUID.String()),
		deps.String("renderErr", renderErr.Error()),
	}

	rollbackErr := a.rollbackEdit(rollbackConfig)
	if rollbackErr != nil {
		a.actionLogger.Errorf("failed to roll back protocol converter %s: %v", a.name, rollbackErr)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", rollbackErr, "edit_protocol_converter_render_failure_rollback_failed", sentryFields...)

		return models.ErrRetryRollbackTimeout, fmt.Errorf(
			"bridge '%s' couldn't be updated and the automatic rollback also failed, so it may need manual recovery. The new %s isn't valid YAML. Fix the highlighted line and try again.\n\n%s",
			a.name, flowName, detail,
		)
	}

	a.fsmLogger.SentryWarn(deps.FeatureDisableReadFlows, "", "edit_protocol_converter_render_failure_rolled_back", sentryFields...)

	return models.ErrConfigFileInvalid, fmt.Errorf(
		"bridge '%s' was restored to its previous working configuration because the new %s isn't valid YAML. Fix the highlighted line and try again.\n\n%s",
		a.name, flowName, detail,
	)
}

// rollBackOnFlowConfigError rolls the edit back because an edited flow logged
// a config error.
func (a *EditProtocolConverterAction) rollBackOnFlowConfigError(rollbackConfig config.ProtocolConverterConfig, configError flowConfigError) (string, error) {
	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		Label("edit", a.name)+"configuration error detected. Rolling back...",
		a.outboundChannel, models.EditProtocolConverter)

	a.actionLogger.Infof("rolling back to previous configuration with user variables: %v", rollbackConfig.ProtocolConverterServiceConfig.Variables.User)

	err := a.rollbackEdit(rollbackConfig)
	if err != nil {
		a.actionLogger.Errorf("failed to roll back protocol converter %s: %v", a.name, err)
		a.fsmLogger.SentryError(deps.FeatureDisableReadFlows, "", err, "edit_protocol_converter_config_error_rollback_failed",
			deps.String("rollbackConfig", rollbackConfig.String()))

		return models.ErrConfigFileInvalid, fmt.Errorf("bridge '%s' has an invalid configuration (%s) but could not be rolled back: %w. Please check your logs and consider manually restoring the previous configuration", a.name, configError.message, err)
	}

	a.fsmLogger.SentryWarn(deps.FeatureDisableReadFlows, "", "edit_protocol_converter_config_error_rolled_back",
		deps.String("rollbackConfig", rollbackConfig.String()))

	return models.ErrConfigFileInvalid, fmt.Errorf("bridge '%s' was rolled back to its previous configuration because of a configuration error: %s", a.name, configError.message)
}

// editedFlowLogs returns the benthos logs of the flows a read, write or both edit
// changes, and nil for the other flow, so its errors cannot fail the edit.
func editedFlowLogs(dfcType DFCType, snapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) ([]s6.LogEntry, []s6.LogEntry) {
	var readLogs, writeLogs []s6.LogEntry
	if dfcType.includesRead() {
		readLogs = flowBenthosLogs(snapshot.ServiceInfo.DataflowComponentReadObservedState)
	}

	if dfcType.includesWrite() {
		writeLogs = flowBenthosLogs(snapshot.ServiceInfo.DataflowComponentWriteObservedState)
	}

	return readLogs, writeLogs
}

// readEditOnBridgeDegradedByWriteFlow reports whether a read-flow edit has rolled out
// on a bridge that only its write flow keeps degraded, for example a write flow that
// runs through BYPASS_WRITE_FLOW_VALIDATION. A read flow the edit stops counts as
// rolled out: the flow config check has already seen it stop. An edit that changes
// the write flow still needs the whole bridge healthy, so on such a bridge it needs
// Save Anyway.
func readEditOnBridgeDegradedByWriteFlow(dfcType DFCType, readDFCState string, pcState string, snapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) bool {
	readFlowSettled := isDFCHealthy(snapshot.ServiceInfo.DataflowComponentReadFSMState) ||
		readDFCState == protocolconverterserviceconfig.DFCDesiredStateStopped

	return dfcType == DFCTypeRead &&
		pcState == protocolconverter.OperationalStateDegradedDFC &&
		readFlowSettled
}

// rollbackEdit restores the pre-edit configuration via the same
// AtomicEditProtocolConverter call that persisted the edit. Every awaitRollout
// abort path shares it so a change to the rollback semantics lands in one
// place; the error codes and Sentry events stay at the call sites because
// they intentionally differ per abort reason.
func (a *EditProtocolConverterAction) rollbackEdit(pcConfig config.ProtocolConverterConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	_, err := a.configManager.AtomicEditProtocolConverter(ctx, dataflowcomponentserviceconfig.GenerateUUIDFromName(a.name), pcConfig)

	return err
}

// compareProtocolConverterDFCConfig compares the desired DFC configuration with the observed
// DFC configuration in the protocol converter snapshot.
// It returns whether the configurations match and, when the mismatch was caused
// by a render failure, the render error.
func (a *EditProtocolConverterAction) compareProtocolConverterDFCConfig(pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) (bool, error) {
	if pcSnapshot == nil {
		return false, nil
	}

	switch a.dfcType {
	case DFCTypeEmpty:
		return true, nil
	case DFCTypeRead:
		return a.compareSingleDFCConfig(pcSnapshot, DFCTypeRead)
	case DFCTypeWrite:
		return a.compareSingleDFCConfig(pcSnapshot, DFCTypeWrite)
	case DFCTypeBoth:
		readMatched, readRenderErr := a.compareSingleDFCConfig(pcSnapshot, DFCTypeRead)
		if !readMatched {
			return false, readRenderErr
		}

		return a.compareSingleDFCConfig(pcSnapshot, DFCTypeWrite)
	default:
		return false, nil
	}
}

// compareSingleDFCConfig compares a single DFC (read or write) against its observed state.
// It returns whether the configurations match and, when the mismatch was caused
// by a render failure, the render error.
func (a *EditProtocolConverterAction) compareSingleDFCConfig(pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot, dfcType DFCType) (bool, error) {
	var (
		desiredState      string
		observedFSMState  string
		observedDFCConfig dataflowcomponentserviceconfig.DataflowComponentServiceConfig
		hasObservedConfig bool // true when the observed Benthos config is populated
		excludeInput      bool // true for write DFC (input is auto-generated)
	)

	switch dfcType {
	case DFCTypeRead:
		desiredState = a.readDFCState
		observedFSMState = pcSnapshot.ServiceInfo.DataflowComponentReadFSMState
		obs := pcSnapshot.ServiceInfo.DataflowComponentReadObservedState.ServiceInfo.BenthosObservedState.ObservedBenthosServiceConfig
		hasObservedConfig = obs.Input != nil
		observedDFCConfig = observedBenthosToServiceConfig(obs)
	case DFCTypeWrite:
		desiredState = a.writeDFCState
		observedFSMState = pcSnapshot.ServiceInfo.DataflowComponentWriteFSMState
		obs := pcSnapshot.ServiceInfo.DataflowComponentWriteObservedState.ServiceInfo.BenthosObservedState.ObservedBenthosServiceConfig
		hasObservedConfig = obs.Output != nil
		observedDFCConfig = observedBenthosToServiceConfig(obs)
		excludeInput = true
	default:
		return false, nil
	}

	// When DFC is being stopped, check FSM state instead of Benthos config.
	if desiredState == protocolconverter.OperationalStateStopped {
		return observedFSMState == protocolconverter.OperationalStateStopped, nil
	}

	// While Benthos is stopped or restarting the observed config is not
	// populated yet. Skip the render entirely: rendering against the
	// not-yet-populated observed state fails for reasons unrelated to the
	// edit and must not count toward the fail-fast streak or overwrite
	// lastRenderErr.
	if !hasObservedConfig {
		return false, nil
	}

	renderedDesiredConfig, err := a.renderDesiredDFCConfig(pcSnapshot, dfcType)
	if err != nil {
		a.actionLogger.Errorf("failed to render desired %s DFC config: %v", dfcType, err)
		a.lastRenderErr = err
		a.lastFailedDFCType = dfcType

		return false, err
	}

	// The render succeeded: clear the sticky root cause so a stale render
	// error cannot leak into a later timeout message.
	a.lastRenderErr = nil

	// Exclude the auto-generated field (output for read, input for write) from comparison.
	if excludeInput {
		observedDFCConfig.BenthosConfig.Input = nil
		renderedDesiredConfig.BenthosConfig.Input = nil
	} else {
		observedDFCConfig.BenthosConfig.Output = nil
		renderedDesiredConfig.BenthosConfig.Output = nil
	}

	a.actionLogger.Debugf("observed %s DFC config: %+v", dfcType, observedDFCConfig)
	a.actionLogger.Debugf("rendered desired %s DFC config: %+v", dfcType, renderedDesiredConfig)

	return dataflowcomponentserviceconfig.NewComparator().ConfigsEqual(observedDFCConfig, renderedDesiredConfig), nil
}

// inheritsHistorianConnection reports whether the edit's resulting write DFC writes to the
// historian. The desired write DFC is the payload's when the edit carries one (writeDFCInput),
// otherwise existingWrite (the currently stored config), so a state- or read-only edit
// preserves a historian bridge's inherited connection.
func (a *EditProtocolConverterAction) inheritsHistorianConnection(existingWrite dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput) bool {
	if a.writeDFCInput != nil {
		return writesToHistorian(*a.writeDFCInput)
	}

	return writesToHistorian(existingWrite)
}

// mergeUserVariables produces the authoritative variable map for an edit, starting
// from base (the caller-supplied existing User map), overlaying the edit's
// templateVars, deleting the location/location_path keys, and finally overlaying
// connectionIP as "IP" and connectionPort as "PORT" when those fields are
// non-empty (and PORT is not "0"). The delete strips agent-injected copies (and
// any templateVar-supplied copies) so they are not persisted to config.yaml; on
// the verify path BuildRuntimeConfig overwrites these keys after the merge
// regardless.
//
// Both applyMutation (persist path) and renderDesiredDFCConfig (verify path) call
// this helper so their variable scopes cannot drift.  base is never modified;
// the returned map is always a fresh allocation.
//
// inheritsConnection is true for a bridge whose connection is resolved from the shared
// historian section: its connection template does not reference {{ .IP }}/{{ .PORT }}, so
// those variables are neither set nor kept (stripping any left by an older deploy).
func (a *EditProtocolConverterAction) mergeUserVariables(base map[string]any, inheritsConnection bool) map[string]any {
	merged := make(map[string]any)

	if base != nil {
		maps.Copy(merged, base)
	}

	for _, variable := range a.templateVars {
		merged[variable.Label] = variable.Value
	}

	// BuildRuntimeConfig always injects location and location_path into the
	// template scope; strip them here so they do not end up persisted in
	// config.yaml.
	delete(merged, "location")
	delete(merged, "location_path")

	if inheritsConnection {
		delete(merged, "IP")
		delete(merged, "PORT")

		return merged
	}

	// Only overwrite when non-empty: an edit that omits connection details
	// preserves the existing values rather than blanking them out.
	if a.connectionIP != "" {
		merged["IP"] = a.connectionIP
	}

	if a.connectionPort != "" && a.connectionPort != "0" {
		merged["PORT"] = a.connectionPort
	}

	return merged
}

// formatEndpoint renders a target and port as target:port, the form the
// connection check compares and the reply messages carry.
func formatEndpoint(target string, port uint16) string {
	return target + ":" + strconv.FormatUint(uint64(port), 10)
}

// connectionCheckWait reports what the connection check is still waiting for,
// or "" when the check reached the endpoint this edit persisted.
//
// The endpoint is rendered from the persisted spec, never taken from the action
// payload: get-protocolconverter hands back the raw connection template when
// the spec carries no IP/PORT variables, so a payload can name an unresolved
// target on port 0 that no check will ever report.
func (a *EditProtocolConverterAction) connectionCheckWait(
	pcConfig config.ProtocolConverterConfig,
	pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot,
) string {
	resolved, renderErr := a.resolvedConnectionEndpoint(pcConfig.ProtocolConverterServiceConfig)
	if renderErr != nil {
		a.lastRenderErr = renderErr

		return "reading the bridge's connection details"
	}

	wantEndpoint := formatEndpoint(resolved.Target, resolved.Port)

	lastScan := pcSnapshot.ServiceInfo.ConnectionObservedState.ServiceInfo.NmapObservedState.ServiceInfo.NmapStatus.LastScan
	if lastScan == nil || !lastScan.Timestamp.After(a.persistedAt) {
		return "checking " + wantEndpoint
	}

	// Compare the endpoint the scan itself recorded: together with the
	// timestamp check above, it proves a scan after the edit dialed the new
	// endpoint. Comparing the port alone would accept a move to a different
	// host on the same port.
	if formatEndpoint(lastScan.Target, lastScan.PortResult.Port) != wantEndpoint {
		return "checking " + wantEndpoint
	}

	if lastScan.PortResult.State != string(fsmv2nmap.PortStateOpen) {
		return "cannot reach " + wantEndpoint + " (port " + lastScan.PortResult.State + ")"
	}

	return ""
}

// resolvedConnectionEndpoint renders the just-persisted spec's connection
// template and returns the endpoint the scan is expected to dial.
//
// It renders with the same inputs the agent uses, so the endpoint returned here
// is the one the control loop will make the scanner dial.
func (a *EditProtocolConverterAction) resolvedConnectionEndpoint(newSpec protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec) (nmapserviceconfig.NmapServiceConfig, error) {
	systemSnapshot := a.systemSnapshotManager.GetDeepCopySnapshot()
	agentLocation := convertIntMapToStringMap(systemSnapshot.CurrentConfig.Agent.Location)

	// The stored system snapshot does not carry the top-level historian section,
	// so read it straight from the config manager (see renderDesiredDFCConfig).
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	currentConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		return nmapserviceconfig.NmapServiceConfig{}, fmt.Errorf("failed to read current config for historian variables: %w", err)
	}

	runtimeConfig, err := runtime_config.BuildRuntimeConfig(
		newSpec,
		agentLocation,
		nil, // TODO(ENG-5855): add global vars
		currentConfig.Historian,
		currentConfig.DataContracts,
		currentConfig.Agent.BypassWriteFlowValidation,
		runtime_config.BridgedByPlaceholder,
		a.name,
	)

	// A failure confined to the write flow still yields a rendered connection, which is
	// all this needs.
	var writeFlowErr *runtime_config.WriteFlowConfigError
	if errors.As(err, &writeFlowErr) {
		err = nil
	}

	if err != nil {
		return nmapserviceconfig.NmapServiceConfig{}, fmt.Errorf("failed to build runtime config: %w", err)
	}

	return runtimeConfig.ConnectionServiceConfig.NmapServiceConfig, nil
}

// renderDesiredDFCConfig renders the template variables in the desired DFC config
// using the actual runtime values from the protocol converter observed state.
// dfcTypeToReturn specifies which side (read or write) to return after rendering.
func (a *EditProtocolConverterAction) renderDesiredDFCConfig(pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot, dfcTypeToReturn DFCType) (dataflowcomponentserviceconfig.DataflowComponentServiceConfig, error) {
	if dfcTypeToReturn != DFCTypeRead && dfcTypeToReturn != DFCTypeWrite {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("invalid DFC type for rendering: %s", dfcTypeToReturn.String())
	}

	// Get the observed spec config
	specConfig := pcSnapshot.ObservedProtocolConverterSpecConfig

	// Create a deep copy to avoid mutating the original observed state
	var modifiedSpec protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec

	err := deepcopy.Copy(&modifiedSpec, &specConfig)
	if err != nil {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("failed to deep copy spec config: %w", err)
	}

	// Apply whichever desired DFC configs are set, so the runtime render sees the full picture.
	if a.readDFCSvcCfg != nil {
		modifiedSpec.Config.DataflowComponentReadServiceConfig = *a.readDFCSvcCfg
	}

	if a.writeDFCInput != nil && a.writeDFCInput.HasOutput() {
		modifiedSpec.Config.DataflowComponentWriteServiceConfig = *a.writeDFCInput
	}

	// Render with the same variable merge that applyMutation persists:
	// mergeUserVariables overlays templateVars, strips agent-injected location
	// keys, and overlays connectionIP/PORT.  The observed spec lags the
	// persisted edit by one or more control-loop cycles (multiple seconds under
	// CPU pressure), so an edit that introduces a new variable — or changes only
	// the connection IP — referenced by its DFC would fail this verification
	// render with a missingkey error on every tick until the snapshot catches up,
	// and the fail-fast abort would roll back a valid edit.  Variables the edit
	// does not carry keep their observed values.
	modifiedSpec.Variables.User = a.mergeUserVariables(
		modifiedSpec.Variables.User,
		a.inheritsHistorianConnection(specConfig.Config.DataflowComponentWriteServiceConfig),
	)

	systemSnapshot := a.systemSnapshotManager.GetDeepCopySnapshot()

	agentLocation := convertIntMapToStringMap(systemSnapshot.CurrentConfig.Agent.Location)

	// The stored system snapshot does not carry the top-level historian section,
	// so read it straight from the config manager. A read failure is propagated
	// rather than swallowed: leaving historian nil would make a template that
	// references {{ .historian.* }} fail this verify render with a misleading
	// missingkey error, masking the real read failure and rolling back an
	// otherwise valid edit. Propagating surfaces the true cause to the user.
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	currentConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("failed to read current config for historian variables: %w", err)
	}

	pcName := a.name

	runtimeConfig, err := runtime_config.BuildRuntimeConfig(
		modifiedSpec,
		agentLocation,
		nil, // TODO(ENG-5855): add global vars
		currentConfig.Historian,
		currentConfig.DataContracts,
		currentConfig.Agent.BypassWriteFlowValidation,
		runtime_config.BridgedByPlaceholder,
		pcName,
	)
	// A failure confined to the write flow still yields a usable read flow, so a read-side
	// verification must not fail because of it. The write side fails only if the write
	// flow is blank: with BYPASS_WRITE_FLOW_VALIDATION it is rendered as well.
	var writeFlowErr *runtime_config.WriteFlowConfigError
	if errors.As(err, &writeFlowErr) {
		readSideOnly := dfcTypeToReturn == DFCTypeRead
		if readSideOnly || writeFlowErr.Bypassed {
			err = nil
		}
	}

	if err != nil {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("failed to build runtime config: %w", err)
	}

	switch dfcTypeToReturn {
	case DFCTypeRead:
		return runtimeConfig.DataflowComponentReadServiceConfig, nil
	case DFCTypeWrite:
		return runtimeConfig.DataflowComponentWriteServiceConfig, nil
	default:
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("invalid DFC type: %s", dfcTypeToReturn.String())
	}
}

// deriveDFCType compares the incoming DFC payloads against the currently
// deployed config and returns a DFCType that only includes the sides that
// actually differ. If no config is deployed yet (first edit) or the config
// cannot be read, it falls back to payload presence.
func (a *EditProtocolConverterAction) deriveDFCType() DFCType {
	hasRead := a.readDFCSvcCfg != nil
	hasWrite := a.writeDFCInput != nil

	if !hasRead && !hasWrite {
		return DFCTypeEmpty
	}

	// Try to fetch the current config for diff comparison.
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	currentConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		a.actionLogger.Debugf("Cannot read current config for diff, falling back to payload presence: %v", err)

		return dfcTypeFromPresence(hasRead, hasWrite)
	}

	// Find the protocol converter in the current config.
	var currentPC *config.ProtocolConverterConfig

	for i, pc := range currentConfig.ProtocolConverter {
		if dataflowcomponentserviceconfig.GenerateUUIDFromName(pc.Name) == a.protocolConverterUUID {
			currentPC = &currentConfig.ProtocolConverter[i]

			break
		}
	}

	if currentPC == nil {
		a.actionLogger.Debugf("Protocol converter %s not found in current config, falling back to payload presence", a.protocolConverterUUID)

		return dfcTypeFromPresence(hasRead, hasWrite)
	}

	// Any variable change (IP, PORT, or custom vars like baudRate) forces redeploy of every
	// DFC in the payload and every deployed DFC that is not stopped, because template
	// rendering uses all variables. Keys absent in the deployed
	// config are skipped — treating nil as changed would cause spurious redeploys on PCs
	// created before a variable was standard (fmt.Sprint(nil) → "<nil>" ≠ any real value).
	deployedVars := currentPC.ProtocolConverterServiceConfig.Variables.User

	incomingVars := make(map[string]any, len(a.templateVars)+2)
	for _, v := range a.templateVars {
		incomingVars[v.Label] = v.Value
	}

	if !a.inheritsHistorianConnection(currentPC.ProtocolConverterServiceConfig.Config.DataflowComponentWriteServiceConfig) {
		if a.connectionIP != "" {
			incomingVars["IP"] = a.connectionIP
		}

		if a.connectionPort != "" && a.connectionPort != "0" {
			incomingVars["PORT"] = a.connectionPort
		}
	}

	connectionChanged := false

	for k, incomingVal := range incomingVars {
		if deployedVal, ok := deployedVars[k]; ok {
			if fmt.Sprint(deployedVal) != fmt.Sprint(incomingVal) {
				a.actionLogger.Debugf("Variable %q changed (%v → %v), all present DFCs need redeploy", k, deployedVal, incomingVal)

				connectionChanged = true

				break
			}
		}
	}

	if connectionChanged {
		deployed := currentPC.ProtocolConverterServiceConfig
		readRuns := len(deployed.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input) > 0 &&
			deployed.ReadDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped
		writeRuns := deployed.Config.DataflowComponentWriteServiceConfig.HasOutput() &&
			deployed.WriteDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped

		return dfcTypeFromPresence(hasRead || readRuns, hasWrite || writeRuns)
	}

	// Check if read or write payload is different from the deployed config.
	readChanged := hasRead && a.readDFCSvcCfgDiffers(*a.readDFCSvcCfg, a.readDFCState,
		currentPC.ProtocolConverterServiceConfig.Config.DataflowComponentReadServiceConfig,
		currentPC.ProtocolConverterServiceConfig.ReadDFCDesiredState)
	writeChanged := hasWrite && a.writeDFCConfigDiffers(*a.writeDFCInput, a.writeDFCState,
		currentPC.ProtocolConverterServiceConfig.Config.DataflowComponentWriteServiceConfig,
		currentPC.ProtocolConverterServiceConfig.WriteDFCDesiredState)
	derived := dfcTypeFromPresence(readChanged, writeChanged)
	a.actionLogger.Debugf("Derived dfcType=%s (readChanged=%v, writeChanged=%v)", derived, readChanged, writeChanged)

	return derived
}

// readDFCSvcCfgDiffers checks whether an incoming read DFC service config differs from the
// persisted config in config.yaml. This is intentionally simpler than
// compareSingleDFCConfig, which compares rendered templates against runtime
// observed state from the FSM snapshot. Here we only need to know whether the
// user sent something new relative to what is already on disk.
func (a *EditProtocolConverterAction) readDFCSvcCfgDiffers(
	incoming dataflowcomponentserviceconfig.DataflowComponentServiceConfig,
	incomingState string,
	deployedConfig dataflowcomponentserviceconfig.DataflowComponentServiceConfig,
	deployedState string,
) bool {
	// State change counts as a diff, but only when both sides are populated.
	// On freshly upgraded systems the deployed config may not have the
	// ReadDFCDesiredState/WriteDFCDesiredState fields yet (they unmarshal to "").
	// Treating "" != "active" as a diff would force an unnecessary redeploy
	// on every first edit after upgrade.
	if incomingState != "" && deployedState != "" && incomingState != deployedState {
		return true
	}

	return !deployedConfig.Equal(incoming)
}

// writeDFCConfigDiffers reports whether the incoming typed write config differs from
// what is persisted in config.yaml.
func (a *EditProtocolConverterAction) writeDFCConfigDiffers(
	incoming dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput,
	incomingState string,
	deployedConfig dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput,
	deployedState string,
) bool {
	if incomingState != "" && deployedState != "" && incomingState != deployedState {
		return true
	}
	// Normalize fields before comparison to avoid spurious drift detection on every reconcile.
	return !reflect.DeepEqual(normalizeWriteConfigInput(incoming), normalizeWriteConfigInput(deployedConfig))
}

// normalizeWriteConfigInput normalizes fields so that reflect.DeepEqual comparisons
// are not tripped up by YAML round-trip coercions.
func normalizeWriteConfigInput(c dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput) dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput {
	// Mirror the defaults applied by ToDataflowComponentServiceConfig so that a config
	// stored without explicit processing fields compares equal to a payload carrying
	// the explicit defaults.
	if c.Processing.Code == "" {
		c.Processing.Code = "return msg;"
	}

	if c.Processing.Type == "" {
		c.Processing.Type = "nodered_js"
	}

	return c
}

// getUserEmail implements the Action interface by returning the user email associated with this action.
func (a *EditProtocolConverterAction) getUserEmail() string {
	return a.userEmail
}

// getUuid implements the Action interface by returning the UUID of this action.
func (a *EditProtocolConverterAction) getUuid() uuid.UUID {
	return a.actionUUID
}

// GetParsedPayload returns the built read DFC service config - exposed primarily for testing purposes.
func (a *EditProtocolConverterAction) GetParsedPayload() *dataflowcomponentserviceconfig.DataflowComponentServiceConfig {
	return a.readDFCSvcCfg
}

// GetIgnoreHealthCheck returns whether health-check errors are suppressed - exposed primarily for testing.
func (a *EditProtocolConverterAction) GetIgnoreHealthCheck() bool {
	return a.ignoreHealthCheck
}

// GetProtocolConverterUUID returns the protocol converter UUID - exposed for testing purposes.
func (a *EditProtocolConverterAction) GetProtocolConverterUUID() uuid.UUID {
	return a.protocolConverterUUID
}

// GetDFCType returns the DFC type (read/write) - exposed for testing purposes.
func (a *EditProtocolConverterAction) GetDFCType() string {
	return a.dfcType.String()
}

// GetDesiredWriteDFCConfig returns the raw write DFC input config - exposed for testing purposes.
func (a *EditProtocolConverterAction) GetDesiredWriteDFCConfig() *dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput {
	return a.writeDFCInput
}

// renderErrUserDetail returns the clean detail lines to embed in a
// user-facing error message for a render failure. When err is a
// *config.TemplateRenderError the output is the raw YAML error followed
// by the rendered-region snippet (no "failed to render template as valid
// YAML" wrapper). For any other error type the full error string is
// returned unchanged so no information is lost.
func renderErrUserDetail(err error) string {
	var tre *config.TemplateRenderError
	if errors.As(err, &tre) {
		return tre.YAMLErr.Error() + tre.Snippet
	}

	return err.Error()
}
