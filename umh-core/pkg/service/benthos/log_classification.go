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
	"regexp"
	"strings"

	"github.com/united-manufacturing-hub/benthos-umh/pkg/umh/errclass/errfield"
)

// benthosLogRe extracts the level and msg of a warning or error line. It has
// no ^ anchor because redpanda-connect lines may start with a time= field.
var benthosLogRe = regexp.MustCompile(`level=(error|warning)\s+msg=(.+)`)

// critWarnSubstrings make an untagged warning degrade the instance.
var critWarnSubstrings = [...]string{"failed to", "connection lost", "unable to"}

// ClassifyLogLine reports whether a benthos log line degrades the instance,
// and the error_kind and error_owner of a warning or error line (empty when
// the line is untagged). A line degrades on a startup failure, at level
// error, or as a warning without error_kind whose msg contains one of
// critWarnSubstrings.
func ClassifyLogLine(content string) (degrades bool, errorKind string, errorOwner errfield.Owner) {
	switch {
	case strings.HasPrefix(content, "configuration file read error:"),
		strings.HasPrefix(content, "failed to create logger:"),
		strings.HasPrefix(content, "Config lint error:"):
		return true, "", ""
	}

	m := benthosLogRe.FindStringSubmatch(content)
	if m == nil {
		return false, "", ""
	}

	level, msg := m[1], m[2]
	errorKind, errorOwner = errfield.Parse(content)

	switch {
	case level == "error":
		return true, errorKind, errorOwner
	case errorKind != "":
		return false, errorKind, errorOwner
	}

	for _, sub := range critWarnSubstrings {
		if strings.Contains(msg, sub) {
			return true, "", ""
		}
	}

	return false, "", ""
}
