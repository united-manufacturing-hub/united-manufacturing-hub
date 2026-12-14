# Template Variables Reference

<a id="variables"></a>

## Overview

UMH Core uses a three-tier variable system for protocol converter templates that enables flexible configuration and runtime customization:

- **User Variables**: Defined in the `variables:` section of your YAML configuration, flattened to top-level access
- **Internal Variables**: Runtime-injected system metadata and computed values  
- **Global Variables**: Fleet-wide settings (**NOT YET IMPLEMENTED**)

The examples on this page are fragments of a bridge in `config.yaml`. Each starts at `protocolConverterServiceConfig`. The [Read Flow configuration](../usage/data-flows/read-flow.md#configuration) shows a whole bridge.

## Variable Precedence

Variables follow a clear precedence hierarchy:
1. **User Variables** - Flattened to the top level. Some names are reserved: see [User-Defined Variables](#user-defined-variables).
2. **Internal Variables** - System-generated values
3. **Global Variables** - Fleet-wide defaults (**NOT YET IMPLEMENTED**)

## Available Variables

### Connection Variables

These variables hold the host and port of the bridge's external system. The **Connection** section of a bridge in the Management Console sets them, or you define them in `variables:`. A Historian bridge does not set them: its host and port come from the Historian connection, and its templates read them as `{{ .historian.timescale.host }}` and `{{ .historian.timescale.port }}`.

| Variable | Description | Example Value | Source | Status |
|----------|-------------|---------------|---------|---------|
| `{{ .IP }}` | IP address or hostname of the external system | `192.168.1.100` | User/Connection | Current |
| `{{ .PORT }}` | Port of the external system | `4840` | User/Connection | Current |

**Usage Example:**
```yaml
protocolConverterServiceConfig:
  config:
    connection:
      nmap:
        target: "{{ .IP }}"
        port: "{{ .PORT }}"
    dataflowcomponent_read:
      benthos:
        input:
          opcua:
            endpoint: "opc.tcp://{{ .IP }}:{{ .PORT }}/OPCUA/SimulationServer"
```

### Location Variables

These variables provide hierarchical location information for data organization and topic routing. In a bridge, they hold the bridge location: the instance location plus the bridge's levels.

| Variable | Description | Example Value | Source | Status |
|----------|-------------|---------------|---------|---------|
| `{{ .location_path }}` | Dot-separated hierarchical path | `factory.line1.machine1` | Internal | Current |
| `{{ .location }}` | Location as numbered map | `{"0":"factory","1":"line1","2":"machine1"}` | Internal | Current |
| `{{ index .location "0" }}` | Enterprise level (first location) | `factory` | Internal | Current |
| `{{ index .location "1" }}` | Site level (second location) | `line1` | Internal | Current |
| `{{ index .location "2" }}` | Area level (third location) | `machine1` | Internal | Current |

The keys of `.location` are strings such as `"0"`, so a single level needs `index`. `{{ .location.0 }}` is not a valid template.

**Usage Example:**
```yaml
protocolConverterServiceConfig:
  config:
    dataflowcomponent_read:
      benthos:
        pipeline:
          processors:
            - tag_processor:
                defaults: |
                  msg.meta.location_path = "{{ .location_path }}";
                  msg.meta.data_contract = "_raw";
                  msg.meta.tag_name = msg.meta.opcua_tag_name;
                  return msg;
```

### Internal System Variables

These variables provide runtime metadata and system integration information.

| Variable | Description | Example Value | Source | Status |
|----------|-------------|---------------|---------|---------|
| `{{ .internal.bridged_by }}` | Identifier of the bridge, built from its name | `protocol-converter_<node>_<bridge-name>` | Internal | Current |
| `{{ .internal.id }}` | Name of the bridge | `opcua-bridge` | Internal | Current |

**Usage Example:**
```yaml
protocolConverterServiceConfig:
  config:
    dataflowcomponent_read:
      benthos:
        pipeline:
          processors:
            - tag_processor:
                defaults: |
                  msg.meta.location_path = "{{ .location_path }}";
                  msg.meta.data_contract = "_raw";
                  msg.meta.tag_name = msg.meta.opcua_tag_name;
                  msg.meta.bridge = "{{ .internal.id }}";
                  return msg;
```

### Global Variables (Not Yet Implemented)

These variables will provide fleet-wide configuration when implemented.

| Variable | Description | Example Value | Source | Status |
|----------|-------------|---------------|---------|---------|
| `{{ .global.cluster_id }}` | Multi-cluster identifier | `cluster-west-1` | Global | **NOT IMPLEMENTED** |
| `{{ .global.* }}` | Other fleet-wide variables | varies | Global | **NOT IMPLEMENTED** |

## Deprecated Variables

The following variables should be replaced in your configurations:

| Deprecated Variable | Status | Replacement | Action Required |
|-------------------|---------|-------------|-----------------|
| `{{ .HOST }}` | Deprecated | `{{ .IP }}` | Replace in all configurations |
| `{{ .DEVICE_IP }}` | Inconsistent | `{{ .IP }}` | Standardize usage |
| `{{ .DEVICE_PORT }}` | Inconsistent | `{{ .PORT }}` | Standardize usage |

## User-Defined Variables

You can define custom variables in the `variables:` section of your configuration. These are flattened to top-level access. Do not name a variable `location`, `location_path`, `historian`, `global` or `internal`. umh-core reserves these names for its own values.

**Common patterns:**
- `{{ .SCAN_RATE }}` - Polling intervals
- `{{ .TAG_PREFIX }}` - Tag naming prefixes  
- `{{ .USERNAME }}` - Authentication credentials
- `{{ .PASSWORD }}` - Authentication credentials

**Example:**
```yaml
protocolConverterServiceConfig:
  variables:
    IP: "192.168.1.100"
    PORT: "4840"
    USERNAME: "operator"
    PASSWORD: "secret"
  config:
    dataflowcomponent_read:
      benthos:
        input:
          opcua:
            endpoint: "opc.tcp://{{ .IP }}:{{ .PORT }}/OPCUA/SimulationServer"
            username: "{{ .USERNAME }}"
            password: "{{ .PASSWORD }}"
```

## Variable Sources

Understanding where variables come from helps with troubleshooting:

- **Connection Variables** (`{{ .IP }}`, `{{ .PORT }}`): Set in the **Connection** section of a bridge, stored in its `variables:`
- **Location Variables** (`{{ .location_path }}`, `{{ .location }}`): The bridge location, computed from the instance location (`agent.location`) plus the bridge's levels (`protocolConverterServiceConfig.location`)
- **Internal Variables** (`{{ .internal.* }}`): Runtime-injected system metadata
- **User Variables**: Explicitly defined in `variables:` section
- **Global Variables**: Fleet-wide settings (**NOT YET IMPLEMENTED**)

## Troubleshooting

### Variable Not Found
If a variable is not resolving:
1. Check spelling and case sensitivity
2. Verify the variable is defined in the `variables:` section (for user variables)
3. Ensure Connection is properly attached (for `.IP`/`.PORT`)
4. Check that location path is configured (for location variables)

### Deprecated Variable Warnings
Replace deprecated variables with their current equivalents:
- `{{ .HOST }}` → `{{ .IP }}`
- `{{ .DEVICE_IP }}` → `{{ .IP }}`
- `{{ .DEVICE_PORT }}` → `{{ .PORT }}`

For questions about variables not listed here, check the [configuration reference](configuration-reference.md) or consult the UMH Core documentation.