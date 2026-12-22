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

package generator_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/generator"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/tools/watchdog"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/topicbrowser"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/container"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/container_monitor"
	"go.uber.org/zap"
)

var _ = Describe("Status message hardware ID", func() {
	It("checks that the hardware ID the collector was given reaches the container part of the status message", func() {
		const hardwareID = "hardware-id-read-at-startup"

		logger := zap.NewNop().Sugar()

		snapshotManager := fsm.NewSnapshotManager()
		snapshotManager.UpdateSnapshot(&fsm.SystemSnapshot{
			SnapshotTime: time.Now(),
			Managers: map[string]fsm.ManagerSnapshot{
				constants.ContainerManagerName: &fsm.BaseManagerSnapshot{
					Name: constants.ContainerManagerName,
					Instances: map[string]*fsm.FSMInstanceSnapshot{
						constants.CoreInstanceName: {
							ID:           constants.CoreInstanceName,
							CurrentState: "active",
							DesiredState: "active",
							LastObservedState: &container.ContainerObservedStateSnapshot{
								ServiceInfoSnapshot: container_monitor.ServiceInfo{OverallHealth: models.Active},
							},
						},
					},
				},
			},
		})

		collector := generator.NewStatusCollector(
			&watchdog.Watchdog{},
			snapshotManager,
			config.NewMockConfigManager(),
			logger,
			topicbrowser.NewTopicBrowserCommunicator(logger),
			nil, // featureUsage
			func() int { return 1 },
			nil, // status
			hardwareID,
		)

		status := collector.GenerateStatusMessage(context.Background(), true)
		Expect(status).NotTo(BeNil())

		Expect(status.Core.Container.Hwid).To(Equal(hardwareID),
			"the collector must forward the hardware ID it was given to the container part")
	})
})
