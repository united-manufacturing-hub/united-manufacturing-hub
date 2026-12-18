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

// Package config provides configuration types for FSMv2 workers.
//
// # Overview
//
// The config package defines:
//   - VariableBundle: Three-tier variable namespace (User, Global, Internal)
//   - ChildSpec: Declaration of child workers for hierarchical composition
//   - DesiredState: Target state with shutdown control
//   - Template utilities for variable expansion
//
// # Variable tiers
//
// Variables are organized into three namespaces:
//
// User Namespace:
//   - Contains: Worker-specific configuration (IP addresses, ports, URLs)
//   - Template access: Top-level {{ .IP }}, {{ .PORT }}
//   - Serialization: YES (persisted in config files)
//   - Use case: Most common variables, no prefix needed
//
// Global Namespace:
//   - Contains: Fleet-wide settings (cluster ID, environment, API endpoints)
//   - Template access: Prefixed {{ .global.cluster_id }}
//   - Serialization: YES (persisted in config files)
//   - Use case: Shared settings across all workers
//
// Internal Namespace:
//   - Contains: Supervisor-injected identity (worker ID, parent ID,
//     creation timestamp, bridge-source label)
//   - Template access: Prefixed {{ .internal.id }}, {{ .internal.parent_id }},
//     {{ .internal._created_at }}, {{ .internal.bridged_by }}
//   - Serialization: NO (runtime-only; supervisor regenerates per-worker)
//   - Use case: identity / structural desired state injected by the system,
//     not user-authored.
//
// # User variable flattening
//
// User variables are flattened to top-level in templates because they
// represent 80%+ of template variables. {{ .IP }} is cleaner than {{ .user.IP }}.
//
// Flattening example:
//
//	bundle := VariableBundle{
//	    User:     map[string]any{"IP": "192.168.1.100"},
//	    Global:   map[string]any{"cluster": "prod"},
//	    Internal: map[string]any{"id": "worker-42", "_created_at": time.Now()},
//	}
//
//	flat := bundle.Flatten()
//	// flat["IP"] = "192.168.1.100"                  (top-level)
//	// flat["global"]["cluster"] = "prod"            (nested)
//	// flat["internal"]["id"] = "worker-42"          (nested)
//	// flat["internal"]["_created_at"] = time.Time   (nested)
//
// Template usage:
//
//	{{ .IP }}                      // User variable (flattened)
//	{{ .global.cluster }}          // Global variable (nested)
//	{{ .internal.id }}             // Internal identity field
//	{{ .internal._created_at }}    // Internal creation time
//
// # map[string]any design
//
// VariableBundle.User and VariableBundle.Global use map[string]any because
// users define arbitrary config fields in YAML. A typed struct would
// require code changes for each new variable. Go templates validate
// variable existence and type at render time.
//
// VariableBundle.Internal also uses map[string]any. It is runtime-only
// (json:"-" yaml:"-") and populated by the supervisor at reconciliation
// time with snake_case keys matching the template vocabulary.
//
// # ChildSpec and hierarchical composition
//
// ChildSpec declares child workers that a parent worker manages:
//
//	children := []config.ChildSpec{
//	    {
//	        Name:       "mqtt-connection",
//	        WorkerType: "mqtt_client",
//	        UserSpec:   config.UserSpec{Config: "url: tcp://..."},
//	        Variables: config.VariableBundle{
//	            User: map[string]any{"URL": "tcp://localhost:1883"},
//	        },
//	        Enabled: true,
//	    },
//	}
//
// ChildSpec is declarative: parents declare what children should exist, not
// how to create them. The supervisor handles creation, deletion, and updates.
// Children can be added or removed by changing ChildrenSpecs in DeriveDesiredState().
//
// # Child lifecycle gating
//
// A parent gates each child's lifecycle through ChildSpec.Enabled. The
// supervisor's disable-mapping pass translates Enabled into the child's
// Disabled bit, and state files route lifecycle through snap.ShouldStop().
// Setting Enabled=false leaves the child resident in Stopped; flipping it back
// to true resumes the child on the next tick.
//
// Use VariableBundle to pass data from parent to child.
//
// # DesiredState and shutdown control
//
// BaseDesiredState carries the lifecycle flags that only the supervisor sets:
//
//	type BaseDesiredState struct {
//	    ShutdownRequested bool
//	    Disabled          bool
//	    Deleted           bool
//	}
//
// IsShutdownRequested() is true when the worker must stop for any reason:
// umh-core exits, FSMv2 resets the worker, its parent stops, or it is deleted.
// IsDeleted() is true only when the worker's parent no longer lists it; the
// worker then cleans up what it owns before it signals removal. A worker that
// stops without a deletion leaves what it owns to its next instance.
//
// The deletion mark is kept on the child supervisor and written into the
// desired state on every tick, so it also reaches a worker that a reset
// creates. A deleted parent deletes its children, a stopping parent stops
// them, and a parent that restarts stops the children it no longer renders and
// leaves the others to its new worker. A disabled parent stops the children it
// does not render without deleting them. A worker is removed only after its
// children are gone.
//
// # Template expansion
//
// The config package provides template utilities for variable expansion:
//
//	config := `
//	    address: "{{ .IP }}:{{ .PORT }}"
//	    cluster: "{{ .global.cluster_id }}"
//	`
//
//	result, err := config.ExpandTemplate(config, bundle.Flatten())
//	// result: "address: \"192.168.1.100:502\"\ncluster: \"prod\""
//
// Template expansion happens during DeriveDesiredState(), transforming user
// configuration into concrete desired state.
//
// # Validation
//
// ChildSpec validation checks:
//   - Name is non-empty
//   - WorkerType is registered in factory
//   - Variables are valid (no nil maps)
//
// See childspec_validation.go for validation details.
package config
