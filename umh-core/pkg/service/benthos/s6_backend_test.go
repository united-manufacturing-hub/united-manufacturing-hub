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

package benthos

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/benthosserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	benthos_monitor_fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/benthos_monitor"
	s6fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/s6"
	benthos_monitor_service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos_monitor"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/serviceregistry"
)

// recordingS6Backend records each call the benthos service makes to its s6
// backend, as "<method> <service name>".
type recordingS6Backend struct {
	calls []string
}

func (b *recordingS6Backend) Reconcile(ctx context.Context, snapshot fsm.SystemSnapshot, services serviceregistry.Provider) (error, bool) {
	b.calls = append(b.calls, "Reconcile")

	return nil, true
}

func (b *recordingS6Backend) GetInstance(name string) (fsm.FSMInstance, bool) {
	b.calls = append(b.calls, "GetInstance "+name)

	return nil, true
}

func (b *recordingS6Backend) GetLastObservedState(serviceName string) (fsm.ObservedState, error) {
	b.calls = append(b.calls, "GetLastObservedState "+serviceName)

	return s6fsm.S6ObservedState{}, nil
}

func (b *recordingS6Backend) GetCurrentFSMState(serviceName string) (string, error) {
	b.calls = append(b.calls, "GetCurrentFSMState "+serviceName)

	return s6fsm.OperationalStateRunning, nil
}

var _ = Describe("S6 backend", func() {
	It("is FSMv1's S6Manager when no option sets one", func() {
		service := NewDefaultBenthosService("default-backend")

		Expect(service.s6Manager).NotTo(BeNil())
		Expect(service.s6Manager).To(BeAssignableToTypeOf(&s6fsm.S6Manager{}))
	})

	It("is the backend given to WithS6Manager", func() {
		const benthosName = "recorded-backend"

		backend := &recordingS6Backend{}
		s6Service := s6service.NewMockService()
		s6Service.GetLogsError = s6service.ErrServiceNotExist
		monitorManager := benthos_monitor_fsm.NewBenthosMonitorManagerWithMockedService(
			"benthos-"+benthosName, *benthos_monitor_service.NewMockBenthosMonitorService())
		service := NewDefaultBenthosService(benthosName,
			WithS6Manager(backend),
			WithS6Service(s6Service),
			WithMonitorManager(monitorManager),
		)
		services := serviceregistry.NewMockRegistry()
		s6ServiceName := service.GetS6ServiceName(benthosName)

		_, statusErr := service.Status(context.Background(), services, benthosName, 4195, 0, time.Now())
		Expect(statusErr).To(MatchError(ErrServiceNotExist))

		_, _ = service.ReconcileManager(context.Background(), services, fsm.SystemSnapshot{})

		Expect(backend.calls).To(Equal([]string{
			"GetInstance " + s6ServiceName,
			"GetLastObservedState " + s6ServiceName,
			"GetCurrentFSMState " + s6ServiceName,
			"Reconcile",
		}))
	})

	Context("given a nil *s6fsm.S6Manager", func() {
		const benthosName = "nil-backend"

		var service *BenthosService

		BeforeEach(func() {
			var nilManager *s6fsm.S6Manager
			service = NewDefaultBenthosService(benthosName, WithS6Manager(nilManager))
		})

		It("refuses to add a Benthos instance", func() {
			benthosConfig := &benthosserviceconfig.BenthosServiceConfig{MetricsPort: 4195}

			err := service.AddBenthosToS6Manager(context.Background(), filesystem.NewMockFileSystem(), benthosConfig, benthosName)

			Expect(err).To(HaveOccurred())
		})

		It("returns an error from ReconcileManager instead of panicking", func() {
			var err error

			Expect(func() {
				err, _ = service.ReconcileManager(context.Background(), serviceregistry.NewMockRegistry(), fsm.SystemSnapshot{})
			}).NotTo(Panic())
			Expect(err).To(HaveOccurred())
		})
	})
})
