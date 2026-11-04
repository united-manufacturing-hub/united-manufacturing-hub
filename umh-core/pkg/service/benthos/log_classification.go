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
)

// Values of the error_owner field that benthos-umh plugins write into their
// warning and error log lines. The plugin decides the owner; umh-core only
// reads it.
const (
	// errorOwnerUMH marks an error that only UMH can fix.
	errorOwnerUMH = "umh"
	// errorOwnerUser marks an error whose cause is outside UMH's code
	// (configuration, device state, network). The user can fix it, or it
	// recovers by itself.
	errorOwnerUser = "user"
	// ErrorOwnerUnknown marks an error the plugin could not classify.
	ErrorOwnerUnknown = "unknown"
)

// benthosLogRe extracts the level and msg of a warning or error line. It has
// no ^ anchor because redpanda-connect lines may start with a time= field.
var benthosLogRe = regexp.MustCompile(`level=(error|warning)\s+msg=(.+)`)

// The fields appear as logfmt fields or inside the quoted msg of a Benthos
// connect error. A value must end at a field, quote or bracket boundary, so
// `ads::foo-bar` is not read as `ads::foo`.
var (
	errorKindRe  = regexp.MustCompile(`error_kind="?([a-z][a-z0-9_]*(?:::[a-z][a-z0-9_]*)+)(?:[\s"\\\]]|$)`)
	errorOwnerRe = regexp.MustCompile(`error_owner="?(` + errorOwnerUMH + `|` + errorOwnerUser + `|` + ErrorOwnerUnknown + `)(?:[\s"\\\]]|$)`)
)

// critWarnSubstrings make an untagged warning degrade the instance.
var critWarnSubstrings = [...]string{"failed to", "connection lost", "unable to"}

// parseErrorFields extracts the error_kind and error_owner fields from a
// benthos log line. It returns empty strings when the line carries no valid
// error_kind. A valid error_kind without a valid error_owner counts as
// ErrorOwnerUnknown.
func parseErrorFields(line string) (errorKind, errorOwner string) {
	// Most lines carry no fields; skip the regex for them.
	if !strings.Contains(line, "error_kind=") {
		return "", ""
	}

	m := errorKindRe.FindStringSubmatch(line)
	if m == nil {
		return "", ""
	}

	if o := errorOwnerRe.FindStringSubmatch(line); o != nil {
		return m[1], o[1]
	}

	return m[1], ErrorOwnerUnknown
}

// ClassifyLogLine reports whether a benthos log line degrades the instance,
// and the error_kind and error_owner of a warning or error line (empty when
// the line is untagged).
func ClassifyLogLine(content string) (degrades bool, errorKind, errorOwner string) {
	if benthosLogRe.MatchString(content) {
		errorKind, errorOwner = parseErrorFields(content)
	}

	return lineDegrades(content), errorKind, errorOwner
}

// lineDegrades reports whether a benthos log line makes the instance
// degraded: a startup failure, any error line, or a warning without
// error_kind whose msg contains one of critWarnSubstrings.
func lineDegrades(content string) bool {
	switch {
	case strings.HasPrefix(content, "configuration file read error:"),
		strings.HasPrefix(content, "failed to create logger:"),
		strings.HasPrefix(content, "Config lint error:"):
		return true
	}

	m := benthosLogRe.FindStringSubmatch(content)
	if m == nil {
		return false
	}

	level, msg := m[1], m[2]
	if level == "error" {
		return true
	}

	if errorKind, _ := parseErrorFields(content); errorKind != "" {
		return false
	}

	for _, sub := range critWarnSubstrings {
		if strings.Contains(msg, sub) {
			return true
		}
	}

	return false
}
