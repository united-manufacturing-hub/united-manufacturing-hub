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

package runtime_config_test

import (
	"context"
	"errors"
	"os"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/connectionserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/protocolconverterserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/variables"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/protocolconverter/runtime_config"
)

var _ = Describe("BuildRuntimeConfig", func() {
	var (
		spec          protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec
		agentLocation map[string]string
		globalVars    map[string]any
		nodeName      string
		pcName        string
	)

	BeforeEach(func() {
		// Parse the example config file using the config manager's parseConfig function
		exampleConfigPath := "../../../../examples/example-config-protocolconverter-templated.yaml"

		// Read the example config file
		data, err := os.ReadFile(exampleConfigPath)
		Expect(err).NotTo(HaveOccurred(), "Failed to read example config file")

		// Use the config manager's parseConfig function to properly handle templates and anchors
		ctx := context.Background()
		fullConfig, err := config.ParseConfig(data, ctx, true) // Allow unknown fields for template handling
		Expect(err).NotTo(HaveOccurred(), "Failed to parse example config")

		// Extract the first protocol converter (temperature-sensor-pc)
		Expect(fullConfig.ProtocolConverter).To(HaveLen(3), "Expected 3 protocol converters in example config")
		firstPC := fullConfig.ProtocolConverter[0]
		Expect(firstPC.Name).To(Equal("temperature-sensor-pc"), "Expected first PC to be temperature-sensor-pc")

		// Get the spec from the first protocol converter
		spec = firstPC.ProtocolConverterServiceConfig

		// Extract agent location from the config
		agentLocation = map[string]string{}
		for k, v := range fullConfig.Agent.Location {
			agentLocation[strconv.Itoa(k)] = v
		}

		// Set up test data
		globalVars = map[string]any{
			"releaseChannel": "stable",
			"version":        "1.0.0",
		}
		nodeName = "test-node"
		pcName = "temperature-sensor-pc"
	})

	Describe("BuildRuntimeConfig", func() {
		It("should successfully build runtime config from example config", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Verify the runtime config structure
			Expect(result).NotTo(BeZero())

			// Check connection config - should have rendered variables
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("10.0.1.50"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Port).To(Equal(uint16(4840)))

			// Verify read DFC config exists
			Expect(result.DataflowComponentReadServiceConfig).NotTo(BeNil())
			// Verify write DFC output was parsed from the example YAML (regression: wrong key "write_output" was silently dropped)
			Expect(result.DataflowComponentWriteServiceConfig.BenthosConfig.Output).To(HaveKey("http_client"))
		})

		It("should properly merge agent and PC locations", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// The location should be properly merged and accessible via variables
			// We can't directly inspect internal variables, but the build should succeed
			Expect(result).NotTo(BeZero())
		})

		It("should handle template variable substitution", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Check that template variables {{ .IP }} and {{ .PORT }} have been substituted
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("10.0.1.50"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Port).To(Equal(uint16(4840)))
		})

		It("should generate proper bridged_by header", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// We can't directly check the bridged_by header, but the function should succeed
			// The bridged_by header would be something like "protocol-converter-test-node-temperature-sensor-pc"
			Expect(result).NotTo(BeZero())
		})

		It("should handle missing location levels with 'unknown'", func() {
			// Test with incomplete location map
			incompleteLocation := map[string]string{
				"0": "plant-A",
				"3": "workstation-5", // Gap at levels 1,2
			}

			result, err := runtime_config.BuildRuntimeConfig(spec, incompleteLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Should fill gaps with "unknown" and not fail
			Expect(result).NotTo(BeZero())
		})

		It("should return error for empty spec", func() {
			emptySpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{}

			result, err := runtime_config.BuildRuntimeConfig(emptySpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("nil spec"))
			Expect(result).To(Equal(protocolconverterserviceconfig.ProtocolConverterServiceConfigRuntime{}))
		})

		It("should handle empty global vars", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, nil, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).NotTo(BeZero())
		})

		It("should handle empty node name", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, "", pcName)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).NotTo(BeZero())
		})
	})

	Describe("Variable expansion", func() {
		It("should expand all template variables correctly", func() {
			result, err := runtime_config.BuildRuntimeConfig(spec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Verify that no template strings remain (no {{ }} patterns)
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).NotTo(ContainSubstring("{{"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).NotTo(ContainSubstring("}}"))
		})
	})

	Describe("Historian variable injection", func() {
		historianRefSpec := func(target, port string) protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec {
			return protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: connectionserviceconfig.ConnectionServiceConfigTemplate{
						NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
							Target: target,
							Port:   port,
						},
					},
				},
			}
		}

		It("should expose historian settings as {{ .historian.timescale.* }} in templates", func() {
			historian := &config.HistorianConfig{
				Timescale: config.TimescaleConfig{
					Host:     "timescale.internal",
					Password: "secret",
					Port:     6432,
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("{{ .historian.timescale.host }}", "{{ .historian.timescale.port }}"),
				agentLocation, globalVars, historian, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("timescale.internal"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Port).To(Equal(uint16(6432)))
		})

		It("should apply historian defaults before rendering", func() {
			historian := &config.HistorianConfig{
				Timescale: config.TimescaleConfig{Host: "h", Password: "p"},
			}

			result, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("{{ .historian.timescale.database }}", "{{ .historian.timescale.port }}"),
				agentLocation, globalVars, historian, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("umh"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Port).To(Equal(uint16(5432)))
		})

		It("should resolve a template referencing every historian field when the TLS certs are unset", func() {
			historian := &config.HistorianConfig{
				Timescale: config.TimescaleConfig{Host: "timescale.internal", Password: "secret"},
			}

			allFields := "{{ .historian.timescale.host }}|" +
				"{{ .historian.timescale.port }}|" +
				"{{ .historian.timescale.database }}|" +
				"{{ .historian.timescale.username }}|" +
				"{{ .historian.timescale.password }}|" +
				"{{ .historian.timescale.sslmode }}|" +
				"{{ .historian.timescale.sslrootcert }}|" +
				"{{ .historian.timescale.sslcert }}|" +
				"{{ .historian.timescale.sslkey }}"

			result, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec(allFields, "{{ .historian.timescale.port }}"),
				agentLocation, globalVars, historian, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(
				Equal("timescale.internal|5432|umh|umh_owner|secret|require|||"))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Port).To(Equal(uint16(5432)))
		})

		It("should fail with an actionable error when historian is referenced but not configured", func() {
			_, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("{{ .historian.timescale.host }}", "8080"),
				agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("no valid historian: section is configured"))
		})

		It("should render the configured historian instead of a bridge variable named historian", func() {
			historian := &config.HistorianConfig{
				Timescale: config.TimescaleConfig{Host: "timescale.internal", Password: "secret"},
			}
			spec := historianRefSpec("{{ .historian.timescale.host }}", "8080")
			spec.Variables.User = map[string]any{
				"historian": map[string]any{"timescale": map[string]any{"host": "user-defined-host"}},
			}

			result, err := runtime_config.BuildRuntimeConfig(
				spec, agentLocation, globalVars, historian, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("timescale.internal"))
		})

		It("should fail the render and name the ignored variable when a bridge variable named historian exists but no historian is configured", func() {
			specWithoutVariable := historianRefSpec("{{ .historian.timescale.host }}", "8080")
			specWithVariable := historianRefSpec("{{ .historian.timescale.host }}", "8080")
			specWithVariable.Variables.User = map[string]any{
				"historian": map[string]any{"timescale": map[string]any{"host": "user-defined-host"}},
			}

			_, errWithoutVariable := runtime_config.BuildRuntimeConfig(
				specWithoutVariable, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			_, errWithVariable := runtime_config.BuildRuntimeConfig(
				specWithVariable, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(errWithVariable).To(HaveOccurred())
			Expect(errWithVariable.Error()).NotTo(Equal(errWithoutVariable.Error()))
		})

		It("should treat a present-but-invalid historian as absent for a referencing template", func() {
			// Missing required Password, so Validate fails and it is not injected.
			invalid := &config.HistorianConfig{Timescale: config.TimescaleConfig{Host: "timescale.internal"}}

			_, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("{{ .historian.timescale.host }}", "8080"),
				agentLocation, globalVars, invalid, nil, false, nodeName, pcName)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("no valid historian: section is configured"))
		})

		It("should not fail a non-referencing template when historian is present-but-invalid", func() {
			invalid := &config.HistorianConfig{Timescale: config.TimescaleConfig{Host: "timescale.internal"}}

			result, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("static-host", "8080"),
				agentLocation, globalVars, invalid, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("static-host"))
		})

		It("should render the historian password into the runtime config so Benthos can connect", func() {
			historian := &config.HistorianConfig{
				Timescale: config.TimescaleConfig{Host: "h", Password: "s3cr3t-pw"},
			}

			result, err := runtime_config.BuildRuntimeConfig(
				historianRefSpec("{{ .historian.timescale.password }}", "{{ .historian.timescale.port }}"),
				agentLocation, globalVars, historian, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
			// Redaction only masks the error snippet; the real value must still
			// reach the rendered runtime config.
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("s3cr3t-pw"))
		})
	})

	Describe("Write DFC UMH topics and UNS input injection", func() {
		createConnectionConfig := func() connectionserviceconfig.ConnectionServiceConfigTemplate {
			return connectionserviceconfig.ConnectionServiceConfigTemplate{
				NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
					Target: "127.0.0.1",
					Port:   "8080",
				},
			}
		}

		It("should inject default TOPIC_NOT_SET_BY_USER when UMHTopics is empty but output is set", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			writeInput := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input
			Expect(writeInput).To(HaveKey("uns"))
			unsInput, ok := writeInput["uns"].(map[string]any)
			Expect(ok).To(BeTrue())
			Expect(unsInput).To(HaveKey("umh_topics"))
			Expect(unsInput["umh_topics"]).To(Equal([]string{"TOPIC_NOT_SET_BY_USER"}))
		})

		It("should inject UMHTopics into write DFC uns input", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh\.v1\.plant-A\.line-4\._historian\.press\.` + "\n" + `^umh\.v1\.plant-A\.line-4\._historian\.oven\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			writeInput := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input
			Expect(writeInput).To(HaveKey("uns"))
			unsInput, ok := writeInput["uns"].(map[string]any)
			Expect(ok).To(BeTrue())
			Expect(unsInput["umh_topics"]).To(Equal([]string{`^umh\.v1\.plant-A\.line-4\._historian\.press\.`, `^umh\.v1\.plant-A\.line-4\._historian\.oven\.`}))
		})

		It("should reject topics outside the bridge location and keep the read flow rendered", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{"generate": map[string]any{"mapping": "root = {}"}},
						},
					},
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh\.v1\.plant-A\.line-4\._historian\.press\.` + "\n" + `^umh\.v1\.plant-A\.line-9\._historian\.oven\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).To(MatchError(ContainSubstring(`^umh\.v1\.plant-A\.line-9\._historian\.oven\.`)))
			Expect(errors.As(err, new(*runtime_config.WriteFlowConfigError))).To(BeTrue())

			// The violation is confined to the write flow: the connection and read flow
			// stay usable so the bridge comes up and the write flow can be debugged.
			Expect(result.DataflowComponentWriteServiceConfig).To(Equal(dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}))
			Expect(result.ConnectionServiceConfig.NmapServiceConfig.Target).To(Equal("127.0.0.1"))
			Expect(result.DataflowComponentReadServiceConfig.BenthosConfig.Input).To(HaveKey("generate"))
		})

		It("should not validate the topics of a write flow whose desired state is stopped", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: "umh.v1.somewhere.else._historian.*"},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
				WriteDFCDesiredState: "stopped",
			}

			_, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should accept topics that resolve beneath the bridge location via location_path", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh\.v1\.{{ .location_path }}\._historian\.press\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			unsInput, ok := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input["uns"].(map[string]any)
			Expect(ok).To(BeTrue())
			Expect(unsInput["umh_topics"]).To(Equal([]string{`^umh\.v1\.plant-A\.line-4\._historian\.press\.`}))
		})

		It("should render variables into topics as escaped literals and into the destination as is", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Variables: variables.VariableBundle{User: map[string]any{"machine": "press+1"}},
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source: dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh\.v1\.{{ .location_path }}\._historian\.{{ .machine }}\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{
							Protocol: "http_client",
							Code:     "url: http://example.com/{{ .location_path }}/{{ .machine }}",
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			unsInput, ok := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input["uns"].(map[string]any)
			Expect(ok).To(BeTrue())
			Expect(unsInput["umh_topics"]).To(Equal([]string{`^umh\.v1\.plant-A\.line-4\._historian\.press\+1\.`}))
			Expect(result.DataflowComponentWriteServiceConfig.BenthosConfig.Output).To(HaveKeyWithValue("http_client",
				HaveKeyWithValue("url", "http://example.com/plant-A.line-4/press+1")))
		})

		It("should reject a topic whose unescaped dot also matches a sibling location", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh.v1.plant-A.line-4\._historian\.press\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			_, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).To(MatchError(ContainSubstring(`^umh.v1.plant-A.line-4\._historian\.press\.`)))
			Expect(errors.As(err, new(*runtime_config.WriteFlowConfigError))).To(BeTrue())
		})

		Context("with BYPASS_WRITE_FLOW_VALIDATION set", func() {
			bypassSpec := func(topics string) protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec {
				return protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
					Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
						ConnectionServiceConfig: createConnectionConfig(),
						DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
							Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: topics},
							Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
						},
					},
				}
			}

			It("should render a write flow naming an undeclared contract and report it", func() {
				topic := `^umh\.v1\.plant-A\.line-4\._mes_order\.`

				result, err := runtime_config.BuildRuntimeConfig(bypassSpec(topic), agentLocation, globalVars, nil, nil, true, nodeName, pcName)

				var writeFlowErr *runtime_config.WriteFlowConfigError
				Expect(errors.As(err, &writeFlowErr)).To(BeTrue())
				Expect(writeFlowErr.Bypassed).To(BeTrue())
				Expect(err).To(MatchError(ContainSubstring(topic)))

				unsInput, ok := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input["uns"].(map[string]any)
				Expect(ok).To(BeTrue())
				Expect(unsInput["umh_topics"]).To(Equal([]string{topic}))
			})

			It("should report no error for a write flow that follows the data contract rules", func() {
				_, err := runtime_config.BuildRuntimeConfig(bypassSpec(`^umh\.v1\.plant-A\.line-4\._historian\.`), agentLocation, globalVars, nil, nil, true, nodeName, pcName)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should render a write flow reading outside the bridge location and report it", func() {
				topic := `^umh\.v1\.plant-A\.line-9\._mes_order\.`

				result, err := runtime_config.BuildRuntimeConfig(bypassSpec(topic), agentLocation, globalVars, nil, nil, true, nodeName, pcName)

				var writeFlowErr *runtime_config.WriteFlowConfigError
				Expect(errors.As(err, &writeFlowErr)).To(BeTrue())
				Expect(writeFlowErr.Bypassed).To(BeTrue())
				Expect(err).To(MatchError(ContainSubstring(topic)))

				unsInput, ok := result.DataflowComponentWriteServiceConfig.BenthosConfig.Input["uns"].(map[string]any)
				Expect(ok).To(BeTrue())
				Expect(unsInput["umh_topics"]).To(Equal([]string{topic}))
			})

			It("should still reject topics outside the UNS", func() {
				result, err := runtime_config.BuildRuntimeConfig(bypassSpec(`^umh\.v2\.plant-A\.line-4\._historian\.`), agentLocation, globalVars, nil, nil, true, nodeName, pcName)

				var writeFlowErr *runtime_config.WriteFlowConfigError
				Expect(errors.As(err, &writeFlowErr)).To(BeTrue())
				Expect(writeFlowErr.Bypassed).To(BeFalse())
				Expect(result.DataflowComponentWriteServiceConfig).To(Equal(dataflowcomponentserviceconfig.DataflowComponentServiceConfig{}))
			})

			It("should still reject a wildcard in place of the contract", func() {
				_, err := runtime_config.BuildRuntimeConfig(bypassSpec(`^umh\.v1\.plant-A\.line-4\._.*\.`), agentLocation, globalVars, nil, nil, true, nodeName, pcName)
				Expect(errors.As(err, new(*runtime_config.WriteFlowConfigError))).To(BeTrue())
			})
		})

		It("should reject an undeclared contract when BYPASS_WRITE_FLOW_VALIDATION is not set", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Source:      dataflowcomponentserviceconfig.WriteConfigSource{Topics: `^umh\.v1\.plant-A\.line-4\._mes_order\.`},
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			_, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(errors.As(err, new(*runtime_config.WriteFlowConfigError))).To(BeTrue())
		})

		It("should not require UMHTopics when write DFC has no output", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig:             createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.DataflowComponentWriteServiceConfig.BenthosConfig.Input).To(BeEmpty())
		})
	})

	Describe("Downsampler injection", func() {
		// Helper function to create a basic connection config for tests
		createConnectionConfig := func() connectionserviceconfig.ConnectionServiceConfigTemplate {
			return connectionserviceconfig.ConnectionServiceConfigTemplate{
				NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
					Target: "127.0.0.1",
					Port:   "8080",
				},
			}
		}
		It("should NOT inject downsampler when no processors exist", func() {
			// Create a simple spec with no processors
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{
								"generate": map[string]any{
									"count": 1,
								},
							},
							Output: map[string]any{
								"stdout": map[string]any{},
							},
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Check that NO downsampler was injected (since no tag_processor)
			readConfig := result.DataflowComponentReadServiceConfig
			_, exists := readConfig.BenthosConfig.Pipeline["processors"]
			Expect(exists).To(BeFalse(), "Pipeline should NOT have processors when no tag_processor exists")
		})

		It("should NOT inject downsampler when there are multiple processors", func() {
			// Create spec with multiple processors (tag_processor + mapping)
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{
								"generate": map[string]any{
									"count": 1,
								},
							},
							Pipeline: map[string]any{
								"processors": []any{
									map[string]any{
										"tag_processor": map[string]any{
											"defaults": "msg.meta.tag_name = 'test'; return msg;",
										},
									},
									map[string]any{
										"mapping": "root = this.upper()",
									},
								},
							},
							Output: map[string]any{
								"stdout": map[string]any{},
							},
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Check that NO downsampler was injected (multiple processors = custom)
			readConfig := result.DataflowComponentReadServiceConfig
			processors := readConfig.BenthosConfig.Pipeline["processors"].([]interface{})

			Expect(processors).To(HaveLen(2), "Should have only tag_processor + mapping, no downsampler")

			// Check that original processors are preserved
			tagProcessor := processors[0].(map[string]interface{})
			Expect(tagProcessor).To(HaveKey("tag_processor"))

			mappingProcessor := processors[1].(map[string]interface{})
			Expect(mappingProcessor).To(HaveKey("mapping"))

			// Verify no downsampler was added
			for _, proc := range processors {
				procMap := proc.(map[string]interface{})
				Expect(procMap).NotTo(HaveKey("downsampler"), "Downsampler should not be injected with multiple processors")
			}
		})

		It("should not inject downsampler if one already exists", func() {
			// Create spec with existing downsampler
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{
								"generate": map[string]any{
									"count": 1,
								},
							},
							Pipeline: map[string]any{
								"processors": []any{
									map[string]any{
										"tag_processor": map[string]any{
											"defaults": "msg.meta.tag_name = 'test'; return msg;",
										},
									},
									map[string]any{
										"downsampler": map[string]any{
											"default": map[string]any{
												"deadband": map[string]any{
													"threshold": 2.0,
												},
											},
										},
									},
								},
							},
							Output: map[string]any{
								"stdout": map[string]any{},
							},
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Should not inject additional downsampler
			readConfig := result.DataflowComponentReadServiceConfig
			processors := readConfig.BenthosConfig.Pipeline["processors"].([]interface{})

			Expect(processors).To(HaveLen(2), "Should still have 2 processors, no injection")

			// Verify existing downsampler config is preserved
			downsampler := processors[1].(map[string]interface{})
			Expect(downsampler).To(HaveKey("downsampler"))
			downsamplerConfig := downsampler["downsampler"].(map[string]interface{})
			Expect(downsamplerConfig).To(HaveKey("default"), "Should preserve user's downsampler config")
		})

		// Note: We don't test write config injection because:
		// 1. Downsampler injection only happens in read configs (by design)
		// 2. Write configs have complex template requirements that are tested elsewhere
		// 3. The existing tests already verify downsampler only affects read configs

		It("should NOT inject downsampler for nodered_js processor", func() {
			// Create spec with nodered_js processor (relational data)
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{
								"generate": map[string]any{
									"count": 1,
								},
							},
							Pipeline: map[string]any{
								"processors": []any{
									map[string]any{
										"nodered_js": map[string]any{
											"code": "return msg;",
										},
									},
								},
							},
							Output: map[string]any{
								"stdout": map[string]any{},
							},
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Check that NO downsampler was injected (nodered_js is relational, not timeseries)
			readConfig := result.DataflowComponentReadServiceConfig
			processors := readConfig.BenthosConfig.Pipeline["processors"].([]interface{})

			Expect(processors).To(HaveLen(1), "Should have only the original nodered_js processor")

			// Verify it's still the original nodered_js processor
			noredejsProcessor := processors[0].(map[string]interface{})
			Expect(noredejsProcessor).To(HaveKey("nodered_js"))
			Expect(noredejsProcessor).ToNot(HaveKey("downsampler"))
		})

		It("should handle empty pipeline gracefully (no downsampler injection)", func() {
			// Create spec with no pipeline
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentReadServiceConfig: dataflowcomponentserviceconfig.DataflowComponentServiceConfig{
						BenthosConfig: dataflowcomponentserviceconfig.BenthosConfig{
							Input: map[string]any{
								"generate": map[string]any{
									"count": 1,
								},
							},
							Output: map[string]any{
								"stdout": map[string]any{},
							},
						},
					},
				},
			}

			result, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			// Should NOT create pipeline with downsampler (no tag_processor)
			readConfig := result.DataflowComponentReadServiceConfig
			_, exists := readConfig.BenthosConfig.Pipeline["processors"]
			Expect(exists).To(BeFalse(), "Pipeline should NOT be created with processors when no tag_processor exists")
		})
	})

	Describe("Write DFC processor validation", func() {
		createConnectionConfig := func() connectionserviceconfig.ConnectionServiceConfigTemplate {
			return connectionserviceconfig.ConnectionServiceConfigTemplate{
				NmapTemplate: &connectionserviceconfig.NmapConfigTemplate{
					Target: "127.0.0.1",
					Port:   "8080",
				},
			}
		}

		It("should accept write DFC with output and no explicit processing (defaults to passthrough)", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
					},
				},
			}

			_, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should accept write DFC with explicit nodered_js processing code", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
						Processing:  dataflowcomponentserviceconfig.WriteConfigProcessing{Type: "nodered_js", Code: "msg.payload.foo = 'bar';\nreturn msg;"},
					},
				},
			}

			_, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should produce nodered_js processor in the rendered config", func() {
			testSpec := protocolconverterserviceconfig.ProtocolConverterServiceConfigSpec{
				Config: protocolconverterserviceconfig.ProtocolConverterServiceConfigTemplate{
					ConnectionServiceConfig: createConnectionConfig(),
					DataflowComponentWriteServiceConfig: dataflowcomponentserviceconfig.DataflowComponentWriteConfigInput{
						Destination: dataflowcomponentserviceconfig.WriteConfigDestination{Protocol: "stdout"},
						Processing:  dataflowcomponentserviceconfig.WriteConfigProcessing{Type: "nodered_js", Code: "msg.payload.foo = 'bar';\nreturn msg;"},
					},
				},
			}

			runtimeConfig, err := runtime_config.BuildRuntimeConfig(testSpec, agentLocation, globalVars, nil, nil, false, nodeName, pcName)
			Expect(err).NotTo(HaveOccurred())

			writeDFC := runtimeConfig.DataflowComponentWriteServiceConfig
			procs, ok := writeDFC.BenthosConfig.Pipeline["processors"].([]any)
			Expect(ok).To(BeTrue())
			Expect(procs).To(HaveLen(1))
			firstProc := procs[0].(map[string]any)
			Expect(firstProc).To(HaveKey("nodered_js"))
		})
	})
})
