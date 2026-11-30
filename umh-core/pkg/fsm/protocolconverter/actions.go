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

package protocolconverter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	internalfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/internal/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	connectionfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/connection"
	dataflowfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/dataflowcomponent"
	redpandafsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/redpanda"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/metrics"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
	protocolconvertersvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter/runtime_config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/serviceregistry"
	standarderrors "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/standarderrors"
)

// The functions in this file define heavier, possibly fail-prone operations
// (for example, network or file I/O) that the DataflowComponent's Benthos manager might need to perform.
// They are intended to be called from Reconcile.
//
// IMPORTANT:
//   - Each action is expected to be idempotent, since it may be retried
//     multiple times due to transient failures.
//   - Each action takes a context.Context and can return an error if the operation fails.
//   - If an error occurs, the Reconcile function must handle
//     setting error state and scheduling a retry/backoff.

// CreateInstance registers the protocol-converter with the subordinate
// managers **without** an initial runtime configuration.
//
// Rationale
// ----------
// The full runtime config depends on data that is only available in the
// control-loop's SystemSnapshot (agent location, global vars, node name).
// Rather than widening the BaseFSM callbacks to pass the snapshot, we
// start with an empty config here and perform the real rendering at the
// very beginning of the first Reconcile() tick.
//
// ⚠️  Do **not** assume the underlying Connection / Dataflow components are
// already configured when this function returns – they will be updated in
// the next reconciliation cycle.
func (p *ProtocolConverterInstance) CreateInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("Starting Action: Adding bridge %s to flow and Connection manager ...", p.baseFSMInstance.GetID())

	// AddToManager intentionally receives an empty runtime config because template
	// rendering requires SystemSnapshot data not available at creation time.
	// The first UpdateObservedStateOfInstance() call will render and push the real config.
	err := p.service.AddToManager(ctx, filesystemService, &p.runtimeConfig, p.baseFSMInstance.GetID(), p.debugLevel)
	if err != nil {
		if errors.Is(err, protocolconvertersvc.ErrServiceAlreadyExists) {
			p.baseFSMInstance.GetLogger().Debugf("Bridge %s already exists in flow and Connection manager", p.baseFSMInstance.GetID())

			return nil // do not throw an error, as each action is expected to be idempotent
		}

		return fmt.Errorf("failed to add bridge %s to flow and Connection manager: %w", p.baseFSMInstance.GetID(), err)
	}

	p.baseFSMInstance.GetLogger().Debugf("Bridge %s added to flow and Connection manager", p.baseFSMInstance.GetID())

	return nil
}

// RemoveInstance attempts to remove the ProtocolConverter from the Benthos and connection manager.
// It requires the service to be stopped before removal.
func (p *ProtocolConverterInstance) RemoveInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("Starting Action: Removing bridge %s from flow and Connection manager ...", p.baseFSMInstance.GetID())

	// Remove the initiateDataflowComponent from the Benthos manager
	err := p.service.RemoveFromManager(ctx, filesystemService, p.baseFSMInstance.GetID())
	switch {
	// ---------------------------------------------------------------
	// happy paths
	// ---------------------------------------------------------------
	case err == nil: // fully removed
		p.baseFSMInstance.GetLogger().
			Debugf("Benthos service %s removed from S6 manager",
				p.baseFSMInstance.GetID())

		return nil

	case errors.Is(err, protocolconvertersvc.ErrServiceNotExist):
		p.baseFSMInstance.GetLogger().
			Debugf("Benthos service %s already removed from S6 manager",
				p.baseFSMInstance.GetID())
		// idempotent: was already gone
		return nil

	// ---------------------------------------------------------------
	// transient path – keep retrying
	// ---------------------------------------------------------------
	case errors.Is(err, standarderrors.ErrRemovalPending):
		p.baseFSMInstance.GetLogger().
			Debugf("Benthos service %s removal still in progress",
				p.baseFSMInstance.GetID())
		// not an error from the FSM's perspective – just means "try again"
		return err

	// ---------------------------------------------------------------
	// real error – escalate
	// ---------------------------------------------------------------
	default:
		return fmt.Errorf("failed to remove service %s: %w",
			p.baseFSMInstance.GetID(), err)
	}
}

