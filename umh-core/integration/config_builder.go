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

// builder.go (or in integration_test.go)
package integration_test

import (
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"gopkg.in/yaml.v3"
)

type Builder struct {
	full config.FullConfig
}

func NewBuilder() *Builder {
	return &Builder{
		full: config.FullConfig{
			Agent: config.AgentConfig{
				MetricsPort: 8080, // Default port inside container
			},
			Internal: config.InternalConfig{
				Benthos: []config.BenthosConfig{},
				Redpanda: config.RedpandaConfig{
					FSMInstanceConfig: config.FSMInstanceConfig{
						Name:            "redpanda",
						DesiredFSMState: "stopped",
					},
				},
				TopicBrowser: config.TopicBrowserConfig{
					FSMInstanceConfig: config.FSMInstanceConfig{
						Name:            "topic-browser",
						DesiredFSMState: "stopped",
					},
				},
			},
		},
	}
}

// SetMetricsPort sets a custom metrics port for the agent.
func (b *Builder) SetMetricsPort(port int) *Builder {
	b.full.Agent.MetricsPort = port

	return b
}

func (b *Builder) BuildYAML() string {
	out, _ := yaml.Marshal(b.full)

	return string(out)
}
