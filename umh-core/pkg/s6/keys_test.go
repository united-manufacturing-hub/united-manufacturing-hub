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

package s6_test

import (
	"github.com/benbjohnson/clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

type recordingOpener struct {
	identities []string
}

func (o *recordingOpener) For(identity string) s6.Library {
	o.identities = append(o.identities, identity)

	return nil
}

var _ = Describe("Dependency keys", func() {
	It("OpenerKey returns the Opener stored under it", func() {
		dependencies := map[string]any{}
		opener := &recordingOpener{}
		config.SetDependency[s6.Opener](dependencies, s6.OpenerKey, opener)

		stored, found := config.LookupDependency(dependencies, s6.OpenerKey)
		Expect(found).To(BeTrue())
		stored.For("scandir")
		Expect(opener.identities).To(Equal([]string{"scandir"}))
	})

	It("ClockKey returns the clock stored under it", func() {
		dependencies := map[string]any{}
		mock := clock.NewMock()
		config.SetDependency[clock.Clock](dependencies, s6.ClockKey, mock)

		stored, found := config.LookupDependency(dependencies, s6.ClockKey)
		Expect(found).To(BeTrue())
		Expect(stored).To(BeIdenticalTo(mock))
	})
})