// StartInstance is required by the FSMInstance interface but is now a no-op.
// The actual startup is handled by granular methods StartConnectionInstance and StartDFCInstance
// which are called from the reconciliation loop based on FSM state transitions.
func (p *ProtocolConverterInstance) StartInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("StartInstance called but is now a no-op - startup handled by granular methods")

	return nil
}

// StartConnectionInstance starts only the connection component of a ProtocolConverter.
// This method is used during the "starting_connection" FSM state and only brings
// the connection to "up" state without touching DFCs.
func (p *ProtocolConverterInstance) StartConnectionInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("Starting Action: Starting Connection for bridge %s ...", p.baseFSMInstance.GetID())

	// Start only the connection component
	err := p.service.StartConnection(ctx, filesystemService, p.baseFSMInstance.GetID())
	if err != nil {
		return fmt.Errorf("failed to start connection for bridge %s: %w", p.baseFSMInstance.GetID(), err)
	}

	p.baseFSMInstance.GetLogger().Debugf("Bridge %s connection start command executed", p.baseFSMInstance.GetID())

	return nil
}

// StartDFCInstance starts only the DFC components of a ProtocolConverter.
// This method evaluates which DFCs should be active based on their configurations
// and is used during the "starting_dfc" FSM state.
func (p *ProtocolConverterInstance) StartDFCInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("Starting Action: Starting flows for bridge %s ...", p.baseFSMInstance.GetID())

	// Start the DFC components with conditional evaluation, honouring per-DFC state overrides.
	err := p.service.StartDFC(ctx, filesystemService, p.baseFSMInstance.GetID(), p.specConfig.ReadDFCDesiredState, p.specConfig.WriteDFCDesiredState)
	if err != nil {
		return fmt.Errorf("failed to start flows for bridge %s: %w", p.baseFSMInstance.GetID(), err)
	}

	p.baseFSMInstance.GetLogger().Debugf("Bridge %s flow start command executed", p.baseFSMInstance.GetID())

	return nil
}

// StopInstance attempts to stop the DataflowComponent by setting the desired state to stopped for the given instance.
func (p *ProtocolConverterInstance) StopInstance(ctx context.Context, filesystemService filesystem.Service) error {
	p.baseFSMInstance.GetLogger().Debugf("Starting Action: Stopping bridge %s ...", p.baseFSMInstance.GetID())

	// Set the desired state to stopped for the given instance
	err := p.service.StopProtocolConverter(ctx, filesystemService, p.baseFSMInstance.GetID())
	if err != nil {
		// if the service is not there yet but we attempt to stop it, we need to throw an error
		return fmt.Errorf("failed to stop bridge %s: %w", p.baseFSMInstance.GetID(), err)
	}

	p.baseFSMInstance.GetLogger().Debugf("Bridge %s stop command executed", p.baseFSMInstance.GetID())

	return nil
}

// CheckForCreation checks whether the creation was successful
// For DataflowComponent, this is a no-op as we don't need to check anything.
func (p *ProtocolConverterInstance) CheckForCreation(ctx context.Context, filesystemService filesystem.Service) bool {
	return true
}

// getServiceStatus gets the status of the ProtocolConverter service
// its main purpose is to handle the edge cases where the service is not yet created or not yet running.
func (p *ProtocolConverterInstance) getServiceStatus(ctx context.Context, services serviceregistry.Provider, snapshot fsm.SystemSnapshot) (info protocolconvertersvc.ServiceInfo, serviceAbsent bool, err error) {
	info, err = p.service.Status(ctx, services, snapshot, p.baseFSMInstance.GetID())
	if err != nil {
		// If there's an error getting the service status, we need to distinguish between cases
		if errors.Is(err, protocolconvertersvc.ErrServiceNotExist) {
			// If the service is being created, we don't want to count this as an error
			// The instance is likely in Creating or ToBeCreated state, so service doesn't exist yet
			// This will be handled in the reconcileStateTransition where the service gets created
			if p.baseFSMInstance.GetCurrentFSMState() == internalfsm.LifecycleStateCreating ||
				p.baseFSMInstance.GetCurrentFSMState() == internalfsm.LifecycleStateToBeCreated {
				return protocolconvertersvc.ServiceInfo{}, false, protocolconvertersvc.ErrServiceNotExist
			}

			// Log the warning but don't treat it as a fatal error
			p.baseFSMInstance.GetLogger().Debugf("Service not found, will be created during reconciliation")

			return protocolconvertersvc.ServiceInfo{}, true, nil
		}

		// For other errors, log them and return
		p.baseFSMInstance.GetLogger().Errorf("error updating observed state for %s: %s", p.baseFSMInstance.GetID(), err)

		infoWithFailedHealthChecks := info

		// Set health flags to false to indicate failure, following the pattern used by other FSMs
		// Only set health checks for components that have them (Benthos components and Redpanda)
		infoWithFailedHealthChecks.DataflowComponentReadObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive = false
		infoWithFailedHealthChecks.DataflowComponentReadObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady = false
		infoWithFailedHealthChecks.DataflowComponentWriteObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive = false
		infoWithFailedHealthChecks.DataflowComponentWriteObservedState.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady = false

		// Set the StatusReason to explain the error
		infoWithFailedHealthChecks.StatusReason = "service status error: " + err.Error()

		// return the info with healthchecks failed
		return infoWithFailedHealthChecks, false, err
	}

	return info, false, nil
}

