# Data Flows

> **Prerequisite:** Complete the [Getting Started guide](../../getting-started/) to understand basic connections and data organization.

Data flows move and transform industrial data in UMH Core. There are three types: bridges, stand-alone flows and stream processors. This page explains what each type is for, what the Data Flows card shows, which states a data flow can be in and how it recovers from a degraded state.

## Flow Types

### [Bridges](bridges.md)
Connect the Unified Namespace to one external system each. The [read flow](read-flow.md) reads from the external system and publishes to the UNS, and the [write flow](write-flow.md) subscribes to UNS topics and writes to the external system. A connection probe checks whether the external system is reachable, and the data is published under the bridge location. Support for 50+ industrial protocols (OPC UA, Modbus, S7) plus IT systems.

### [Stand-alone Flows](stand-alone-flow.md)
Raw Benthos access for custom processing when bridges or stream processors aren't sufficient. Used for external integrations and specialized transformations.

### [Stream Processors](stream-processor.md)
Transform existing UNS data into different structures. Part of the [data modeling system](../data-modeling/stream-processors.md) for aggregating device data into business views.

## The Data Flows card

The Data Flows card on the instance details page counts the data flows of the instance.

| Field | Shows |
|---|---|
| Status badge | The health of the data flows as a whole. |
| Data Flows | The number of bridges, stand-alone flows and stream processors. It links to the Data Flows list, filtered to this instance. |
| Bridges | The number of bridges. It links to the list of this instance's bridges. |
| Status Breakdown | How many data flows are **Active**, **Degraded**, **Other** (Neutral) and **Unknown** (no health reported). It appears once the instance has a data flow. |

## Data flow states

Each flow runs in its own Benthos process: a stand-alone flow in one, a bridge in one for its read flow and one for its write flow, and a stream processor in one for its internal flow. In state names, `dfc` means these flows. The three types report their state in different ways:

- A **stand-alone flow** has one state, `degraded`, for every failure. Its status is the reason, such as `degraded: benthos reported 6484 processor errors`.
- A **bridge** has one degraded state per cause. Its status is a sentence about the state, followed by the reason, such as `Bridge data flow component is degraded (port is open) - flow degraded: degraded: benthos reported 6484 processor errors`. The bridge's overview page also shows the state of the [connection](connection-probe.md#what-the-management-console-shows) and of the [read flow](read-flow.md#what-the-management-console-shows) on their own cards.
- A **stream processor** has one degraded state per cause, like a bridge. Its status is only the state, such as `Stream processor degraded_dfc`, without the reason.

