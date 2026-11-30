# Data Flow Shows Degraded

Follow this page when a bridge, a stand-alone flow or a stream processor shows Degraded because a check on its Benthos process failed. That is the state `degraded` of a stand-alone flow, and `degraded_dfc` of a bridge or a stream processor. [Bridge states](bridges.md#bridge-states) and [Stream processor states](stream-processor.md#stream-processor-states) explain the other degraded states. A degraded container is a different status: see [Container Shows Degraded](../instances/container/container-shows-degraded.md).

## Where the reason shows

| Data flow | What the status shows |
|---|---|
| Stand-alone flow | The reason, for example `degraded: benthos reported 6484 processor errors`. |
| Bridge | A message that contains `flow degraded:` and the reason of the read flow, for example `Bridge data flow component is degraded (port is open) - flow degraded: degraded: benthos reported 6484 processor errors`. The reason of the write flow shows when the read flow is healthy. |
| Stream processor | Only the state, `Stream processor degraded_dfc`. Find the reason in its **Metrics** and its log, as described in [What to do](#what-to-do). |

## What the reason says

The reason names the first check that failed. [The first failed check gives the reason](README.md#the-first-failed-check-gives-the-reason) lists the checks in their order, and [Data Flows thresholds](README.md#data-flows-thresholds) gives the values.

| Reason, after `degraded: ` | What it means |
|---|---|
| `restarting service`, or `failed to restart service: <error>` | The Benthos process stopped, and umh-core starts it again. If the reason keeps coming back, the process exits soon after it starts. Its log shows why. |
| `uptime 4 s (< 10 s threshold)` | The process started less than 10 seconds ago. It clears by itself, unless the process keeps restarting. |
| `found error (clears in 4m12s): <the log line>` | Benthos logged the quoted line. The line stops counting 10 minutes after Benthos logged it. If Benthos logged several such lines, the reason then shows the next one. |
| `benthos reported 3 output errors` | The outputs counted errors since the process started. The count lasts until the process restarts. See [Error counts last until the process restarts](README.md#error-counts-last-until-the-process-restarts). |
| `benthos reported 6484 processor errors` | The processors counted errors since the process started, and the outputs counted none. |
| `healthchecks did not pass: live=true, ready=false` | Benthos does not report itself ready, for example because its input or output cannot connect. |
| `healthchecks passing but not stable yet (40 %)` | Benthos reports itself live and ready, but for less than 5 seconds. It clears by itself. |

A bridge in `degraded_dfc` can also show the error of its write flow's configuration instead of one of these reasons. umh-core rejected that configuration, and the read flow keeps running. Fix the write flow's configuration.

A flow that has not passed these checks yet stays in its starting state, and its reason names the check it waits for, such as `waiting for healthchecks to pass: healthchecks did not pass: live=true, ready=false` or `waiting for service to remain running: benthos reported 12 processor errors`. Follow the steps below for these reasons too.

## What to do

1. Read the reason on the data flow's status. A stream processor's status shows only the state, so for a stream processor do both step 2 and step 3.
2. If the reason quotes a log line, find it in the flow's log and fix what it names. A stream processor's internal flow logs to `/data/logs/benthos-dataflow-dfc-streamprocessor-<name>/current` in the container. Look there for lines from the last 10 minutes.
3. If the reason counts errors, open the flow's **Metrics**. For a stand-alone flow and a read flow, it shows the errors of the input, the processors and the output, so you can see which part counted them. For a stream processor, look at the errors of the processors and the output. The flow's log usually shows the error behind the count. For a stand-alone flow, [`debug_level: true`](stand-alone-flow.md#enable-debug-logging) logs more detail.
4. Fix the configuration or the external system. Saving the changed configuration restarts the flow's Benthos process and resets its counts. If you fixed something outside the flow, stop and start the data flow to reset them.
5. Watch the status. For the first 10 seconds after the restart, the reason shows `uptime N s (< 10 s threshold)`. If the reason then counts errors again, at least one error happened after the restart, and the count shows how many.