// UpdateObservedStateOfInstance updates the observed state of the service.
func (p *ProtocolConverterInstance) UpdateObservedStateOfInstance(ctx context.Context, services serviceregistry.Provider, snapshot fsm.SystemSnapshot) error {
	p.ObservedState.ConfigDivergence = ""

	currentState := p.baseFSMInstance.GetCurrentFSMState()
	desiredState := p.baseFSMInstance.GetDesiredFSMState()

	// Observe admission before the context check. reconcileStateTransition
	// creates the bridge in this tick unless the decision refuses it, and the
	// zero decision admits, so a context that ends here must not skip it.
	// Admission reads only the snapshot and takes no context.
	if currentState == internalfsm.LifecycleStateToBeCreated {
		p.observeAdmission(snapshot, desiredState)
	}

	if ctx.Err() != nil {
		if p.baseFSMInstance.IsDeadlineExceededAndHandle(ctx.Err(), snapshot.Tick, "UpdateObservedStateOfInstance") {
			return nil
		}

		return ctx.Err()
	}

	// Merge agent location with protocol converter location for ObservedSpecConfig
	//
	// ARCHITECTURE NOTE: This merging happens in TWO places for different purposes:
	//
	// 1. HERE (FSM actions): Merge for ObservedSpecConfig
	//    - Purpose: UI display and editing via REST API (GetProtocolConverterAction/EditProtocolConverterAction)
	//    - The UI needs the complete merged location to display all levels and allow editing
	//    - Without this, users cannot view/edit inherited agent location levels in the UI
	//
	// 2. BuildRuntimeConfig(): Merge for template variable substitution
	//    - Purpose: Provide merged location to template rendering ({{ .location }})
	//    - This creates the runtime config that Benthos actually executes
	//
	// This is intentional duplication - each serves a distinct purpose in the system.
	agentLocationStr := convertIntMapToStringMap(snapshot.CurrentConfig.Agent.Location)

	mergedLocation := make(map[string]string)

	for k, v := range agentLocationStr {
		if v != "" {
			mergedLocation[k] = v
		}
	}

	for k, v := range p.specConfig.Location {
		mergedLocation[k] = v
	}

	// Store spec config with merged location in observed state for UI
	p.ObservedState.ObservedProtocolConverterSpecConfig = p.specConfig
	p.ObservedState.ObservedProtocolConverterSpecConfig.Location = mergedLocation

	// The service does not exist before creation, so there is no status to read.
	switch currentState {
	case internalfsm.LifecycleStateToBeCreated, internalfsm.LifecycleStateCreating:
		return nil
	}

	start := time.Now()

	info, serviceAbsent, err := p.getServiceStatus(ctx, services, snapshot)
	if err != nil {
		return fmt.Errorf("error while getting service status: %w", err)
	}

	metrics.ObserveReconcileTime(logger.ComponentProtocolConverterInstance, p.baseFSMInstance.GetID()+".getServiceStatus", time.Since(start))
	// Store the raw service info
	p.ObservedState.ServiceInfo = info
	p.ObservedState.ServiceAbsent = serviceAbsent

	// If both desired and current state are stopped, we can return immediately
	// There wont be any logs, metrics, etc. to check
	if desiredState == OperationalStateStopped && currentState == OperationalStateStopped {
		return nil
	}

	// Fetch the actual Benthos config from the service
	start = time.Now()
	observedConfig, err := p.service.GetConfig(ctx, services.GetFileSystem(), p.baseFSMInstance.GetID())
	metrics.ObserveReconcileTime(logger.ComponentProtocolConverterInstance, p.baseFSMInstance.GetID()+".getConfig", time.Since(start))

	if err == nil {
		// Only update if we successfully got the config
		p.ObservedState.ObservedProtocolConverterRuntimeConfig = observedConfig
	} else {
		if strings.Contains(err.Error(), protocolconvertersvc.ErrServiceNotExist.Error()) {
			// Log the error but don't fail - this might happen during creation when the config file doesn't exist yet
			p.baseFSMInstance.GetLogger().Debugf("Service not found, will be created during reconciliation: %v", err)

			return nil
		} else {
			return fmt.Errorf("failed to get observed bridge config: %w", err)
		}
	}

	// Now render the config
	start = time.Now()

	p.runtimeConfig, err = runtime_config.BuildRuntimeConfig(
		p.specConfig,
		agentLocationStr,
		nil, // TODO: add global vars
		snapshot.CurrentConfig.Historian,
		snapshot.CurrentConfig.DataContracts,
		snapshot.CurrentConfig.Agent.BypassWriteFlowValidation,
		runtime_config.BridgedByPlaceholder,
		p.baseFSMInstance.GetID(),
	)
	// A failure confined to the write flow leaves connection and read flow rendered, so the
	// bridge keeps serving them. With BYPASS_WRITE_FLOW_VALIDATION the write flow may be
	// rendered and running too, but the bridge still reports degraded. Any other failure
	// means no usable config at all.
	var writeFlowErr *runtime_config.WriteFlowConfigError

	p.writeFlowConfigErr = nil

	switch {
	case errors.As(err, &writeFlowErr):
		p.writeFlowConfigErr = writeFlowErr
		p.ObservedState.ServiceInfo.StatusReason = writeFlowErr.Error()

		if writeFlowErr.Bypassed {
			// BYPASS_WRITE_FLOW_VALIDATION: the write flow runs. The degraded status already
			// shows the reason, so it is logged at debug level only.
			p.baseFSMInstance.Logger.Debugf("write flow degraded: %v", writeFlowErr)
		} else {
			// Repeats every tick until the config is fixed, so dedup by format string.
			p.baseFSMInstance.Logger.LogErrorDedup("write flow not started: %v", writeFlowErr)
		}
	case err != nil:
		p.baseFSMInstance.Logger.LogErrorDedup("failed to build runtime config: %v", err)
		// Capture the configuration error in StatusReason for troubleshooting
		p.ObservedState.ServiceInfo.StatusReason = "config error: " + err.Error()

		return fmt.Errorf("failed to build runtime config: %w", err)
	}

	// DebugLevel is yaml:"-" so BuildRuntimeConfig won't set it; propagate from instance.
	p.runtimeConfig.DataflowComponentReadServiceConfig.DebugLevel = p.debugLevel
	p.runtimeConfig.DataflowComponentWriteServiceConfig.DebugLevel = p.debugLevel

	metrics.ObserveReconcileTime(logger.ComponentProtocolConverterInstance, p.baseFSMInstance.GetID()+".buildRuntimeConfig", time.Since(start))

	// A DFC that is desired-stopped renders an empty benthos config on disk by
	// design, so its observed config never matches the full desired config.
	// Exclude such a DFC from the divergence comparison to avoid a permanent
	// false divergence and endless re-apply loop.
	pcStopped := p.baseFSMInstance.GetDesiredFSMState() == OperationalStateStopped
	readStopped := pcStopped || p.specConfig.ReadDFCDesiredState == protocolconverterserviceconfig.DFCDesiredStateStopped
	writeStopped := pcStopped || p.specConfig.WriteDFCDesiredState == protocolconverterserviceconfig.DFCDesiredStateStopped

	if !protocolconverterserviceconfig.ConfigsEqualRuntimeWithDFCState(p.runtimeConfig, p.ObservedState.ObservedProtocolConverterRuntimeConfig, readStopped, writeStopped) {
		p.baseFSMInstance.GetLogger().Debugf("Observed bridge config is different from desired config, updating bridge configuration")

		diffStr := protocolconverterserviceconfig.ConfigDiffRuntimeWithDFCState(p.runtimeConfig, p.ObservedState.ObservedProtocolConverterRuntimeConfig, readStopped, writeStopped)
		p.ObservedState.ConfigDivergence = protocolconverterserviceconfig.BoundDiff(diffStr, constants.ProtocolConverterConfigDivergenceCapRunes)
		p.baseFSMInstance.GetLogger().Debugf("Configuration differences: %s", diffStr)

		if snapshot.Tick%constants.ProtocolConverterDivergenceWarnIntervalTicks == 0 {
			p.baseFSMInstance.GetLogger().Warnf("re-applying config: bridge %s config diverged: %s", p.baseFSMInstance.GetID(), p.ObservedState.ConfigDivergence)
		}

		// Update the config through the manager directly, without a prior
		// ServiceExists check. A check-then-act pattern here is a TOCTOU race: the
		// service can be created or removed between the check and the update.
		// UpdateInManager only mutates in-memory config slices, so it is safe to call
		// even before the S6 services exist, and it returns ErrServiceNotExist when
		// the service is not yet registered. That case is treated as "retry next
		// tick" (the ConfigsEqualRuntime guard above stays true until the update
		// succeeds); any other error is surfaced.
		err := p.service.UpdateInManager(ctx, services.GetFileSystem(), &p.runtimeConfig, p.baseFSMInstance.GetID(), p.debugLevel)
		if err != nil {
			if errors.Is(err, protocolconvertersvc.ErrServiceNotExist) {
				p.baseFSMInstance.GetLogger().Debugf("Service not yet registered, skipping config update (will retry)")
			} else {
				return fmt.Errorf("failed to update bridge configuration: %w", err)
			}
		} else {
			p.baseFSMInstance.GetLogger().Debugf("config updated")
		}
	}

	// UNIQUE BEHAVIOR: Always re-evaluate DFC desired states when the PC is active.
	// This is different from other FSMs which set desired states once and don't change them.
	// Protocol converters must re-evaluate every tick because:
	// 1. DFC configs may transition from empty -> populated as templates are rendered.
	// 2. Empty DFCs should remain stopped; populated DFCs should be started.
	// 3. Per-DFC desired state overrides (ReadDFCDesiredState/WriteDFCDesiredState) must be
	//    applied even when only the state changed and the Benthos config stayed the same —
	//    ConfigsEqualRuntimeWithDFCState does not include those fields, so the block above would not fire.
	if p.baseFSMInstance.GetDesiredFSMState() == OperationalStateActive {
		serviceExists, err := p.service.ServiceExists(ctx, services.GetFileSystem(), p.baseFSMInstance.GetID())
		if err != nil {
			return fmt.Errorf("failed to check whether the service exists: %w", err)
		}

		if serviceExists {
			p.baseFSMInstance.GetLogger().Debugf("re-evaluating flow desired states")

			err := p.service.EvaluateDFCDesiredStates(p.baseFSMInstance.GetID(), "active", p.baseFSMInstance.GetCurrentFSMState(), p.specConfig.ReadDFCDesiredState, p.specConfig.WriteDFCDesiredState) // NOTE: Hardcoded to avoid circular import
			if err != nil {
				p.baseFSMInstance.GetLogger().Debugf("Failed to re-evaluate flow states: %v", err)
				// Don't fail the entire update - this is a best-effort re-evaluation
			}
		}
	}

	return nil
}

