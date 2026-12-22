# Stream Processors

A stream processor reads topics from the [Unified Namespace](../unified-namespace/README.md) (UNS), processes them and publishes the result to the UNS. For example, it adds up the vibration of three machines, or calculates an efficiency from two temperatures.

Stream processors are a [product feature](../../product-features-and-supported-paths.md).

## When to use a stream processor

| Task | Use |
|---|---|
| Calculate time-series values from one or more topics | A stream processor |
| Read from or write to an external system | A [bridge](bridges.md) |
| Process relational data, or publish to more than one location | A [stand-alone flow](stand-alone-flow.md) |

## Create a stream processor

You need a [data model](../data-modeling/data-models.md) for the result. The Management Console creates its data contract with it.

1. In the menu, under **Data flows**, select **Stream processor**, then **Add stream processor**.
2. Enter a **Name**, and select the **Instance** that runs the stream processor and the **Data Contract** of the result.
3. Under **Location**, enter the location the result is published at.
4. Under **Topic Selection**, select the source topics. Each one gets a variable name, which you can copy.
5. Under **Expression Mapping**, enter an expression for each field of the data model, for example `temperature * 1.8 + 32`.
6. Select **Save & Deploy**.

To check the result, open the [Topic Browser](../unified-namespace/topic-browser.md) at the location you entered.

A variable is named after the last part of its topic, in lower case and with `_` for every character that a variable name cannot have. When several topics of the instance end in the same part, the parts before it are added until the names differ, for example `ehrenfeldCount` and `frechenCount`. A name that is also a field name in the data model gets `_src` added, such as `temperature_src`.

The **Code** tab shows the same configuration as YAML. There you can name the variables yourself.

## Stream processor states

A stream processor runs one flow, its internal flow, in a Benthos process. In the state names, `dfc` means that flow. The status shows only the state, such as `Stream processor degraded_dfc`, and not the reason.

