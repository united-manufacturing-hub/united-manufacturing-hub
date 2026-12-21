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

package actions

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/benthosserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/connectionserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter/runtime_config"
)

// buildUserScope constructs the template rendering scope from a ProtocolConverter's
// TemplateInfo. Returns an empty map when templateInfo is nil.
func buildUserScope(templateInfo *models.ProtocolConverterTemplateInfo) map[string]any {
	if templateInfo == nil {
		return map[string]any{}
	}

	scope := make(map[string]any, len(templateInfo.Variables))
	for _, v := range templateInfo.Variables {
		scope[v.Label] = v.Value
	}

	return scope
}

// validateWriteDFCConfig validates a raw write DFC config input and its desired state.
func validateWriteDFCConfig(cfg *dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput, state string) error {
	if cfg != nil && cfg.HasOutput() && len(cfg.ToWriteConfig().Topics) == 0 {
		return errors.New("write DFC requires at least one input topic (source.topics)")
	}

	if state != "" {
		if err := ValidateDataFlowComponentState(state); err != nil {
			return fmt.Errorf("invalid write DFC state: %w", err)
		}
	}

	return nil
}

// writeTopicViolation returns why the write flow of pcConfig may not subscribe to its
// topics within fullConfig, which supplies the agent location and the declared data
// contracts, or nil when it may. The rule itself lives in BuildRuntimeConfig, which
// reports it as a WriteFlowConfigError; every other render failure is left to the
// reconciliation loop, which reports it on the bridge.
//
// A write flow that BuildRuntimeConfig still renders, because BYPASS_WRITE_FLOW_VALIDATION
// allows it, has no violation, so the action deploys it.
//
// Actions pass the config from the config manager rather than from the system snapshot,
// because the snapshot carries no config (see fsm.GetManagerSnapshots).
func writeTopicViolation(pcConfig config.ProtocolConverterConfig, fullConfig config.FullConfig) error {
	_, err := runtime_config.BuildRuntimeConfig(
		pcConfig.ProtocolConverterServiceConfig,
		convertIntMapToStringMap(fullConfig.Agent.Location),
		nil, // TODO: add global vars
		fullConfig.Historian,
		fullConfig.DataContracts,
		fullConfig.Agent.BypassWriteFlowValidation,
		runtime_config.BridgedByPlaceholder,
		pcConfig.Name,
	)

	var writeFlowErr *runtime_config.WriteFlowConfigError
	if errors.As(err, &writeFlowErr) && !writeFlowErr.Bypassed {
		return writeFlowErr.Err
	}

	return nil
}

// introducedWriteTopicViolation returns the write topic violation of a bridge after a
// change, unless the bridge already had one before it.
func introducedWriteTopicViolation(before, after config.ProtocolConverterConfig, beforeConfig, afterConfig config.FullConfig) error {
	err := writeTopicViolation(after, afterConfig)
	if err == nil || writeTopicViolation(before, beforeConfig) != nil {
		return nil
	}

	return err
}

// validateReadProtocolConverterDFC validates a read ProtocolConverterDFC's state and configuration.
// Returns nil if dfc is nil (nothing to validate).
func validateReadProtocolConverterDFC(dfc *models.ProtocolConverterDFC) error {
	if dfc == nil {
		return nil
	}

	if dfc.State != "" {
		if err := ValidateDataFlowComponentState(dfc.State); err != nil {
			return fmt.Errorf("invalid read DFC state: %w", err)
		}
	}

	payload := dfcToPayload(dfc)
	if err := ValidateCustomDataFlowComponentPayload(payload, true, false); err != nil {
		return fmt.Errorf("invalid read DFC configuration: %w", err)
	}

	return nil
}

// newIPPortConnectionTemplate returns the standard {{ .IP }}/{{ .PORT }} Nmap connection template
// used by all protocol converters.
func newIPPortConnectionTemplate() connectionserviceconfig.ConnectionServiceConfigTemplate {
	return connectionserviceconfig.ConnectionServiceConfigTemplate{
		NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
			Target: "{{ .IP }}",
			Port:   "{{ .PORT }}",
		},
	}
}