// observeAdmission stores the bridge admission decision for a bridge that waits
// in to_be_created. Its service does not exist yet, so ServiceInfo holds only
// the decision and its message.
func (p *ProtocolConverterInstance) observeAdmission(snapshot fsm.SystemSnapshot, desiredState string) {
	// A bridge that is going to be stopped or removed is not started, so
	// admission does not apply to it.
	if desiredState == OperationalStateStopped || desiredState == internalfsm.LifecycleStateRemoving || desiredState == internalfsm.LifecycleStateRemoved {
		p.baseFSMInstance.GetLogger().Debugf("Bridge %s in to_be_created with desired state %s - allowing removal despite resource limits", p.baseFSMInstance.GetID(), desiredState)
		// KNOWN EDGE CASE: A user could potentially bypass resource limits by:
		// 1. Creating a bridge when at resource limits (it gets stuck in to_be_created)
		// 2. Setting desired state to "stopped" (transitions to creating->stopped)
		// 3. Setting desired state back to "active" (now bypasses the resource check)
		// This is acceptable as it requires deliberate action and the resource limits
		// will still protect against accidental overload. The system will degrade
		// appropriately if actually overloaded.
		p.ObservedState.ServiceInfo = protocolconvertersvc.ServiceInfo{}

		return
	}

	admission := p.service.BridgeAdmission(snapshot, p.baseFSMInstance.GetID())
	p.ObservedState.ServiceInfo = protocolconvertersvc.ServiceInfo{
		Admission:    admission,
		StatusReason: admission.Message(),
	}
}