| State | Data flow | Badge | Meaning |
|---|---|---|---|
| `active` | all | Active | The flow processes messages. |
| `idle` | all | Active | The flow runs and is healthy, but its input has no messages right now. Idle is not a failure. |
| `starting` | stand-alone flow | Neutral | umh-core is starting the Benthos process and waits until it passes the checks in [How a data flow becomes degraded](#how-a-data-flow-becomes-degraded). |
| `starting_connection` | bridge | Neutral | The bridge waits until the connection probe reaches the external system. Neither flow starts before that. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge). |
| `starting_redpanda` | bridge, stream processor | Neutral | The data flow waits until Redpanda is healthy. |
| `starting_dfc` | bridge, stream processor | Neutral | umh-core is starting the flows. |
| `starting_failed_dfc_missing` | bridge | Neutral | The bridge has neither a read flow nor a write flow. Its status shows **Not Configured**. The bridge starts once you add a flow. |
| `degraded` | stand-alone flow | Degraded | A check on the Benthos process failed. The reason names the check. |
| `degraded_dfc` | bridge, stream processor | Degraded | A check on the Benthos process of a flow failed. For a bridge, it also means that umh-core rejected the write flow's configuration. The reason then gives the error, and the read flow keeps running. |
| `degraded_connection` | bridge | Degraded | The connection probe no longer reaches the external system, and no flow has a connection to it. umh-core stops both flows until the connection is up again. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge). |
| `degraded_redpanda` | bridge, stream processor | Degraded | Redpanda is not healthy. See [When Redpanda is degraded](../unified-namespace/redpanda.md#when-redpanda-is-degraded). |
| `degraded_other` | bridge, stream processor | Degraded | The parts of the data flow disagree. For example, a flow is active while Redpanda is idle, or a bridge's connection is down while a flow is still connected to the external system. See [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge) and [Stream Processors](stream-processor.md#when-a-stream-processor-is-degraded). |
| `stopping`, `stopped` | all | Neutral | The data flow stops, or it was stopped. umh-core also shows Neutral while it creates or removes a data flow. |

## Data flow thresholds

These values decide whether the Benthos process of a flow passes its checks. They are the same for every data flow type and cannot be changed.

| Check | Degrades at | Recovers at |
|---|---|---|
| Uptime | The process has run for less than 10 seconds. | 10 seconds after the process started. |
| Logs | Benthos logged a line that the log check flags, within the last 10 minutes. | 10 minutes after the last such line, or when the process restarts. |
| Output errors | The outputs counted at least 1 error since the process started. | When the process restarts. |
| Processor errors | The processors counted at least 1 error since the process started. | When the process restarts. |
| Health checks | Benthos does not report itself live and ready. | 5 seconds after Benthos reports itself live and ready. |

## How a data flow becomes degraded

### The checks on a flow

umh-core runs these checks on the Benthos process of each flow, in this order, and the reason names the first check that fails. A later check shows only once the checks before it pass.

1. **Process**: the Benthos process runs. If it does not, umh-core starts it again.
2. **Uptime**: the process has run for at least 10 seconds.
3. **Logs**: in the last 10 minutes of the current process, Benthos has not logged an `error` line, a `warning` line that contains "failed to", "connection lost" or "unable to", or a configuration or start-up error.
4. **Output errors**: the outputs of the flow have counted no error.
5. **Processor errors**: the processors of the flow have counted no error.
6. **Health checks**: Benthos reports itself live and ready, for at least 5 seconds.

A new flow must pass the same checks before it leaves its starting state. If a check that it already passed fails again during the start, the reason begins with `start failed:`, and the checks begin again from the first. The flow stays in its starting state while this happens.

A bridge and a stream processor check their other parts before their flows. A bridge checks, in this order, whether its parts disagree, its connection, Redpanda and then its flows. A stream processor checks whether its parts disagree, Redpanda and then its internal flow. The state shows the first cause found. A bridge whose read flow and write flow both fail shows the reason of the read flow.

### Error counts

Benthos counts the errors of every output and every processor of a flow, by its path in the configuration. Processors nested inside other processors, for example inside a `switch` or a `branch`, have their own path. The reason shows one total for all paths:

- **Processor errors** are the sum over all processor paths. If one processor counted 6 errors and a nested one 6,478, the reason reads `benthos reported 6484 processor errors`.
- **Output errors** are the sum over all output paths, for example over the outputs of a `switch` or a `broker`.
- **Output errors come first.** While the outputs have counted any error, the reason shows only the output errors, even if processors also failed.

A count is the number of errors, not the number of messages that failed. A message that fails in two processors counts twice. Errors of the input do not count.

Benthos counts from the start of its process, and a count never goes down while the process runs. The count in the reason grows with every new error and stays the same when no new error happens.

These counts are not the `umh_core_errors_total` series on port 8080. That series counts errors umh-core hit while it managed the component, not errors of the messages. See [Metrics](../instances/agent/metrics.md#errors-and-reconcile-time).

## How a data flow recovers

A data flow leaves a degraded state by itself once every check passes. It then shows `idle` until its input has messages again, and `active` after that.

Most causes clear without your help:

- A **log line** stops counting 10 minutes after Benthos logged it. The reason shows the time until then, such as `clears in 4m12s`. If Benthos logged several such lines, the reason then shows the next one.
- A **stopped process** is started again by umh-core.
- A bridge in `degraded_connection` starts its flows again once the connection is up, as described in [Connection Probe](connection-probe.md#how-the-connection-affects-the-bridge).
- A data flow in `degraded_redpanda` recovers once Redpanda is healthy.

**Output and processor errors** do not clear by themselves. Messages that succeed later do not lower the count, so a flow with one counted error stays degraded until its Benthos process restarts. The process restarts when you save a change to the flow's configuration, when you stop and start the data flow, when the process exits and umh-core starts it again, and when the container restarts. A bridge's read flow and write flow each have their own process, so a change to one of them resets only its own counts. After a restart, the counts start at 0, and log lines from before the restart no longer count.

[Data Flow Shows Degraded](data-flow-shows-degraded.md) explains how to find and fix the cause.

## Learn More

- [Getting Started Guide](../../getting-started/) - Create your first bridge
- [Create a bridge](create-a-bridge.md) - Add a bridge to an instance
- [Data Modeling](../data-modeling/) - Structure and validate data
- [Unified Namespace](../unified-namespace/) - Understanding topics and payloads
- [Data Flow Shows Degraded](data-flow-shows-degraded.md) - Find and fix the cause of a degraded data flow
