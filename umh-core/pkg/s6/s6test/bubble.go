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

package s6test

import (
	"testing"
	"testing/synctest"

	"github.com/onsi/ginkgo/v2"
)

// InBubble runs body in a testing/synctest bubble, in which time.Now and
// time.Sleep use a fake clock. A Ginkgo spec calls it with the t that its
// suite passes to RunSpecs.
func InBubble(t *testing.T, body func()) {
	t.Helper()

	synctest.Test(t, func(*testing.T) {
		// without it a failed Expect ends the test binary: the bubble runs
		// body on its own goroutine
		defer ginkgo.GinkgoRecover()

		body()
	})
}