// convertIntMapToStringMap converts a map[int]string to map[string]string.
func convertIntMapToStringMap(m map[int]string) map[string]string {
	result := make(map[string]string)
	for k, v := range m {
		result[strconv.Itoa(k)] = v
	}

	return result
}

// IsConnectionUp checks whether the underlying connection is up and running
// and not down or degraded (e.g., because of flakiness)
//
// It returns:
//
//	ok     – true when the connection is up and running, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation.
func (p *ProtocolConverterInstance) IsConnectionUp() (bool, string) {
	if p.ObservedState.ServiceInfo.ConnectionFSMState == connectionfsm.OperationalStateUp {
		return true, ""
	}

	return false, "connection is " + p.ObservedState.ServiceInfo.ConnectionFSMState // TODO: add flaky status and latency, or alternaitvely status reason
}

// IsRedpandaHealthy checks whether the underlying redpanda is healthy
// so either idle or active
//
// It returns:
//
//	ok     – true when the redpanda is healthy, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation.
func (p *ProtocolConverterInstance) IsRedpandaHealthy() (bool, string) {
	if p.ObservedState.ServiceInfo.RedpandaFSMState == redpandafsm.OperationalStateIdle || p.ObservedState.ServiceInfo.RedpandaFSMState == redpandafsm.OperationalStateActive {
		return true, ""
	}

	originalStatusReason := p.ObservedState.ServiceInfo.RedpandaObservedState.ServiceInfo.StatusReason
	if originalStatusReason == "" {
		return false, "Redpanda Health status unknown"
	}

	statusReason := "redpanda: " + originalStatusReason

	return false, statusReason
}

