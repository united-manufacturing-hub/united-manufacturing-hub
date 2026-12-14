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

// This file exposes unexported seams of the actions package to the external
// actions_test package. It is compiled into test binaries only.

package actions

import (
	"time"

	"go.uber.org/zap"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

// SetTickInterval overrides the awaitRollout poll interval so specs do not
// wait on the 1s production ticker.
func (a *EditProtocolConverterAction) SetTickInterval(d time.Duration) {
	a.tickInterval = d
}

// SetAwaitTimeout overrides the awaitRollout overall timeout so timeout-path
// specs do not wait the full 30s.
func (a *EditProtocolConverterAction) SetAwaitTimeout(d time.Duration) {
	a.awaitTimeout = d
}

// SetFSMLogger replaces the action's FSMLogger so specs can record which
// Sentry events fire and what fields they carry.
func (a *EditProtocolConverterAction) SetFSMLogger(l deps.FSMLogger) {
	a.fsmLogger = l
}

// CompareProtocolConverterDFCConfig exposes compareProtocolConverterDFCConfig
// so specs can pin the lastRenderErr lifecycle without wall-clock ticks.
func (a *EditProtocolConverterAction) CompareProtocolConverterDFCConfig(pcSnapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) (bool, error) {
	return a.compareProtocolConverterDFCConfig(pcSnapshot)
}

// LastRenderErr exposes the sticky render error captured for the timeout
// message.
func (a *EditProtocolConverterAction) LastRenderErr() error {
	return a.lastRenderErr
}

// SetTickInterval overrides the deploy wait's poll interval so specs do not
// wait on the 1s production ticker.
func (a *DeployProtocolConverterAction) SetTickInterval(d time.Duration) {
	a.tickInterval = d
}

// SetAwaitTimeout overrides the deploy wait's timeout so timeout-path specs
// do not wait the full 30s.
func (a *DeployProtocolConverterAction) SetAwaitTimeout(d time.Duration) {
	a.awaitTimeout = d
}

// FindBenthosConfigError exposes findBenthosConfigError to the specs.
func FindBenthosConfigError(logs []s6.LogEntry, since time.Time) (string, bool) {
	return findBenthosConfigError(logs, since)
}

// EditedFlowLogs exposes editedFlowLogs to the specs.
func EditedFlowLogs(dfcType DFCType, snapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) ([]s6.LogEntry, []s6.LogEntry) {
	return editedFlowLogs(dfcType, snapshot)
}

// ReadEditOnBridgeDegradedByWriteFlow exposes readEditOnBridgeDegradedByWriteFlow to the specs.
func ReadEditOnBridgeDegradedByWriteFlow(dfcType DFCType, readDFCState string, pcState string, snapshot *protocolconverter.ProtocolConverterObservedStateSnapshot) bool {
	return readEditOnBridgeDegradedByWriteFlow(dfcType, readDFCState, pcState, snapshot)
}

// SetFSMLogger replaces the action's FSMLogger so specs can record which
// Sentry events fire.
func (a *DeployProtocolConverterAction) SetFSMLogger(l deps.FSMLogger) {
	a.fsmLogger = l
}

// ConnectionInfoFromSpec exposes connectionInfoFromSpec to the specs.
func ConnectionInfoFromSpec(spec protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec, logger *zap.SugaredLogger) (string, uint32) {
	ip, port, _ := connectionInfoFromSpec(spec, logger)

	return ip, port
}
