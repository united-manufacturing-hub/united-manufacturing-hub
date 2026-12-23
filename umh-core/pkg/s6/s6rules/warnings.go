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

// The names of the Sentry warnings about s6 services. Sentry groups warnings by
// name, so two conditions never share one.
const (
	// WarningRepeatedRecycle reports a service that reached
	// RepeatedRecycleThreshold.
	WarningRepeatedRecycle = "s6_repeated_recycle"
	// WarningStartLimitRecycle reports a service recycled because it did not
	// start within the start limit.
	WarningStartLimitRecycle = "s6_start_limit_recycle"
	// WarningForceCleaning reports a stop that needed a forced cleanup.
	WarningForceCleaning = "s6_force_cleaning"
	// WarningNameRefused reports a service name with a refused character.
	WarningNameRefused = "s6_service_name_refused"
	WarningWriteFailed = "s6_write_failed"
	WarningLinkFailed  = "s6_link_failed"
	// WarningUnknownStatusFormat reports a status file of an unknown size.
	WarningUnknownStatusFormat = "s6_unknown_status_format"
	// WarningDirectoriesWithoutConfigEntryName reports, once per start,
	// every service directory that the startup cleanup kept because it has no
	// config entry name.
	WarningDirectoriesWithoutConfigEntryName = "s6_directories_without_config_entry_name"
	// WarningDirectoryWithoutConfigEntryName reports one such directory
	// found by a later read. It has its own name because the Sentry hook drops a
	// second warning of the same name sent shortly after the first.
	WarningDirectoryWithoutConfigEntryName = "s6_directory_without_config_entry_name"
	// WarningReadFailed reports a config entry name or another file of one
	// service that the scan directory worker could not read twice in a row.
	WarningReadFailed = "s6_read_failed"
	// WarningUnregisteredEntry reports a scan directory entry that no s6 worker
	// registered.
	WarningUnregisteredEntry   = "s6_unregistered_entry"
	WarningSvscanNotResponding = "s6_svscan_not_responding"
)