// IsDFCHealthy checks whether the underlying DFCs are healthy.
// A DFC is considered healthy when it is active/idle, intentionally stopped
// (ReadDFCDesiredState/WriteDFCDesiredState == "stopped"), or has no configuration
// (nothing deployed means nothing to check).
//
// It returns:
//
//	ok     – true when all relevant DFCs are healthy, false otherwise.
//	reason – empty when ok is true; otherwise an explanation.
func (p *ProtocolConverterInstance) IsDFCHealthy() (bool, string) {
	readState := p.ObservedState.ServiceInfo.DataflowComponentReadFSMState
	writeState := p.ObservedState.ServiceInfo.DataflowComponentWriteFSMState

	readRunning := readState == dataflowfsm.OperationalStateIdle || readState == dataflowfsm.OperationalStateActive
	writeRunning := writeState == dataflowfsm.OperationalStateIdle || writeState == dataflowfsm.OperationalStateActive

	// Intentionally stopped counts as healthy
	readIntentionallyStopped := p.specConfig.ReadDFCDesiredState == protocolconverterserviceconfig.DFCDesiredStateStopped
	writeIntentionallyStopped := p.specConfig.WriteDFCDesiredState == protocolconverterserviceconfig.DFCDesiredStateStopped

	readHasConfig := len(p.specConfig.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input) > 0
	writeHasConfig := p.specConfig.Config.DataflowComponentWriteServiceConfig.HasOutput()

	readHealthy := readRunning || readIntentionallyStopped || !readHasConfig
	writeHealthy := writeRunning || writeIntentionallyStopped || !writeHasConfig

	// A rejected write flow is kept out of the runtime, so it reads as stopped rather than
	// failed. Without this the bridge would recover to idle and degrade again every tick.
	// With BYPASS_WRITE_FLOW_VALIDATION the write flow runs, but the bridge stays degraded
	// while its topics break the write flow topic rules.
	if p.writeFlowConfigErr != nil && !writeIntentionallyStopped {
		writeHealthy = false
	}

	if readHealthy && writeHealthy {
		return true, ""
	}

	if !readHealthy {
		statusReason := p.ObservedState.ServiceInfo.DataflowComponentReadObservedState.ServiceInfo.StatusReason
		if statusReason == "" {
			statusReason = "flow health status unknown"
		}

		return false, statusReason
	}

	// With BYPASS_WRITE_FLOW_VALIDATION the write flow runs, so once it stops running its
	// own reason is the more useful one, for example an output that cannot connect.
	if p.writeFlowConfigErr != nil {
		bypassedWriteFlowFailed := p.writeFlowConfigErr.Bypassed && !writeRunning
		if !bypassedWriteFlowFailed {
			return false, p.writeFlowConfigErr.Error()
		}
	}

	statusReason := p.ObservedState.ServiceInfo.DataflowComponentWriteObservedState.ServiceInfo.StatusReason
	if statusReason == "" {
		statusReason = "flow health status unknown"
	}

	return false, statusReason
}

