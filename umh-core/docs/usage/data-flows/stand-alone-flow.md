# Stand-alone Flows

> **Prerequisite:** Understand [Data Flow concepts](README.md) and [Bridges](bridges.md).

Stand-alone flows provide raw Benthos access for custom data processing when bridges or stream processors aren't sufficient.

{% hint style="info" %}
**Supported path.** We keep stand-alone flows working, and we do not build new capability on them. The Management Console shows them only when **Advanced mode** is on under **Settings**. See [Product Features and Supported Paths](../../product-features-and-supported-paths.md).
{% endhint %}

## When to Use

Use stand-alone flows for:
- Point-to-point data transformation
- External system integration (databases, APIs, files)
- Custom processing that doesn't fit bridge patterns

Use bridges instead for:
- Reading from or writing to PLCs, MES and other external systems
- Data that needs [Unified Namespace](../unified-namespace/README.md) (UNS) organization
- External systems that need a connection probe, which checks whether they are reachable

## Creating a Stand-alone Flow (UI)

### Step 1: Navigate to Data Flows

Go to **Data Flows** → **Standalone** tab and click **Add Standalone Flow**:

![Standalone Flows List](./images/standalone-overview.png)

### Step 2: Configure the Flow

The configuration interface has multiple sections:

![Standalone Flow Configuration](./images/standalone-detail-overview-1.png)