| State | Badge | Meaning |
|---|---|---|
| `active` | Active | The stream processor processes messages. |
| `idle` | Active | The stream processor runs and is healthy, but no messages arrive on its source topics right now. |
| `starting_redpanda` | Neutral | The stream processor waits until Redpanda is healthy. |
| `starting_dfc` | Neutral | umh-core starts the internal flow and waits until it passes the [checks](README.md#the-first-failed-check-gives-the-reason). |
| `degraded_dfc` | Degraded | A check on the internal flow failed. See [Data Flow Shows Degraded](data-flow-shows-degraded.md). |
| `degraded_redpanda` | Degraded | Redpanda is not healthy. See [When Redpanda is degraded](../unified-namespace/redpanda.md#when-redpanda-is-degraded). |
| `degraded_other` | Degraded | The internal flow and Redpanda disagree: the flow is active while Redpanda is idle, or Redpanda runs but the flow's output has no connection to it. Its **Logs** show errors of the Kafka connection. |
| `stopping` | Neutral | The stream processor stops. |
| `stopped` | Neutral | The stream processor is stopped. |

[Data Flows thresholds](README.md#data-flows-thresholds) gives the values of the checks, and [A data flow recovers once every check passes](README.md#a-data-flow-recovers-once-every-check-passes) explains which causes clear by themselves.

## Sources and results

- A source is one topic, not a pattern. Its messages must be [time-series data](../unified-namespace/payload-formats.md).
- The result is time-series data under a [data contract](../data-modeling/data-contracts.md). Each field is published at `umh.v1.<location>._<model>_<version>.<field>`, for example `umh.v1.acme.cologne.line-a._production_v1.total_vibration`.
- All fields are published at the location of the stream processor.
- The UNS output validates the result against the data contract. See [Validation Failures](../data-modeling/data-contracts.md#validation-failures).

## Expressions

An expression is a single JavaScript expression over the variables, without statements such as `var` or `return`:

| Purpose | Expression |
|---|---|
| Pass a value on | `temperature` |
| Calculate | `(outlet - inlet) / inlet * 100` |
| Decide | `speed > 0 ? 'running' : 'stopped'` |
| Set a fixed value | `'SN-P42-008'` |

- An expression runs each time one of its variables receives a message. It uses the latest value of the others, and waits until every variable has a value.
- An expression without variables runs on every message of any source.
- The latest values are kept in memory. After a restart, an expression waits again until every variable has a value.

## Reference

### Configuration

Stream processors are in `config.yaml` under `streamProcessor:`. [Edit the Config File](../instances/edit-the-config-file.md) explains how to open it.

```yaml
streamProcessor:
  - name: line-a-metrics
    desiredState: active
    streamProcessorServiceConfig:
      location:
        2: line-a
      config:
        model:
          name: production
          version: v1
        sources:
          cnc1: "{{ .location_path }}.cnc-01._cnc_v1.vibration"
          cnc2: "{{ .location_path }}.cnc-02._cnc_v1.vibration"
        mapping:
          total_vibration: "cnc1 + cnc2"
          average_vibration: "(cnc1 + cnc2) / 2"
```

| Key | Meaning |
|---|---|
| `location` | The location levels below the instance's own location, which `agent.location` sets. |
| `model` | The data model and version of the result. |
| `sources` | A variable name for each source topic. umh-core adds `umh.v1.` when it is missing, and `{{ .location_path }}` stands for the stream processor's location. |
| `mapping` | An expression for each field. Nest the keys for a field in a folder. |

To run the same calculation at several locations, put `model`, `sources` and `mapping` under `templates.streamProcessor.<template name>`, and set `templateRef: <template name>` in each stream processor instead of `config`.

**Environment variables:** `USE_FSMV2_BENTHOS_METRICS` (default `true`) makes umh-core read each flow's Benthos metrics itself, so each output and processor error stops counting 10 minutes after it happened; the flow recovers 10 minutes after the last error, without a restart, once its other checks pass. Set it to `false` for the previous monitoring, whose error counts last until the process restarts: see [Error counts with the previous monitoring](data-flow-shows-degraded.md#error-counts-with-the-previous-monitoring). A change needs a new container, because `docker restart` keeps the old environment. [Environment Variables](../../reference/environment-variables.md) lists the values it accepts.

### Metrics

The Management Console shows each stream processor's message counts. Open the stream processor and select **Metrics** on the Monitoring card. The view shows messages received and sent, errors and latency. Port 8080, umh-core's Prometheus endpoint, does not carry message counts. It carries the stream processor's state and error counts. [Metrics](../instances/agent/metrics.md) explains how to read them, which framework runs stream processors and what the labels and the state values mean.

Stream processors run on FSMv1 and use the standard [FSMv1 metrics](../instances/agent/metrics.md#fsmv1-metrics). For a stream processor named `oee-rollup`, the series carry these labels:

| Part | `component` | `instance` |
|---|---|---|
| The stream processor | `stream_processor_instance` | `oee-rollup` |
| The internal flow that runs it | `dataflow_component_instance` | `dfc-streamprocessor-oee-rollup` |
| The Benthos process of that flow | `benthos_instance` | `dataflow-dfc-streamprocessor-oee-rollup` |

To alert on a stream processor that is not active, idle or stopped, use this rule with `for: 5m`. In Prometheus, write `exported_instance` for `instance`, or keep `instance` if the scrape job sets `honor_labels: true`:

```promql
umh_core_service_current_state{component="stream_processor_instance"} != 3 != 4 != 0
```

The rule does not fire for a stream processor that is stopped (0) or idle (4). A stopped one is one you stopped on purpose, and an idle one has no data to process.

When you delete a stream processor, umh-core keeps its last state series at -1 until the instance restarts, so the rule keeps firing for it. Exclude the deleted name, for example by adding `exported_instance!="<deleted stream processor>"` to the selector, or [restart the instance](../../production/deployment/restart-an-instance.md), which interrupts this instance's collection.

The definitions are in [`pkg/metrics/metrics.go`](https://github.com/united-manufacturing-hub/united-manufacturing-hub/blob/staging/umh-core/pkg/metrics/metrics.go).
