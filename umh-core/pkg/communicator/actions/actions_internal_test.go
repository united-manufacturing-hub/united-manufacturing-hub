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
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/connectionserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/dataflowcomponent"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// TestFSMLoggerWiring is the load-bearing red gate for ENG-4959.
//
// It pins the invariant that every action constructed by the production switch
// receives a non-nil fsmLogger. The PR #2546 regression omitted the fsmLogger
// field from the EditProtocolConverter and DeployProtocolConverter struct
// literals; any call into the resulting nil interface panics at runtime
// (SIGSEGV nil pointer dereference at offset 0x30 — the itab.fun method
// pointer).
//
// We assert at construction time via reflection because the bug manifests on
// the production switch path (newActionFromPayload), not via the
// New…Action(…) constructors that unit tests typically exercise — the
// constructors wire the field correctly. Reading the unexported field is
// permitted here because this test is in the same package.
func TestFSMLoggerWiring(t *testing.T) {
	log := logger.For(logger.ComponentCommunicator)
	fsmLogger := deps.NewFSMLogger(log)

	build := func(actionType models.ActionType) Action {
		return newActionFromPayload(
			uuid.New(),
			models.ActionMessagePayload{ActionType: actionType, ActionUUID: uuid.New()},
			"user@example.com",
			make(chan *models.UMHMessage, 1),
			nil,
			nil,
			log,
			fsmLogger,
		)
	}

	// T1.1 — EditProtocolConverter
	t.Run("EditProtocolConverter has non-nil fsmLogger", func(t *testing.T) {
		action := build(models.EditProtocolConverter)

		if action == nil {
			t.Fatalf("expected non-nil action for EditProtocolConverter")
		}

		assertFSMLoggerWired(t, action)
	})

	// T1.2 — DeployProtocolConverter
	t.Run("DeployProtocolConverter has non-nil fsmLogger", func(t *testing.T) {
		action := build(models.DeployProtocolConverter)

		if action == nil {
			t.Fatalf("expected non-nil action for DeployProtocolConverter")
		}

		assertFSMLoggerWired(t, action)
	})

	// T1.3 — forward-looking sweep: any future action that adds an fsmLogger
	// field must wire it too. Today, only EditProtocolConverter and
	// DeployProtocolConverter expose the field; the sweep catches regressions
	// the next time a PR adds the field to a new action type.
	t.Run("all action types with fsmLogger field receive a non-nil value", func(t *testing.T) {
		for _, at := range allKnownActionTypes() {
			t.Run(string(at), func(t *testing.T) {
				action := build(at)
				if action == nil {
					// Unknown / unsupported in this test catalog; skip.
					return
				}

				if !hasFSMLoggerField(action) {
					return
				}

				assertFSMLoggerWired(t, action)
			})
		}
	})
}

// hasFSMLoggerField reports whether the action struct exposes a field literally
// named "fsmLogger" (the field added by PR #2546).
func hasFSMLoggerField(action Action) bool {
	v := reflect.ValueOf(action)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return false
	}

	return v.FieldByName("fsmLogger").IsValid()
}

// assertFSMLoggerWired fails the test if the action's fsmLogger field is the
// zero-value nil interface.
func assertFSMLoggerWired(t *testing.T, action Action) {
	t.Helper()

	v := reflect.ValueOf(action)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	field := v.FieldByName("fsmLogger")
	if !field.IsValid() {
		t.Fatalf("action %T has no fsmLogger field", action)
	}

	if field.Kind() != reflect.Interface {
		t.Fatalf("action %T fsmLogger is not an interface (got %s)", action, field.Kind())
	}

	if field.IsNil() {
		t.Fatalf("action %T fsmLogger is nil — production switch construction omits wire-up (ENG-4959, PR #2546 regression)", action)
	}
}

// allKnownActionTypes enumerates the action types the switch handles. Listed
// explicitly because the constants are declared per-action across the models
// package and there is no central registry. Adding a new action type to the
// switch should also add it here so the sweep keeps catching regressions.
func allKnownActionTypes() []models.ActionType {
	return []models.ActionType{
		models.EditInstance,
		models.DeployDataFlowComponent,
		models.DeleteDataFlowComponent,
		models.GetDataFlowComponent,
		models.EditDataFlowComponent,
		models.GetLogs,
		models.GetConfigFile,
		models.SetConfigFile,
		models.GetDataFlowComponentMetrics, //nolint:staticcheck // Deprecated but kept for back compat
		models.DeployProtocolConverter,
		models.EditProtocolConverter,
		models.GetProtocolConverter,
		models.GetMetrics,
		models.DeleteProtocolConverter,
		models.AddDataModel,
		models.DeleteDataModel,
		models.EditDataModel,
		models.GetDataModel,
		models.DeleteStreamProcessor,
		models.EditStreamProcessor,
		models.DeployStreamProcessor,
		models.GetStreamProcessor,
		models.TestNetworkConnection,
	}
}

