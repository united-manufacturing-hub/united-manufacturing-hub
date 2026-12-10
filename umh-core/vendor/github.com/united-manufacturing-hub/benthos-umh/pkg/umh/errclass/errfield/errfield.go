// Copyright 2026 UMH Systems GmbH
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

// Package errfield is the log format of the error_kind and error_owner fields
// that package errclass writes and umh-core reads. It imports only the
// standard library, so umh-core can import it without Benthos.
//
// A warning or error line carries both as logfmt fields:
//
//	level=warning msg="..." error_kind="ads::read_gap" error_owner=umh
//
// Benthos logs an error a component returns to it in a line without these
// fields, so errclass puts Prefix in front of the error's text:
//
//	level=error msg="Failed to connect to ads: [error_kind=ads::route_fault error_owner=user] ..."
//
// Field reads any other field of such a line, such as path.
//
// umh-core also runs with older benthos-umh versions, so Parse must keep
// reading every form a released benthos-umh writes.
package errfield

import (
	"fmt"
	"iter"
	"regexp"
	"strconv"
	"strings"
)

// The keys of the two fields.
const (
	KindKey  = "error_kind"
	OwnerKey = "error_owner"
)

// Owner is the value of error_owner: who has to act on the cause.
type Owner string

const (
	// OwnerUser: the cause is outside UMH's code, such as the configuration,
	// the device or the network, or it recovers by itself, such as a dropped
	// connection.
	OwnerUser Owner = "user"
	// OwnerUMH: only UMH can fix the cause, also when a ticket for it exists.
	OwnerUMH Owner = "umh"
	// OwnerUnknown: no rule matched, so the kind is Unclassified.
	OwnerUnknown Owner = "unknown"
)

// NamePattern matches a component name, such as "ads", and a kind's name
// within its component, such as "route_fault".
const NamePattern = `[a-z][a-z0-9_]*`

// KindName returns the error_kind of the kind name of component, e.g.
// "ads::route_fault".
func KindName(component string, name string) string { return component + "::" + name }

// Unclassified returns the error_kind for the warnings and errors of
// component that no rule matched, e.g. "ads::unclassified".
func Unclassified(component string) string { return KindName(component, "unclassified") }

// Prefix returns the text errclass puts in front of an error returned to
// Benthos, e.g. "[error_kind=ads::route_fault error_owner=user] ".
func Prefix(kind string, owner Owner) string {
	return fmt.Sprintf("[%s=%s %s=%s] ", KindKey, kind, OwnerKey, owner)
}

// msgKey is the key of the message field in Benthos's logfmt lines.
const msgKey = "msg"

var (
	kindPattern  = NamePattern + `(?:::` + NamePattern + `)+`
	ownerPattern = string(OwnerUser + `|` + OwnerUMH + `|` + OwnerUnknown)

	kindRe   = regexp.MustCompile(`^` + kindPattern + `$`)
	prefixRe = regexp.MustCompile(regexp.QuoteMeta("["+KindKey+"=") + `(` + kindPattern + `) ` +
		regexp.QuoteMeta(OwnerKey+"=") + `(` + ownerPattern + `)\] `)
)

// Parse returns the error_kind and error_owner of a logfmt line, from the
// line's own fields or, if it has no valid error_kind field, from a Prefix in
// its msg field. A missing or invalid error_owner field reads as OwnerUnknown.
// Parse returns two empty strings if neither form is valid.
func Parse(line string) (string, Owner) {
	// Most lines carry neither form; skip the scan for them.
	if !strings.Contains(line, KindKey+"=") {
		return "", ""
	}
	var kind, owner, msg string
	for key, value := range fields(line) {
		switch key {
		case KindKey:
			kind = value
		case OwnerKey:
			owner = value
		case msgKey:
			msg = value
		}
	}
	if kindRe.MatchString(kind) {
		switch o := Owner(owner); o {
		case OwnerUser, OwnerUMH, OwnerUnknown:
			return kind, o
		}
		return kind, OwnerUnknown
	}
	if m := prefixRe.FindStringSubmatch(msg); m != nil {
		return m[1], Owner(m[2])
	}
	return "", ""
}

// Field returns the unquoted value of the logfmt field key of line, and
// whether line has it. Text inside a quoted value, such as
// msg="... path=root.input", is not a field.
func Field(line string, key string) (string, bool) {
	for k, v := range fields(line) {
		if k == key {
			return v, true
		}
	}
	return "", false
}

const whitespace = " \t\r\n"

// fields yields the key and unquoted value of each key=value field of a
// logfmt line. It skips words without "=", such as in "Config lint error: ...".
//
// shortcut: logrus writes keys unescaped, so a key with a space or "=", e.g.
// from the log processor's fields_mapping, can forge a field; check keys if
// such lines reach Sentry.
func fields(line string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		rest := strings.TrimLeft(line, whitespace)
		for rest != "" {
			end := strings.IndexAny(rest, "="+whitespace)
			if end < 0 {
				return
			}
			if rest[end] != '=' {
				rest = strings.TrimLeft(rest[end:], whitespace)
				continue
			}
			key := rest[:end]
			var value string
			value, rest = cutValue(rest[end+1:])
			if !yield(key, value) {
				return
			}
			rest = strings.TrimLeft(rest, whitespace)
		}
	}
}

// cutValue returns the unquoted logfmt value at the start of s and the rest of
// s. logrus writes a quoted value with %q, so it ends at the first unescaped
// quote.
func cutValue(s string) (string, string) {
	if !strings.HasPrefix(s, `"`) {
		end := strings.IndexAny(s, whitespace)
		if end < 0 {
			return s, ""
		}
		return s[:end], s[end:]
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			if v, err := strconv.Unquote(s[:i+1]); err == nil {
				return v, s[i+1:]
			}
			return s[1:i], s[i+1:]
		}
	}
	// No closing quote: the value runs to the end of the line.
	return s[1:], ""
}