// writesToHistorian reports whether a bridge's write DFC targets the built-in historian output
// plugin. Such a bridge inherits the shared historian connection (host/port resolved at render
// time) instead of a user-supplied host/port.
func writesToHistorian(writeDFC dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput) bool {
	return writeDFC.WritesToHistorian()
}

// historianConnectionTemplate returns the Nmap connection template for a bridge that writes to
// the historian: the health check targets the shared historian.timescale section, resolved at
// render time, so it follows the historian connection and can't be pointed at the wrong host.
func historianConnectionTemplate() connectionserviceconfig.ConnectionServiceConfigTemplate {
	return connectionserviceconfig.ConnectionServiceConfigTemplate{
		NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
			Target: "{{ .historian.timescale.host }}",
			Port:   "{{ .historian.timescale.port }}",
		},
	}
}

// buildReadDFCServiceConfig validates a CDFCPayload and converts it into a
// DataflowComponentServiceConfig ready to be stored in a ProtocolConverterServiceConfigTemplate.
func buildReadDFCServiceConfig(payload models.CDFCPayload, name string) (dataflowcomponentserviceconfig.DataflowComponentServiceConfig, error) {
	if err := ValidateCustomDataFlowComponentPayload(payload, true, false); err != nil {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("invalid read DFC configuration: %w", err)
	}

	benthos, err := CreateBenthosConfigFromCDFCPayload(payload, name)
	if err != nil {
		return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}, fmt.Errorf("failed to create read DFC benthos config: %w", err)
	}

	return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{BenthosConfig: benthos}, nil
}

// convertIntMapToStringMap converts map[int]string to map[string]string.
func convertIntMapToStringMap(intMap map[int]string) map[string]string {
	if intMap == nil {
		return nil
	}

	result := make(map[string]string, len(intMap))
	for k, v := range intMap {
		result[strconv.Itoa(k)] = v
	}

	return result
}

// dfcToPayload converts a ProtocolConverterDFC to the internal CDFCPayload representation.
func dfcToPayload(dfc *models.ProtocolConverterDFC) models.CDFCPayload {
	return models.CDFCPayload{
		Inputs:   models.DfcDataConfig{Data: dfc.Inputs.Data, Type: dfc.Inputs.Type},
		Pipeline: convertPipelineToMap(dfc.Pipeline),
		Outputs:  models.DfcDataConfig{Data: dfc.Outputs.Data, Type: dfc.Outputs.Type},
		Inject:   extractInjectFromRawYAML(dfc.RawYAML),
	}
}

// convertPipelineToMap converts CommonDataFlowComponentPipelineConfig to map[string]DfcDataConfig.
func convertPipelineToMap(pipeline models.CommonDataFlowComponentPipelineConfig) map[string]models.DfcDataConfig {
	result := make(map[string]models.DfcDataConfig)
	for key, processor := range pipeline.Processors {
		result[key] = models.DfcDataConfig{
			Data: processor.Data,
			Type: processor.Type,
		}
	}

	return result
}

// extractInjectFromRawYAML extracts the inject data from the RawYAML field to support
// CacheResources, RateLimitResources, and Buffer in protocol converter DFCs.
func extractInjectFromRawYAML(rawYAML *models.CommonDataFlowComponentRawYamlConfig) string {
	if rawYAML == nil {
		return ""
	}

	return rawYAML.Data
}

// observedBenthosToServiceConfig converts an observed BenthosServiceConfig to a
// DataflowComponentServiceConfig for comparison with the desired config.
func observedBenthosToServiceConfig(obs benthosserviceconfig.BenthosServiceConfig) dataflowcomponentserviceconfig.DataflowComponentServiceConfig {
	return dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
		BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
			Input:              obs.Input,
			Pipeline:           obs.Pipeline,
			Output:             obs.Output,
			CacheResources:     obs.CacheResources,
			RateLimitResources: obs.RateLimitResources,
			Buffer:             obs.Buffer,
		},
	}
}

// DFCType represents the type of dataflow component configuration.
type DFCType string

const (
	// DFCTypeRead represents a read dataflow component.
	DFCTypeRead DFCType = "read"
	// DFCTypeWrite represents a write dataflow component.
	DFCTypeWrite DFCType = "write"
	// DFCTypeBoth represents both read and write dataflow components being updated simultaneously.
	DFCTypeBoth DFCType = "both"
	// DFCTypeEmpty represents no dataflow component (connection/location update only).
	DFCTypeEmpty DFCType = "empty"
)