**Key sections:**
- **General**: Name, instance, and state control (Active/Stopped)
- **Input (YAML)**: What the flow reads (see [Benthos-UMH inputs](https://docs.umh.app/benthos-umh/input))
- **Processing (YAML)**: Transform data with processors
- **Output (YAML)**: Where the flow writes, any Redpanda Connect output (generic, not auto-generated like bridges)
- **Examples**: Pre-built templates, including ones that write to databases

### Step 3: Use Example Templates

Click the **Examples** tab to access pre-built configurations:

![Example Templates](./images/standalone-detail-samples.png)

Available examples include:
- **mqtt_to_kafka_historian_bridge**: MQTT to Kafka with a [Historian](../historian/README.md) pattern
- **kafka_to_postgresql_historian_bridge**: Write to TimescaleDB (like [UMH Classic](../../umh-core-vs-classic-faq.md))
- **opcua_to_umh_core**: OPC UA integration
- **generate_to_stdout**: Testing pattern

### Step 4: Control Flow State

Use the state dropdown to control execution:

![State Control](./images/standalone-detail-state.png)

- **Active**: Flow is running
- **Stopped**: Temporarily disabled (useful for maintenance)

## Managing Stand-alone Flows

Right-click any flow for quick actions:

![Context Menu](./images/standalone-overview-context-menu.png)

Options include:
- **Standalone Flow**: Edit configuration
- **Logs**: View real-time logs
- **Metrics**: Monitor performance
- **Delete**: Remove the flow

{% hint style="warning" %}
Deleting a flow removes its configuration from the instance, and the flow stops processing. Data the flow already wrote to its outputs is not deleted. To undo, re-create the flow with the same configuration, so copy the flow's YAML from its configuration screen before you delete it.
{% endhint %}

## Stand-alone flow states

The status of a stand-alone flow shows the reason for its state, such as `degraded: benthos reported 6484 processor errors in the last 10m, last one 2m ago`. It is empty while the flow is active.

| State | Badge | Meaning |
|---|---|---|
| `active` | Active | The flow processes messages. |
| `idle` | Active | The flow runs and is healthy, but its input has no messages right now. |
| `starting` | Neutral | umh-core starts the flow's Benthos process and waits until it passes the [checks](README.md#the-first-failed-check-gives-the-reason). |
| `degraded` | Degraded | A check on the flow's Benthos process failed, and the reason names it. See [Data Flow Shows Degraded](data-flow-shows-degraded.md). |
| `stopping` | Neutral | The flow stops. |
| `stopped` | Neutral | The flow is stopped. |

[Data Flows thresholds](README.md#data-flows-thresholds) gives the values of the checks.

## Enable Debug Logging

For troubleshooting data processing issues in stand-alone flows, enable the `debug_level` configuration option:

**Via YAML:**
```yaml
dataFlow:
  - name: custom-processor
    desiredState: active
    debug_level: true  # Enable detailed logging (default: false)
    dataFlowComponentConfig:
      benthos:
        # ...
```

View logs via right-click → **Logs**. For what `debug_level` controls and when to disable it again, see [Configuration Reference](../../reference/configuration-reference.md).

## Configuration (YAML)

Stand-alone flows use standard Benthos configuration:

```yaml
dataFlow:
  - name: custom-processor
    desiredState: active
    dataFlowComponentConfig:
      benthos:
        input:
          # Any Benthos input
        pipeline:
          processors:
            # Processing logic
        output:
          # Any Benthos output
```



**Environment variables:** `USE_FSMV2_BENTHOS_METRICS` (default `true`) makes umh-core read each flow's Benthos metrics itself, so each output and processor error stops counting 10 minutes after it happened; the flow recovers 10 minutes after the last error, without a restart, once its other checks pass. Set it to `false` for the previous monitoring, whose error counts last until the process restarts: see [Error counts with the previous monitoring](data-flow-shows-degraded.md#error-counts-with-the-previous-monitoring). A change needs a new container, because `docker restart` keeps the old environment. [Environment Variables](../../reference/environment-variables.md) lists the values it accepts.

## Migrating from Benthos

Existing Benthos configurations work with minimal changes. This Benthos config:

```yaml
input:
  mqtt:
    urls: ["tcp://broker:1883"]
output:
  stdout: {}
```

becomes this stand-alone flow in `config.yaml`:

```yaml
dataFlow:
  - name: migrated-flow
    desiredState: active
    dataFlowComponentConfig:
      benthos:
        input:
          mqtt:
            urls: ["tcp://broker:1883"]
        output:
          stdout: {}
```

## Metrics

The Management Console shows each flow's message counts. Select **Metrics** in the flow's context menu. The view shows messages received and sent, errors and latency for the flow's input, processors and output. Port 8080, umh-core's Prometheus endpoint, does not carry these counts. It carries the flow's state and error counts. [Metrics](../instances/agent/metrics.md) explains how to read them, which framework runs stand-alone flows and what the labels and the state values mean.

Stand-alone flows run on FSMv1 and use the standard [FSMv1 metrics](../instances/agent/metrics.md#fsmv1-metrics). For a flow named `<flow>`, the series carry these labels:

| Part of the flow | `component` | `instance` |
|---|---|---|
| The flow | `dataflow_component_instance` | `<flow>` |
| Its Benthos process | `benthos_instance` | `dataflow-<flow>` |

To alert on a flow that is not active, idle or stopped, use this rule with `for: 5m`. Prometheus renames `instance` to `exported_instance`. With `honor_labels: true` in the scrape job it keeps `instance`, so write `instance` in the rule instead. The same component also covers the internal flows of bridges and stream processors, so the rule leaves them out by name. A flow whose own name starts with `protocolconverter-` or `dfc-streamprocessor-` is left out too. To watch one flow, replace the filter with `exported_instance="<flow>"`, or `instance="<flow>"` with `honor_labels: true`:

```promql
umh_core_service_current_state{component="dataflow_component_instance", exported_instance!~"(read-|write-)?protocolconverter-.*|dfc-streamprocessor-.*"} != 3 != 4 != 0
```

The rule does not fire for a flow that is stopped (0) or idle (4). A stopped flow is one you stopped on purpose, and an idle flow is one that has no data to process.

When you delete a flow, umh-core keeps its last state series at -1 until the instance restarts, so the rule keeps firing for the deleted flow. Add the deleted name to the exclusion filter, for example `exported_instance!~"(read-|write-)?protocolconverter-.*|dfc-streamprocessor-.*|<deleted flow>"`, or [restart the instance](../../production/deployment/restart-an-instance.md), which interrupts this instance's collection.

The definitions are in [`pkg/metrics/metrics.go`](https://github.com/united-manufacturing-hub/united-manufacturing-hub/blob/staging/umh-core/pkg/metrics/metrics.go).

## Next Steps

- Learn about [Bridges](bridges.md) to read from and write to external systems
- Explore [Stream Processors](stream-processor.md) for data transformation
- See [Benthos-UMH Documentation](https://docs.umh.app/benthos-umh) for all processors
- Read [Data Flow Shows Degraded](data-flow-shows-degraded.md) when a flow shows degraded
