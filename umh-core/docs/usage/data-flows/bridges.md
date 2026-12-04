# Bridges

> **Prerequisite:** Understand [Data Flow concepts](README.md) and complete the [Getting Started guide](../../getting-started/).

A bridge (UI: "Bridges", YAML: `protocolConverter:`) connects the Unified Namespace (UNS) to one external system, such as an OPC UA server, a Siemens S7 or a Modbus controller. Its read flow reads from the external system and publishes to the UNS. Its write flow subscribes to UNS topics and writes to the external system.

It combines a **connection probe**, a **read flow** and a **write flow** under a single name and lifecycle. [Connection Probe](connection-probe.md), [Read Flow](read-flow.md) and [Write Flow](write-flow.md) describe the parts. To create a bridge, see [Create a bridge](create-a-bridge.md).

Bridges are a [product feature](../../product-features-and-supported-paths.md).

## Managing Bridges

### View Status

The main view shows all bridges with their state and throughput:

![Bridges Overview](./images/bridges-overview.png)

- **Green**: the bridge is `active` or `idle`. An idle bridge is healthy and has no data to process.
- **Red**: the bridge is degraded -- `degraded_connection`, `degraded_redpanda`, `degraded_dfc` or `degraded_other`.
- **Grey**: every other state, including a starting state such as `starting_connection`, and `stopped`.

