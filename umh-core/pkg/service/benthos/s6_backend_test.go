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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	s6fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/s6"
)

var _ = Describe("S6 backend", func() {
	It("is FSMv1's S6Manager when no option sets one", func() {
		service := NewDefaultBenthosService("default-backend")

		Expect(service.s6Manager).NotTo(BeNil())
		Expect(service.s6Manager).To(BeAssignableToTypeOf(&s6fsm.S6Manager{}))
	})
})
