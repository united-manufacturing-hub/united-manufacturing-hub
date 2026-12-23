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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

type recordingProvider struct {
	identities []string
}

func (o *recordingProvider) Library(identity string) s6.Library {
	o.identities = append(o.identities, identity)

	return nil
}

var _ = Describe("Dependency keys", func() {
	It("LibraryProviderKey returns the LibraryProvider stored under it", func() {
		dependencies := map[string]any{}
		provider := &recordingProvider{}
		config.SetDependency[s6.LibraryProvider](dependencies, s6.LibraryProviderKey, provider)

		stored, found := config.LookupDependency(dependencies, s6.LibraryProviderKey)
		Expect(found).To(BeTrue())
		stored.Library("scandir")
		Expect(provider.identities).To(Equal([]string{"scandir"}))
	})
})