[Bridge states](#bridge-states) explains each state.

A bridge can be saved without a read flow or a write flow. Once its connection is up and Redpanda is healthy, it waits until you add a flow. Its status shows **Not Configured**, and **Technical Details** shows the state `starting_failed_dfc_missing`. The bridge starts once you add a flow.

### Context Menu

Right-click any bridge for quick actions:

![Bridge Context Menu](./images/bridges-overview-context-menu.png)

### View Logs

Monitor bridge activity in real-time:

![Bridge Logs](./images/bridges-logs.png)

### View Metrics

Track performance and throughput:

![Bridge Metrics](./images/bridges-metrics.png)

### Enable Debug Logging

When troubleshooting connection or data issues, enable debug logging in your bridge configuration. A bridge's YAML lives under `protocolConverter:` in `config.yaml`; the Management Console shows the same definitions under **Bridges**. See [Edit the config file](../instances/edit-the-config-file.md).

**Via YAML:**
```yaml
protocolConverter:
  - name: my-plc-bridge
    debug_level: true  # Detailed logging while troubleshooting (default: false)
    # ... the rest of the bridge definition, as in the full example under Configuration
```

Debug logging provides:
- Detailed protocol communication logs
- Connection state transitions
- Data parsing details
- For OPC UA: Sets `OPC_DEBUG` environment variable for protocol-level debugging

**Remember to disable debug logging** after troubleshooting.

To view debug logs, go to the bridge and select **Logs**.

## Bridge states

A bridge runs its read flow and its write flow, each in its own Benthos process. In the state names, `dfc` means these flows. The status is a sentence about the state, followed by the reason, such as `Bridge data flow component is degraded (port is open) - flow degraded: degraded: benthos reported 6484 processor errors`. The overview page of the bridge also shows the [connection](connection-probe.md#what-the-management-console-shows) and the [read flow](read-flow.md#what-the-management-console-shows) on cards of their own.

| State | Badge | Meaning |
|---|---|---|
| `active` | Active | The bridge processes messages. |
| `idle` | Active | The bridge runs and is healthy, but has no messages right now. |
| `starting_connection` | Neutral | The bridge waits until the connection probe reaches the external system. No flow starts before that. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge). |
| `starting_redpanda` | Neutral | The bridge waits until Redpanda is healthy. |
| `starting_dfc` | Neutral | umh-core starts the flows and waits until they pass the [checks](README.md#the-first-failed-check-gives-the-reason). |
| `starting_failed_dfc_missing` | Neutral | The bridge has neither a read flow nor a write flow. Its status shows **Not Configured**. The bridge starts once you add a flow. |
| `degraded_dfc` | Degraded | A check on a flow failed, or umh-core rejected the configuration of the write flow. In the second case, the reason gives the error, and the read flow keeps running. See [Data Flow Shows Degraded](data-flow-shows-degraded.md). |
| `degraded_connection` | Degraded | The connection probe no longer reaches the external system, and no flow is connected to it. umh-core stops both flows until the connection is up again. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge). |
| `degraded_redpanda` | Degraded | Redpanda is not healthy. See [When Redpanda is degraded](../unified-namespace/redpanda.md#when-redpanda-is-degraded). |
| `degraded_other` | Degraded | The parts of the bridge disagree. For example, a flow is active while Redpanda is idle, or the connection is down while a flow is still connected to the external system. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge). |
| `stopping` | Neutral | The bridge stops. |
| `stopped` | Neutral | The bridge is stopped. |

[Data Flows thresholds](README.md#data-flows-thresholds) gives the values of the checks, and [A data flow recovers once every check passes](README.md#a-data-flow-recovers-once-every-check-passes) explains which causes clear by themselves.

## Data Types from Different Protocols

**Industrial protocols (OPC UA, Modbus, S7) only provide time-series data** - snapshots of values at points in time. They cannot directly provide relational records.

**IT protocols (MQTT, HTTP, Kafka) can provide relational data** - when you select "relational" as the data type in the UI, the bridge automatically uses [`nodered_js` processor](https://docs.umh.app/benthos-umh/processing/node-red-javascript-processor) to handle complex business records like work orders or batch reports.

For converting time-series to relational data, see [Stream Processors](stream-processor.md) or use [Stand-alone Flows](stand-alone-flow.md).

## Reference

### Configuration

Advanced users can edit the YAML directly. [Connection Probe](connection-probe.md#configuration) describes the `connection` key, and [Read Flow](read-flow.md#configuration) describes the `dataflowcomponent_read` key.

```yaml
protocolConverter:
  - name: my-plc-bridge
    desiredState: active
    debug_level: false
    protocolConverterServiceConfig:
      location:
        2: "production-line"
        3: "plc-01"
      config:
        connection:
          nmap:
            target: "{{ .IP }}"
            port: "{{ .PORT }}"
        # dataflowcomponent_read: the read flow, see Read Flow
      variables:
        IP: "192.168.1.100"
        PORT: "102"
```

| Field | Description |
|---|---|
| `name` | Unique name of the bridge |
| `desiredState` | `active` to run immediately, or `stopped` to keep it defined but off. |
| `debug_level` | Enable verbose logging for troubleshooting. When `true`, enables DEBUG log level and protocol-specific debugging (e.g., general OPC UA debug logging via the `OPC_DEBUG=debug` environment variable, detailed connection diagnostics). When `false` (default), uses INFO log level. **Use only for troubleshooting** - debug logging generates significantly more log data and may impact performance. Disable after resolving issues. |
| `protocolConverterServiceConfig.location` | The bridge's levels. The instance location (`agent.location`) plus these levels is the bridge location. Optional, but useful to identify per-machine data. |
| `protocolConverterServiceConfig.config.dataflowcomponent_write` | Write flow: subscribes to UNS topics and writes to the external system, set with `source`, `processing` and `destination`. |
| `protocolConverterServiceConfig.variables` | Optional Go-template variables, referenced via `{{ .VARNAME }}` in the template. See [Template Variables Reference](../../reference/variables.md#user-defined-variables) for details. |

**Location Path:**
```yaml
location:
  2: area   # the bridge's levels; assumes agent.location sets levels 0 and 1
  3: line
  4: machine
```

The bridge location is the instance location (`agent.location`) plus the levels set here. The bridge's levels extend the instance location and never overwrite a level that the instance location sets. Any missing level up to the highest one becomes `unknown`.

**Template Variables:**
```yaml
variables:
  IP: "192.168.1.100"      # Available as {{ .IP }}
  PORT: "502"              # Available as {{ .PORT }}
  SCAN_RATE: "1s"          # Custom variable {{ .SCAN_RATE }}
```

**Environment variables:** `USE_FSMV2_BENTHOS_METRICS` (default `false`) turns on the early-access metric check that [Data Flow Shows Degraded](data-flow-shows-degraded.md#early-access-metric-check) describes. Set it on the `docker run` command, for example `-e USE_FSMV2_BENTHOS_METRICS=true`. A change needs a new container, because `docker restart` keeps the old environment. [Environment Variables](../../reference/environment-variables.md) lists the values it accepts.

### Metrics

The Management Console shows each bridge's message counts. Open the bridge and select **Metrics** (see [View Metrics](#view-metrics)). The view shows messages received and sent, errors, connection status and latency for the bridge's input, processors and output. Port 8080, umh-core's Prometheus endpoint, does not carry per-bridge message counts. It carries the bridge's state and error counts. [Metrics](../instances/agent/metrics.md) explains how to read them, which framework runs bridges and what the labels and the state values mean.

Bridges run on FSMv1 and use the standard [FSMv1 metrics](../instances/agent/metrics.md#fsmv1-metrics). For a bridge named `mixing-station`, the series carry these labels. The labels of the connection are in [Connection Probe](connection-probe.md#metrics), the labels of the read flow are in [Read Flow](read-flow.md#metrics), and the labels of the write flow are in [Write Flow](write-flow.md#metrics).

| Part of the bridge | `component` | `instance` |
|---|---|---|
| The bridge | `protocol_converter_instance` | `mixing-station` |

To alert on a bridge that is not active, idle or stopped, use this rule with `for: 5m`. In Prometheus, write `exported_instance` for `instance`, or keep `instance` if the scrape job sets `honor_labels: true`:

```promql
umh_core_service_current_state{component="protocol_converter_instance"} != 3 != 4 != 0
```

For the bridge itself, `umh_core_service_current_state` reads 3 when active, 4 when idle and 0 when stopped. The rule does not fire for a bridge that is idle or stopped. A stopped bridge is one you stopped on purpose. When you delete a bridge, umh-core keeps its last state series at -1 until the instance restarts, so the rule keeps firing for it. Exclude the deleted name by adding `exported_instance!="<deleted bridge>"` to the selector, or [restart the instance](../../production/deployment/restart-an-instance.md), which interrupts this instance's collection. The definitions are in [`pkg/metrics/metrics.go`](https://github.com/united-manufacturing-hub/united-manufacturing-hub/blob/staging/umh-core/pkg/metrics/metrics.go).

## Next Steps

- Try the [Getting Started guide](../../getting-started/) to create your first bridge
- Learn about [Data Models](../data-modeling/data-models.md) to structure your data
- Explore [Metadata and Tracing](../unified-namespace/metadata-and-tracing.md) for debugging
- Use [Stand-alone Flows](stand-alone-flow.md) for custom processing
- Configure [Stream Processors](stream-processor.md) to transform data
- Read [Data Flow Shows Degraded](data-flow-shows-degraded.md) when a bridge shows `degraded_dfc`, and [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge) when it shows `degraded_connection`