// String returns the string representation of the DFCType.
func (d DFCType) String() string {
	return string(d)
}

// IsValid checks if the DFCType has a valid value.
func (d DFCType) IsValid() bool {
	switch d {
	case DFCTypeRead, DFCTypeWrite, DFCTypeBoth, DFCTypeEmpty:
		return true
	default:
		return false
	}
}

// flowName maps a DFCType to the user-facing noun used in error messages shown
// in the Management Console. DFC is a legacy internal term; the UI calls these
// "flow config".
func (d DFCType) flowName() string {
	switch d {
	case DFCTypeRead:
		return "read flow config"
	case DFCTypeWrite:
		return "write flow config"
	default:
		return d.String() + " flow config"
	}
}

func (d DFCType) includesRead() bool {
	return d == DFCTypeRead || d == DFCTypeBoth
}

func (d DFCType) includesWrite() bool {
	return d == DFCTypeWrite || d == DFCTypeBoth
}

// dfcTypeFromPresence returns a DFCType based on boolean flags for read/write presence.
func dfcTypeFromPresence(read, write bool) DFCType {
	switch {
	case read && write:
		return DFCTypeBoth
	case read:
		return DFCTypeRead
	case write:
		return DFCTypeWrite
	default:
		return DFCTypeEmpty
	}
}

// rolloutTimeoutSentryEvent names the Sentry event for a bridge rollout that timed
// out, or returns "" when the user must fix the cause: their templates render to
// invalid YAML, a scan found the device unreachable while the bridge waited for its
// connection, or an invalid write flow config is all that degrades the bridge.
// connectionErr is why the last check could not render the bridge's connection;
// the bridge's state cannot explain it. A config umh-core failed to read, any other
// render failure, a missing scan and each last FSM state get their own event.
//
// Only the connection states wait for a scan of the device. In any other state, an
// unreachable device does not explain the timeout, and a missing scan is expected:
// admission, for example, holds a bridge back before it is ever scanned.
func rolloutTimeoutSentryEvent(eventPrefix, lastState string, connectionErr error, deviceUnreachable, notScanned, writeFlowConfigErrorOnly bool) string {
	waitingForScan := lastState == protocolconverter.OperationalStateStartingConnection ||
		lastState == protocolconverter.OperationalStateDegradedConnection

	switch {
	case errors.Is(connectionErr, errConfigRead):
		return eventPrefix + "_read_config_failed"
	case invalidUserYAML(connectionErr):
		return ""
	case connectionErr != nil:
		return eventPrefix + "_render_failed"
	case waitingForScan && deviceUnreachable:
		return ""
	case waitingForScan && notScanned:
		return eventPrefix + "_timeout_connection_not_scanned"
	case writeFlowConfigErrorOnly && lastState == protocolconverter.OperationalStateDegradedDFC:
		return ""
	case lastState == "":
		return eventPrefix + "_timeout_not_observed"
	}

	return eventPrefix + "_timeout_in_" + lastState
}

// invalidUserYAML reports whether err is the user's templates rendering to invalid
// YAML. It is the only render failure proven to be the user's to fix: the others
// come from a config umh-core failed to read, or from umh-core itself.
func invalidUserYAML(err error) bool {
	var tre *config.TemplateRenderError

	return errors.As(err, &tre)
}

// onlyWriteFlowConfigFails reports whether an invalid write flow config is all that
// keeps the bridge from running: its read flow runs, the user stopped it, or it has
// no config. A read flow that should run but does not is not explained by the write
// flow's config.
func onlyWriteFlowConfigFails(spec protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec, pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) bool {
	readRuns := isDFCHealthy(pcSnapshot.ServiceInfo.DataflowComponentReadFSMState)
	readStoppedByUser := spec.ReadDFCDesiredState == protocolconverterserviceconfig.DFCDesiredStateStopped
	readHasConfig := len(spec.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input) > 0

	return pcSnapshot.ServiceInfo.WriteFlowConfigError && (readRuns || readStoppedByUser || !readHasConfig)
}
