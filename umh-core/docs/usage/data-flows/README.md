# Data Flows

> **Prerequisite:** Complete the [Getting Started guide](../../getting-started/) to understand basic connections and data organization.

Data flows move and transform industrial data in UMH Core. Each data flow runs its flows as Benthos processes, and umh-core checks the health of each process.

Bridges are a [product feature](../../product-features-and-supported-paths.md#product-features). Stand-alone flows are a [supported path](../../product-features-and-supported-paths.md#supported-paths), and the Management Console shows them only when **Advanced mode** is on under **Settings**. Stream processors are deprecated.

## Flow Types

### [Bridges](bridges.md)
Connect the Unified Namespace to one external system each. The [read flow](read-flow.md) reads from the external system and publishes to the UNS, and the [write flow](write-flow.md) subscribes to UNS topics and writes to the external system. A connection probe checks whether the external system is reachable, and the data is published under the bridge location. [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md) lists what they connect to.

### [Stand-alone Flows](stand-alone-flow.md)
Raw Benthos access for custom processing that bridges don't cover, such as calculating values from topics in the UNS.

### [Stream Processors](stream-processor.md) (deprecated)
Read topics from the UNS, process them and publish the result to the UNS. Existing ones keep working, but do not create new ones. Use a stand-alone flow instead.

## The Data Flows card

The Data Flows card on the instance details page counts the data flows of the instance.

| Field | Shows |
|---|---|
| Status badge | The health of the data flows as a whole. |
| Data Flows | The number of bridges, stand-alone flows and stream processors. It links to the Data Flows list, filtered to this instance. |
| Bridges | The number of bridges. It links to the list of this instance's bridges. |
| Status Breakdown | How many data flows are **Active**, **Degraded**, **Other** (Neutral) and **Unknown** (no health reported). It appears once the instance has a data flow. |

## Data Flows states

Each data flow reports its own state. The badge and the Status Breakdown of the card group the states as follows:

| Badge | States |
|---|---|
| Active | `active` and `idle`. An idle data flow runs and is healthy, but its input has no messages right now. |
| Degraded | `degraded` and every state that starts with `degraded_`. |
| Neutral | Every other state, such as a starting state, `stopping` and `stopped`. umh-core also reports Neutral while it creates or removes a data flow. |

[Bridge states](bridges.md#bridge-states), [Stand-alone flow states](stand-alone-flow.md#stand-alone-flow-states) and [Stream processor states](stream-processor.md#stream-processor-states) list the states of each type.

## Data Flows thresholds

Each flow of a data flow runs in its own Benthos process. umh-core checks that process against these values. They are the same for every type of data flow and cannot be changed.

| Check | Degrades at | Recovers at |
|---|---|---|
| Uptime | The process has run for less than 10 seconds. | 10 seconds after the process started. |
| Logs | Benthos logged a line that the [log check](#the-first-failed-check-gives-the-reason) matches, within the last 10 minutes of the current process. | 10 minutes after the last such line, or when the process restarts. |
| Metrics readings | umh-core has no reading for the flow, or the newest one is more than 4.4 seconds old. | When a fresh reading arrives. |
| Errors | The outputs or the processors of the flow counted at least 1 error in the last 10 minutes. | 10 minutes after the last error, or when the process restarts. |
| Connections | An input or an output of the flow is not connected. | When Benthos reconnects it. |
| Health checks | Benthos does not report itself live and ready. | 5 seconds after Benthos reports itself live and ready. |

## How umh-core checks a data flow

### The first failed check gives the reason

umh-core runs these checks on the Benthos process of each flow, in this order. The reason names the first check that fails, so a later check shows only once the checks before it pass.

| Check | Passes when | Reason when it fails, after `degraded: ` |
|---|---|---|
| Process | The Benthos process runs. If it does not, umh-core starts it again. | `restarting service`, or `failed to restart service: <error>` |
| Uptime | The process has run for at least 10 seconds. | `uptime 4 s (< 10 s threshold)` |
| Logs | In the last 10 minutes of the current process, Benthos logged no `error` line, no configuration or start-up error, and no `warning` line that contains "failed to", "connection lost" or "unable to". | `found error (clears in 4m12s): <the log line>`. If Benthos logged several such lines, the reason shows the next one once the first stops counting. |
| Metrics readings | umh-core has a reading for the flow, collected within the last 4.4 seconds. | `no Benthos metrics yet`, or `no fresh Benthos metrics` |
| Errors | The outputs and the processors of the flow counted no error in the last 10 minutes. The reason names the counter with more errors, the outputs on a tie. | `benthos reported 6484 processor errors in the last 10m, last one 2m ago` |
| Connections | Every input and output of the flow is connected. The reason names the side with more not connected, the inputs on a tie. | `benthos reports 1 output not connected` |
| Health checks | Benthos has reported itself live and ready for at least 5 seconds. | `healthchecks did not pass: live=true, ready=false`, or `healthchecks passing but not stable yet (40 %)` during the first 5 seconds |

A new flow stays in its starting state until it passes these checks, in a different order: the process runs, it has run for 5 seconds, Benthos has reported itself live and ready for 5 seconds, and then the uptime, log and metric checks (the Metrics readings, Errors and Connections rows above). A new flow whose processors count an error therefore stays in its starting state until 10 minutes have passed with no new error, and does not show Degraded. If a check it already passed fails again, umh-core begins the start again from the first check.

A bridge and a stream processor check their other parts first. A bridge checks whether its parts agree, then its connection, then Redpanda and then its flows. A stream processor checks whether its parts agree, then Redpanda and then its flow. The state names the first cause found. When both flows of a bridge fail, the reason is that of the read flow.

### Error counts cover the last 10 minutes

Benthos counts the errors of each output and each processor of a flow, by its path in the configuration. A processor nested in another processor, such as in a `switch` or a `branch`, has its own path. The reason gives one total over all paths. If one processor counted 6 errors and a nested one 6,478, the reason reads `benthos reported 6484 processor errors in the last 10m, last one 2m ago`. When both outputs and processors counted errors, the reason names the one with more errors.

A count counts errors, so a message that fails in two processors counts twice. Errors of the input do not count.

A count covers the last 10 minutes: each error stops counting 10 minutes after it happened. The flow recovers 10 minutes after the last error, without a restart, once its other checks pass. The log check runs before the error checks, so while Benthos logs the errors, the reason shows `found error (clears in …)` instead.

With `USE_FSMV2_BENTHOS_METRICS=false`, error counts work differently and the Connections and Metrics readings checks do not exist: see [Error counts with the previous monitoring](data-flow-shows-degraded.md#error-counts-with-the-previous-monitoring).

The `umh_core_errors_total` series on port 8080 counts something else: the errors umh-core hit while it managed the component. See [Metrics](../instances/agent/metrics.md#errors-and-reconcile-time).

### A data flow recovers once every check passes

A data flow leaves a degraded state by itself once every check passes. It shows `idle` until its input has messages again, and `active` after that. The reason of a log line counts down the time until the line stops counting, such as `clears in 4m12s`. After a restart of the process, the reason shows `uptime N s (< 10 s threshold)` for the first 10 seconds, so the flow stays degraded that long even when its cause is fixed.

[Data Flow Shows Degraded](data-flow-shows-degraded.md) explains how to find and fix the cause.

## Learn More

- [Getting Started Guide](../../getting-started/) - Create your first bridge
- [Create a Bridge](create-a-bridge.md) - Add a bridge to an instance
- [Data Modeling](../data-modeling/) - Structure and validate data
- [Unified Namespace](../unified-namespace/) - Understanding topics and payloads
- [Data Flow Shows Degraded](data-flow-shows-degraded.md) - Find and fix the cause of a degraded data flow
- [Topic Does Not Appear in the Topic Browser](../unified-namespace/topic-does-not-appear-in-the-topic-browser.md) - Find the data of a flow that runs but shows no topics