// areBothDFCsIntentionallyStopped returns true when both the read and write DFC
// desired states are set to stopped and at least one of them has a config deployed.
func (p *ProtocolConverterInstance) areBothDFCsIntentionallyStopped() bool {
	if p.specConfig.ReadDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped ||
		p.specConfig.WriteDFCDesiredState != protocolconverterserviceconfig.DFCDesiredStateStopped {
		return false
	}

	readHasConfig := len(p.specConfig.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input) > 0
	writeHasConfig := p.specConfig.Config.DataflowComponentWriteServiceConfig.HasOutput()

	return readHasConfig || writeHasConfig
}

// stateOrNotExisting returns the state string, or "not existing" if empty.
func stateOrNotExisting(state string) string {
	if state == "" {
		return "not existing"
	}

	return state
}

// connectionMetrics holds aggregated connection up/lost counters for a single direction.
type connectionMetrics struct {
	ConnectionUp   int64
	ConnectionLost int64
}

// isActive returns true when more connections have come up than have been lost.
func (m connectionMetrics) isActive() bool {
	return m.ConnectionUp-m.ConnectionLost > 0
}

// safeBenthosMetricsFrom safely extracts Benthos metrics from a DFC observed state,
// returning zero-value metrics if any part of the chain is nil.
// This prevents panics during startup or error conditions when the full
// observedState structure may not be populated yet.
func safeBenthosMetricsFrom(obs dataflowfsm.DataflowComponentObservedState) (input, output connectionMetrics) {
	if obs.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.BenthosMetrics.MetricsState == nil {
		return
	}

	metrics := obs.ServiceInfo.BenthosObservedState.ServiceInfo.BenthosStatus.BenthosMetrics.Metrics

	return connectionMetrics{
		ConnectionUp:   metrics.InputConnectionUpTotal(),
		ConnectionLost: metrics.InputConnectionLostTotal(),
	}, connectionMetrics{
		ConnectionUp:   metrics.OutputConnectionUpTotal(),
		ConnectionLost: metrics.OutputConnectionLostTotal(),
	}
}

