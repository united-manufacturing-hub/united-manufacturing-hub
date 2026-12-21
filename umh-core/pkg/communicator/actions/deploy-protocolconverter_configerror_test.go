// Copyright 2026 UMH Systems GmbH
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

package actions_test

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/actions"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/encoding"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	benthosfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/benthos"
	dfcfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/dataflowcomponent"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/protocolconverter"
	fsmv2nmap "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsmv2/nmap"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	benthossvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
	dfcsvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/dataflowcomponent"
	protocolconvertersvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

var _ = Describe("DeployProtocolConverter with a benthos config error", func() {
	const (
		bridgeName   = "historian_pump"
		awaitTimeout = 1 * time.Second
	)

	var (
		mockCfg      *config.MockConfigManager
		sentryEvents *recordingFSMLogger
		snapMgr      *fsm.SnapshotManager
		outbound     chan *models.UMHMessage
		msgs         []*models.UMHMessage
		mu           sync.Mutex
	)

	writeFlowPayload := map[string]any{
		"name":       bridgeName,
		"connection": map[string]any{"ip": "pgbouncer", "port": uint32(5432)},
		"location":   map[int]string{0: "enterprise"},
		"writeDFC": map[string]any{
			"destination": map[string]any{"protocol": "historian"},
			"source":      map[string]any{"topics": "umh.v1.enterprise.*"},
		},
	}

	bothFlowsPayload := map[string]any{
		"name":       bridgeName,
		"connection": map[string]any{"ip": "pgbouncer", "port": uint32(5432)},
		"location":   map[int]string{0: "enterprise"},
		"readDFC": map[string]any{
			"inputs": map[string]any{
				"type": "generate",
				"data": "generate:\n  count: 0\n  interval: 1s\n  mapping: root = \"hello world\"\n",
			},
			"pipeline": map[string]any{
				"processors": map[string]any{
					"0": map[string]any{
						"type": "tag_processor",
						"data": "tag_processor:\n  defaults: |\n    msg.meta.location_path = \"probe\";\n    msg.meta.data_contract = \"_raw\";\n    return msg;\n",
					},
				},
			},
		},
		"writeDFC": writeFlowPayload["writeDFC"],
	}

	logEntries := func(logLines []string) []s6.LogEntry {
		logs := make([]s6.LogEntry, 0, len(logLines))
		for _, line := range logLines {
			logs = append(logs, s6.LogEntry{Timestamp: time.Now().Add(time.Minute), Content: line})
		}

		return logs
	}

	flowObservedState := func(logLines []string) dfcfsm.DataflowComponentObservedState {
		return dfcfsm.DataflowComponentObservedState{
			ServiceInfo: dfcsvc.ServiceInfo{
				BenthosObservedState: benthosfsm.BenthosObservedState{
					ServiceInfo: benthossvc.ServiceInfo{
						BenthosStatus: benthossvc.BenthosStatus{BenthosLogs: logEntries(logLines)},
					},
				},
			},
		}
	}

	publishBridge := func(state string, info protocolconvertersvc.ServiceInfo) {
		snapMgr.UpdateSnapshot(&fsm.SystemSnapshot{
			Managers: map[string]fsm.ManagerSnapshot{
				constants.ProtocolConverterManagerName: &actions.MockManagerSnapshot{
					Instances: map[string]*fsm.FSMInstanceSnapshot{
						bridgeName: {
							ID:                bridgeName,
							CurrentState:      state,
							DesiredState:      protocolconverter.OperationalStateActive,
							LastObservedState: &protocolconverter.ProtocolConverterObservedStateSnapshot{ServiceInfo: info},
						},
					},
				},
			},
		})
	}

	publishFlowLogs := func(readLogLines []string, writeLogLines []string) {
		publishBridge(protocolconverter.OperationalStateStartingDFC, protocolconvertersvc.ServiceInfo{
			DataflowComponentReadFSMState:       dfcfsm.OperationalStateStarting,
			DataflowComponentReadObservedState:  flowObservedState(readLogLines),
			DataflowComponentWriteFSMState:      dfcfsm.OperationalStateStarting,
			DataflowComponentWriteObservedState: flowObservedState(writeLogLines),
		})
	}

	publishStartingConnection := func(lastScan *fsmv2nmap.NmapScanResult) {
		var info protocolconvertersvc.ServiceInfo

		info.ConnectionObservedState.ServiceInfo.NmapObservedState.ServiceInfo.NmapStatus.LastScan = lastScan
		publishBridge(protocolconverter.OperationalStateStartingConnection, info)
	}

	publishWriteFlowLogs := func(logLines ...string) {
		publishFlowLogs(nil, logLines)
	}

	deployPayload := func(payload map[string]any) (time.Duration, error) {
		action := actions.NewDeployProtocolConverterAction("probe@example.com", uuid.New(), uuid.New(), outbound, mockCfg, snapMgr)
		action.SetFSMLogger(sentryEvents)
		action.SetTickInterval(100 * time.Millisecond)
		action.SetAwaitTimeout(awaitTimeout)
		Expect(action.Parse(payload)).To(Succeed())
		Expect(action.Validate()).To(Succeed())

		start := time.Now()
		_, _, err := action.Execute()

		return time.Since(start), err
	}

	deploy := func() (time.Duration, error) {
		return deployPayload(writeFlowPayload)
	}

	replies := func() []string {
		previousCount := -1

		Eventually(func() bool {
			mu.Lock()
			count := len(msgs)
			mu.Unlock()

			settled := count == previousCount
			previousCount = count

			return settled
		}, "3s", "50ms").Should(BeTrue())

		mu.Lock()
		defer mu.Unlock()

		decoded := make([]string, 0, len(msgs))
		for _, message := range msgs {
			decodedMessage, decodeErr := encoding.DecodeMessageFromUMHInstanceToUser(message.Content)
			if decodeErr != nil {
				continue
			}

			decoded = append(decoded, fmt.Sprintf("%v", decodedMessage.Payload))
		}

		return decoded
	}

	deployedBridge := func() config.ProtocolConverterConfig {
		Expect(mockCfg.Config.ProtocolConverter).To(HaveLen(1))

		return mockCfg.Config.ProtocolConverter[0]
	}

	writeFlowDesiredState := func() string {
		return deployedBridge().ProtocolConverterServiceConfig.WriteDFCDesiredState
	}

	readFlowDesiredState := func() string {
		return deployedBridge().ProtocolConverterServiceConfig.ReadDFCDesiredState
	}

	BeforeEach(func() {
		outbound = make(chan *models.UMHMessage, 200)

		mu.Lock()
		msgs = nil
		mu.Unlock()

		mockCfg = config.NewMockConfigManager().WithConfig(config.FullConfig{
			Agent: config.AgentConfig{MetricsPort: 8080},
		})
		snapMgr = fsm.NewSnapshotManager()
		sentryEvents = &recordingFSMLogger{}

		go actions.ConsumeOutboundMessages(outbound, &msgs, &mu, false)
	})

	AfterEach(func() { close(outbound) })

	It("fails before the timeout with the lint message", func() {
		publishWriteFlowLogs(startupLine, lintErrorLine)

		elapsed, err := deploy()

		Expect(err).To(MatchError(ContainSubstring(lintErrorText)))
		Expect(elapsed).To(BeNumerically("<", awaitTimeout))
		Expect(replies()).To(ContainElement(ContainSubstring(models.ErrConfigFileInvalid)))
	})

	It("shows the benthos log lines in the action output", func() {
		publishWriteFlowLogs(startupLine, lintErrorLine)

		_, _ = deploy()

		Expect(replies()).To(ContainElement(ContainSubstring(startupLine)))
	})

	It("keeps the bridge and stops the failing write flow", func() {
		publishWriteFlowLogs(lintErrorLine)

		_, _ = deploy()

		Expect(writeFlowDesiredState()).To(Equal(dfcfsm.OperationalStateStopped))
	})

	It("stops only the flow whose logs hold the config error", func() {
		publishFlowLogs([]string{startupLine}, []string{lintErrorLine})

		_, err := deployPayload(bothFlowsPayload)

		Expect(err).To(MatchError(ContainSubstring(lintErrorText)))
		Expect(writeFlowDesiredState()).To(Equal(dfcfsm.OperationalStateStopped))
		Expect(readFlowDesiredState()).NotTo(Equal(dfcfsm.OperationalStateStopped))
	})

	It("stops only the read flow when its logs hold the config error", func() {
		publishFlowLogs([]string{lintErrorLine}, []string{startupLine})

		_, err := deployPayload(bothFlowsPayload)

		Expect(err).To(MatchError(ContainSubstring(lintErrorText)))
		Expect(readFlowDesiredState()).To(Equal(dfcfsm.OperationalStateStopped))
		Expect(writeFlowDesiredState()).NotTo(Equal(dfcfsm.OperationalStateStopped))
	})

	It("names the errors of both flows when both are rejected", func() {
		publishFlowLogs([]string{lintErrorLine}, []string{inferErrorLine})

		_, err := deployPayload(bothFlowsPayload)

		Expect(err).To(MatchError(ContainSubstring(lintErrorText)))
		Expect(err).To(MatchError(ContainSubstring(inferErrorText)))
	})

	It("reports a config error once, as a warning, to Sentry", func() {
		publishWriteFlowLogs(lintErrorLine)

		_, _ = deploy()

		// umh-core generates part of the linted config
		Expect(sentryEvents.eventNames()).To(ConsistOf("deploy_protocol_converter_config_error"))
		Expect(sentryEvents.eventsNamed("deploy_protocol_converter_config_error")[0].warning).To(BeTrue())
	})

	It("reports a payload the Management Console built wrong to Sentry", func() {
		action := actions.NewDeployProtocolConverterAction("probe@example.com", uuid.New(), uuid.New(), outbound, mockCfg, snapMgr)
		action.SetFSMLogger(sentryEvents)

		Expect(action.Parse(map[string]any{"name": 5})).NotTo(Succeed())
		Expect(action.Parse(map[string]any{"name": bridgeName})).To(Succeed())
		Expect(action.Validate()).To(MatchError("missing required field Connection.IP"))
		Expect(sentryEvents.eventNames()).To(ConsistOf("deploy_protocol_converter_parse_failed", "deploy_protocol_converter_missing_field"))
	})

	It("waits for the timeout when the logs hold no config error", func() {
		publishWriteFlowLogs(startupLine, constructorErrorLine)

		elapsed, err := deploy()

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).NotTo(ContainSubstring(lintErrorText))
		Expect(elapsed).To(BeNumerically(">=", awaitTimeout))
	})

	It("reports a bridge stuck waiting for its first scan to Sentry", func() {
		publishStartingConnection(nil)

		_, err := deploy()

		Expect(err).To(HaveOccurred())
		Expect(sentryEvents.eventNames()).To(ConsistOf("deploy_protocol_converter_timeout_connection_not_scanned"))
	})

	It("does not report a device the scan found unreachable to Sentry", func() {
		publishStartingConnection(&fsmv2nmap.NmapScanResult{
			Timestamp:  time.Now().Add(time.Minute),
			PortResult: fsmv2nmap.PortResult{State: string(fsmv2nmap.PortStateClosed)},
		})

		_, err := deploy()

		Expect(err).To(HaveOccurred())
		Expect(sentryEvents.eventNames()).To(BeEmpty())
	})

	It("reports a config it cannot read to Sentry", func() {
		mockCfg.WithConfigError(errors.New("disk unreadable"))

		_, err := deploy()

		Expect(err).To(MatchError(ContainSubstring("Failed to read current config")))
		Expect(sentryEvents.eventNames()).To(ConsistOf("deploy_protocol_converter_read_config_failed"))
	})
})
