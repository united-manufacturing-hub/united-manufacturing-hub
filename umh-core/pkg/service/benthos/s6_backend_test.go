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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/benthosserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	s6fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/serviceregistry"
)

var _ = Describe("S6 backend", func() {
	It("is FSMv1's S6Manager when no option sets one", func() {
		service := NewDefaultBenthosService("default-backend")

		Expect(service.s6Manager).NotTo(BeNil())
		Expect(service.s6Manager).To(BeAssignableToTypeOf(&s6fsm.S6Manager{}))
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