// IsOtherDegraded checks for certain states that should never happen
// and moves the instance into a degraded state if they happen anyway
// Case 1: DFC and redpanda should either be both idle or both active, if they differ (for more than a tick) something must have gone wrong (except that redpanda can be active because of a different DFC)
// Case 2: if redpanda is idle or active, but the DFC has no output active, something must have gone wrong (either redpanda is actually down and not detected, or the DFC is not connecting to Kafka)
// Case 3: if the connection is down, but the DFC input is active, something must have gone wrong (either the connection is actually down and not detected, or the DFC is not handling it well)
//
// It returns:
//
//	ok     – true when there is an issue, false otherwise.
//	reason – empty when ok is true; otherwise a explanation
func (p *ProtocolConverterInstance) IsOtherDegraded() (bool, string) {
	// dfcCheck holds the per-DFC data needed for degradation checks.
	// For a read DFC: kafkaMetrics = output (→ Kafka), deviceMetrics = input (← device).
	// For a write DFC: kafkaMetrics = input (← Kafka), deviceMetrics = output (→ device).
	type dfcCheck struct {
		label         string
		fsmState      string
		kafkaMetrics  connectionMetrics
		deviceMetrics connectionMetrics
	}

	readInput, readOutput := safeBenthosMetricsFrom(p.ObservedState.ServiceInfo.DataflowComponentReadObservedState)
	writeInput, writeOutput := safeBenthosMetricsFrom(p.ObservedState.ServiceInfo.DataflowComponentWriteObservedState)

	checks := []dfcCheck{
		{"read flow", p.ObservedState.ServiceInfo.DataflowComponentReadFSMState, readOutput, readInput},
		{"write flow", p.ObservedState.ServiceInfo.DataflowComponentWriteFSMState, writeInput, writeOutput},
	}

	for _, c := range checks {
		// Case 1: DFC active but redpanda idle
		if c.fsmState == dataflowfsm.OperationalStateActive &&
			p.ObservedState.ServiceInfo.RedpandaFSMState == redpandafsm.OperationalStateIdle {
			return true, c.label + " is active, but redpanda is idle"
		}

		// Case 2: redpanda up but DFC's kafka-side connection not active
		if (p.ObservedState.ServiceInfo.RedpandaFSMState == redpandafsm.OperationalStateIdle ||
			p.ObservedState.ServiceInfo.RedpandaFSMState == redpandafsm.OperationalStateActive) &&
			c.fsmState == dataflowfsm.OperationalStateActive &&
			!c.kafkaMetrics.isActive() {
			return true, fmt.Sprintf("Redpanda is %s, but the %s has no kafka-side connection active (connection up: %d, connection lost: %d)",
				p.ObservedState.ServiceInfo.RedpandaFSMState, c.label, c.kafkaMetrics.ConnectionUp, c.kafkaMetrics.ConnectionLost)
		}

		// Case 3: connection down but DFC's device-side connection active
		if p.ObservedState.ServiceInfo.ConnectionFSMState != connectionfsm.OperationalStateUp &&
			c.deviceMetrics.isActive() {
			return true, fmt.Sprintf("Connection is %s, but the %s has device-side connection active (connection up: %d, connection lost: %d)",
				p.ObservedState.ServiceInfo.ConnectionFSMState, c.label, c.deviceMetrics.ConnectionUp, c.deviceMetrics.ConnectionLost)
		}
	}

	return false, ""
}

// IsDataflowComponentWithProcessingActivity checks whether the DFC has any processing activity
// so whether it is active
//
// It returns:
//
//	ok     – true when the DFC is active, false otherwise.
//	reason – empty when ok is true; otherwise a explanation
func (p *ProtocolConverterInstance) IsDataflowComponentWithProcessingActivity() (bool, string) {
	readState := p.ObservedState.ServiceInfo.DataflowComponentReadFSMState
	writeState := p.ObservedState.ServiceInfo.DataflowComponentWriteFSMState

	if readState == dataflowfsm.OperationalStateActive || writeState == dataflowfsm.OperationalStateActive {
		return true, ""
	}

	return false, fmt.Sprintf("read flow is %s, write flow is %s", stateOrNotExisting(readState), stateOrNotExisting(writeState))
}

// IsProtocolConverterStopped checks whether the ProtocolConverter is stopped
// which means that connection and DFC are both stopped, or that the
// ProtocolConverter's service no longer exists
//
// It returns:
//
//	ok     – true when the ProtocolConverter is stopped, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation
func (p *ProtocolConverterInstance) IsProtocolConverterStopped() (bool, string) {
	if p.ObservedState.ServiceAbsent {
		return true, ""
	}

	connectionState := p.ObservedState.ServiceInfo.ConnectionFSMState
	readState := p.ObservedState.ServiceInfo.DataflowComponentReadFSMState
	writeState := p.ObservedState.ServiceInfo.DataflowComponentWriteFSMState

	connectionStopped := connectionState == connectionfsm.OperationalStateStopped
	readStopped := readState == dataflowfsm.OperationalStateStopped
	writeStopped := writeState == dataflowfsm.OperationalStateStopped

	writeHasConfig := p.specConfig.Config.DataflowComponentWriteServiceConfig.HasOutput()
	writeEffectivelyStopped := writeStopped || !writeHasConfig

	if connectionStopped && readStopped && writeEffectivelyStopped {
		return true, ""
	}

	return false, fmt.Sprintf("connection is %s, read flow is %s, write flow is %s",
		stateOrNotExisting(connectionState),
		stateOrNotExisting(readState),
		stateOrNotExisting(writeState))
}

// IsDFCExisting checks whether either the read or write DFC is existing
//
// It returns:
//
//	ok     – true when atleast one DFC is existing, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation.
func (p *ProtocolConverterInstance) IsDFCExisting() (bool, string) {
	if len(p.specConfig.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input) > 0 ||
		p.specConfig.Config.DataflowComponentWriteServiceConfig.HasOutput() {
		return true, ""
	}

	return false, "no flows configured"
}