func TestRolloutTimeoutSentryEvent(t *testing.T) {
	const (
		idle = protocolconverter.OperationalStateIdle
		dfc  = protocolconverter.OperationalStateDegradedDFC
		conn = protocolconverter.OperationalStateDegradedConnection
	)

	configRead := fmt.Errorf("%w for historian variables: disk unreadable", errConfigRead)
	invalidYAML := fmt.Errorf("failed to build runtime config: %w", &config.TemplateRenderError{YAMLErr: errors.New("yaml: line 3")})

	// An empty want means the timeout is the user's and is not reported. Each case
	// the user must fix is paired with a UMH cause in the same situation.
	for _, c := range []struct {
		lastState                                     string
		connectionErr                                 error
		deviceUnreachable, notScanned, writeFlowError bool
		want                                          string
	}{
		{lastState: conn, deviceUnreachable: true},
		{lastState: idle, deviceUnreachable: true, want: "edit_protocol_converter_timeout_in_idle"},
		{lastState: dfc, deviceUnreachable: true, want: "edit_protocol_converter_timeout_in_degraded_dfc"},
		{lastState: conn, notScanned: true, want: "edit_protocol_converter_timeout_connection_not_scanned"},
		{lastState: protocolconverter.OperationalStateStartingConnection, notScanned: true, want: "edit_protocol_converter_timeout_connection_not_scanned"},
		{lastState: idle, notScanned: true, want: "edit_protocol_converter_timeout_in_idle"},
		{lastState: conn, want: "edit_protocol_converter_timeout_in_degraded_connection"},
		{lastState: dfc, writeFlowError: true},
		{lastState: dfc, want: "edit_protocol_converter_timeout_in_degraded_dfc"},
		{lastState: protocolconverter.OperationalStateDegradedRedpanda, writeFlowError: true, want: "edit_protocol_converter_timeout_in_degraded_redpanda"},
		{lastState: idle, connectionErr: invalidYAML},
		{lastState: idle, connectionErr: errors.New("failed to parse template"), want: "edit_protocol_converter_render_failed"},
		{lastState: dfc, connectionErr: configRead, writeFlowError: true, want: "edit_protocol_converter_read_config_failed"},
		{lastState: conn, connectionErr: configRead, deviceUnreachable: true, want: "edit_protocol_converter_read_config_failed"},
		{want: "edit_protocol_converter_timeout_not_observed"},
	} {
		if got := rolloutTimeoutSentryEvent("edit_protocol_converter", c.lastState, c.connectionErr, c.deviceUnreachable, c.notScanned, c.writeFlowError); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

func TestOnlyWriteFlowConfigFails(t *testing.T) {
	const (
		running = dataflowcomponent.OperationalStateActive
		stopped = dataflowcomponent.OperationalStateStopped
	)

	readInput := map[string]any{"generate": map[string]any{}}

	// A read flow that should run but does not is UMH's to explain, so only the
	// last rows count the write flow's config as the whole cause.
	for _, c := range []struct {
		readDesiredState, readFSMState string
		readInput                      map[string]any
		writeFlowError                 bool
		want                           bool
	}{
		{readInput: readInput, readFSMState: running},
		{readInput: readInput, readFSMState: stopped, writeFlowError: true},
		{readInput: readInput, readFSMState: "", writeFlowError: true},
		{readInput: readInput, readDesiredState: "active", readFSMState: stopped, writeFlowError: true},
		{readInput: readInput, readFSMState: running, writeFlowError: true, want: true},
		{readInput: readInput, readDesiredState: protocolconverterserviceconfig.DFCDesiredStateStopped, readFSMState: stopped, writeFlowError: true, want: true},
		{readFSMState: "", writeFlowError: true, want: true},
	} {
		var spec protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec

		spec.ReadDFCDesiredState = c.readDesiredState
		spec.Config.DataflowComponentReadServiceConfig.BenthosConfig.Input = c.readInput

		var pcSnapshot protocolconverter.ProtocolConverterObservedStateSnapshot

		pcSnapshot.ServiceInfo.DataflowComponentReadFSMState = c.readFSMState
		pcSnapshot.ServiceInfo.WriteFlowConfigError = c.writeFlowError

		if got := onlyWriteFlowConfigFails(spec, &pcSnapshot); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

// A connection that cannot be rendered, for example because the user's read flow
// YAML is invalid, is not a missing scan.
func TestConnectionCheckWaitRenderFailureIsNotScanned(t *testing.T) {
	a := &EditProtocolConverterAction{
		configManager:         config.NewMockConfigManager(),
		systemSnapshotManager: fsm.NewSnapshotManager(),
	}

	var pcConfig config.ProtocolConverterConfig

	pcConfig.ProtocolConverterServiceConfig.Config.ConnectionServiceConfig.NmapTemplate = &connectionserviceconfig.NmapConfigTemplate{Target: "{{ .IP", Port: "502"}

	wait, notScanned, unreachable, err := a.connectionCheckWait(pcConfig, &protocolconverter.ProtocolConverterObservedStateSnapshot{})
	if wait == "" || notScanned || unreachable {
		t.Errorf("got (%q, notScanned %v, unreachable %v)", wait, notScanned, unreachable)
	}

	if err == nil || errors.Is(err, errConfigRead) {
		t.Errorf("want a template render error, got %v", err)
	}
}

// A config umh-core cannot read is marked, so the timeout reports it as UMH's.
func TestConnectionCheckWaitConfigReadFailure(t *testing.T) {
	a := &EditProtocolConverterAction{
		configManager:         config.NewMockConfigManager().WithConfigError(errors.New("disk unreadable")),
		systemSnapshotManager: fsm.NewSnapshotManager(),
	}

	_, _, _, err := a.connectionCheckWait(config.ProtocolConverterConfig{}, &protocolconverter.ProtocolConverterObservedStateSnapshot{})
	if !errors.Is(err, errConfigRead) {
		t.Errorf("want a config read error, got %v", err)
	}
}
