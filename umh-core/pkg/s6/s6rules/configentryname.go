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

// A ConfigEntryType is the kind of config.yaml entry that a config entry name
// refers to.
type ConfigEntryType string

// The config entry types.
const (
	TypeDataFlow          ConfigEntryType = "dataFlow"
	TypeProtocolConverter ConfigEntryType = "protocolConverter"
	TypeStreamProcessor   ConfigEntryType = "streamProcessor"
	TypeInternalBenthos   ConfigEntryType = "internalBenthos"
	TypeTopicBrowser      ConfigEntryType = "topicBrowser"
)

// A Role says which of a bridge's two flows a config entry name refers
// to.
type Role string

// The roles of a bridge's flows.
const (
	RoleRead  Role = "read"
	RoleWrite Role = "write"
)

// A ConfigEntryName names the config.yaml entry that an s6 service belongs to,
// for example dataFlow/mixer. Only a bridge's has a Role, and the topic
// browser's has no Entry.
type ConfigEntryName struct {
	Type  ConfigEntryType
	Entry string
	Role  Role
}

// DataFlowConfigEntryName returns the config entry name of the stand-alone flow
// name.
func DataFlowConfigEntryName(name string) string {
	return string(TypeDataFlow) + "/" + name
}

// ProtocolConverterConfigEntryName returns the config entry name of one flow of
// the bridge name.
func ProtocolConverterConfigEntryName(name string, role Role) string {
	return string(TypeProtocolConverter) + "/" + name + "/" + string(role)
}

// StreamProcessorConfigEntryName returns the config entry name of the stream
// processor name.
func StreamProcessorConfigEntryName(name string) string {
	return string(TypeStreamProcessor) + "/" + name
}

// InternalBenthosConfigEntryName returns the config entry name of the
// internal.benthos entry name.
func InternalBenthosConfigEntryName(name string) string {
	return string(TypeInternalBenthos) + "/" + name
}

// TopicBrowserConfigEntryName returns the config entry name of the topic browser.
func TopicBrowserConfigEntryName() string {
	return string(TypeTopicBrowser)
}

// ParseConfigEntryName splits a config entry name into its parts. It reports
// false for one that none of the functions above builds from a non-empty name
// and a known role.
func ParseConfigEntryName(configEntryName string) (parsed ConfigEntryName, ok bool) {
	entryType, rest, _ := strings.Cut(configEntryName, "/")
	entry, role, hasRole := strings.Cut(rest, "/")

	parsed = ConfigEntryName{Type: ConfigEntryType(entryType), Entry: entry, Role: Role(role)}

	switch parsed.Type {
	case TypeDataFlow, TypeStreamProcessor, TypeInternalBenthos:
		ok = entry != "" && !hasRole
	case TypeProtocolConverter:
		ok = entry != "" && (parsed.Role == RoleRead || parsed.Role == RoleWrite)
	case TypeTopicBrowser:
		ok = configEntryName == TopicBrowserConfigEntryName()
	}

	if !ok {
		return ConfigEntryName{}, false
	}

	return parsed, true
}
