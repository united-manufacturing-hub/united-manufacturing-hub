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

package s6rules_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6rules"
)

// finishScriptLimit is s6's default timeout-finish: s6 kills a finish script
// that runs longer.
// https://skarnet.org/software/s6/servicedir.html
const finishScriptLimit = 5 * time.Second

var _ = Describe("The default limits", func() {
	It("give s6 time to kill the process and end the finish script before the stop limit", func() {
		Expect(s6rules.DefaultStopLimit).To(BeNumerically(">", s6rules.DefaultTimeoutKill+finishScriptLimit))
	})
})
