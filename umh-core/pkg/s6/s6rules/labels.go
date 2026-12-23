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

package s6rules

import "strings"

// A LabelType is the kind of config.yaml entry that a label names.
type LabelType string

// The label types.
const (
	TypeDataFlow          LabelType = "dataFlow"
	TypeProtocolConverter LabelType = "protocolConverter"
	TypeStreamProcessor   LabelType = "streamProcessor"
	TypeInternalBenthos   LabelType = "internalBenthos"
	TypeTopicBrowser      LabelType = "topicBrowser"
)

// A Role says which of a bridge's two flows a label names.
type Role string

// The roles of a bridge's flows.
const (
	RoleRead  Role = "read"
	RoleWrite Role = "write"
)

// A Label names the config.yaml entry that an s6 service belongs to. Only a
// bridge's label has a Role, and the topic browser's has no Entry.
type Label struct {
	Type  LabelType
	Entry string
	Role  Role
}

// DataFlowLabel returns the label of the stand-alone flow name.
func DataFlowLabel(name string) string {
	return string(TypeDataFlow) + "/" + name
}

// ProtocolConverterLabel returns the label of one flow of the bridge name.
func ProtocolConverterLabel(name string, role Role) string {
	return string(TypeProtocolConverter) + "/" + name + "/" + string(role)
}

// StreamProcessorLabel returns the label of the stream processor name.
func StreamProcessorLabel(name string) string {
	return string(TypeStreamProcessor) + "/" + name
}

// InternalBenthosLabel returns the label of the entry name of internal.benthos.
func InternalBenthosLabel(name string) string {
	return string(TypeInternalBenthos) + "/" + name
}

// TopicBrowserLabel returns the label of the topic browser.
func TopicBrowserLabel() string {
	return string(TypeTopicBrowser)
}

// ParseLabel splits a label into its parts. It reports false for a label that
// none of the label functions builds from a non-empty name and a known role.
func ParseLabel(label string) (parsed Label, ok bool) {
	labelType, rest, _ := strings.Cut(label, "/")
	entry, role, hasRole := strings.Cut(rest, "/")

	parsed = Label{Type: LabelType(labelType), Entry: entry, Role: Role(role)}

	switch parsed.Type {
	case TypeDataFlow, TypeStreamProcessor, TypeInternalBenthos:
		ok = entry != "" && !hasRole
	case TypeProtocolConverter:
		ok = entry != "" && (parsed.Role == RoleRead || parsed.Role == RoleWrite)
	case TypeTopicBrowser:
		ok = label == TopicBrowserLabel()
	}

	if !ok {
		return Label{}, false
	}

	return parsed, true
}
