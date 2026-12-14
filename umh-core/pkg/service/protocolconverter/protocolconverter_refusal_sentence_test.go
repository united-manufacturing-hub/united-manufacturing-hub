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

package protocolconverter_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/bridgeadmission"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/cpuhealth"
	pkgfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/container"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/memoryhealth"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/resourcehealth"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/container_monitor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter"
)

const (
	fullCPUReport    = "CPU limited\nThis instance hit its CPU limit.\nTechnical Details:\nThrottling 15% (recovers below 3%)."
	fullMemoryReport = "Memory running near its limit\nThis instance averaged 93% of its 2.0 GiB memory limit.\nTechnical Details:\nInstance memory 93% of 2.0 GiB limit (recovers below 75%)."
	shortCPUMessage  = "CPU worker has never observed; no measurement to judge"
	legacyMemory     = "Memory utilization critical"
)

var (
	throttledCPU = resourcehealth.Verdict{State: resourcehealth.StateDegraded, Causes: []resourcehealth.Cause{{Kind: cpuhealth.CauseKindThrottling}}}
	cpuDetails   = cpuhealth.Details{CapacityCores: 4}
	fullLimit    = resourcehealth.Verdict{State: resourcehealth.StateDegraded, Causes: []resourcehealth.Cause{{Kind: memoryhealth.CauseKindContainerLimitFull}}}
)

func admitWith(info container_monitor.ServiceInfo) bridgeadmission.Decision {
	snapshot := pkgfsm.SystemSnapshot{
		Managers: map[string]pkgfsm.ManagerSnapshot{
			constants.ContainerManagerName: &MockManagerSnapshot{
				Instances: map[string]*pkgfsm.FSMInstanceSnapshot{
					constants.CoreInstanceName: {
						ID:                constants.CoreInstanceName,
						CurrentState:      "active",
						DesiredState:      "active",
						LastObservedState: &container.ContainerObservedStateSnapshot{ServiceInfoSnapshot: info},
					},
				},
			},
		},
		CurrentConfig: config.FullConfig{Agent: config.AgentConfig{EnableResourceLimitBlocking: true}},
	}

	return protocolconverter.NewDefaultProtocolConverterService("test").BridgeAdmission(snapshot, "new-bridge")
}

func degradedCPU(cpu *models.CPU) container_monitor.ServiceInfo {
	return container_monitor.ServiceInfo{
		OverallHealth: models.Degraded, CPUHealth: models.Degraded, MemoryHealth: models.Active, DiskHealth: models.Active,
		CPU: cpu,
	}
}

func degradedMemory(memory *models.Memory) container_monitor.ServiceInfo {
	return container_monitor.ServiceInfo{
		OverallHealth: models.Degraded, CPUHealth: models.Active, MemoryHealth: models.Degraded, DiskHealth: models.Active,
		CPU:    &models.CPU{CPUHealth: &models.CPUHealth{Details: cpuDetails}},
		Memory: memory,
	}
}

var _ = Describe("BridgeAdmission refusal sentence", func() {
	It("gives the CPU verdict's one-sentence reason instead of the health report", func() {
		decision := admitWith(degradedCPU(&models.CPU{
			Health:    &models.Health{Message: fullCPUReport, Category: models.Degraded},
			CPUHealth: &models.CPUHealth{Verdict: throttledCPU, Details: cpuDetails},
		}))

		Expect(decision.Cause).To(Equal(bridgeadmission.CPU))
		Expect(decision.Reason).To(Equal("Cannot start a new bridge: " + cpuhealth.BlockReason(throttledCPU.Causes, cpuDetails)))
		Expect(decision.Detail).To(Equal(cpuhealth.BlockReason(throttledCPU.Causes, cpuDetails)))
		Expect(decision.Message()).NotTo(ContainSubstring(fullCPUReport))
	})

	It("gives the memory verdict's one-sentence reason instead of the health report", func() {
		decision := admitWith(degradedMemory(&models.Memory{
			Health:       &models.Health{Message: fullMemoryReport, Category: models.Degraded},
			MemoryHealth: &models.MemoryHealth{Verdict: fullLimit},
		}))

		Expect(decision.Cause).To(Equal(bridgeadmission.Memory))
		Expect(decision.Reason).To(Equal("Cannot start a new bridge: " + memoryhealth.BlockReason(fullLimit.Causes)))
		Expect(decision.Detail).To(Equal(memoryhealth.BlockReason(fullLimit.Causes)))
		Expect(decision.Message()).NotTo(ContainSubstring(fullMemoryReport))
	})

	It("keeps the CPU message when no degraded verdict was measured", func() {
		decision := admitWith(degradedCPU(&models.CPU{
			Health: &models.Health{Message: shortCPUMessage, Category: models.Degraded},
		}))

		Expect(decision.Reason).To(Equal("CPU degraded: " + shortCPUMessage))
	})

	It("keeps the memory message when the measured verdict is not degraded", func() {
		decision := admitWith(degradedMemory(&models.Memory{
			Health:       &models.Health{Message: legacyMemory, Category: models.Degraded},
			MemoryHealth: &models.MemoryHealth{Verdict: resourcehealth.Verdict{State: resourcehealth.StateHealthy}},
		}))

		Expect(decision.Reason).To(Equal("Memory degraded: " + legacyMemory))
	})

	It("keeps the legacy memory message, which carries no verdict", func() {
		decision := admitWith(degradedMemory(&models.Memory{
			Health: &models.Health{Message: legacyMemory, Category: models.Degraded},
		}))

		Expect(decision.Reason).To(Equal("Memory degraded: " + legacyMemory))
	})
})
