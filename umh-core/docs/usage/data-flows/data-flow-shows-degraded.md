# Data Flow Shows Degraded

Follow this page when a bridge, a stand-alone flow or a stream processor shows Degraded because a check on one of its flows failed. That is the state `degraded` of a stand-alone flow, and `degraded_dfc` of a bridge or a stream processor. [Bridge states](bridges.md#bridge-states), [Stand-alone flow states](stand-alone-flow.md#stand-alone-flow-states) and [Stream processor states](stream-processor.md#stream-processor-states) explain the other states. A degraded container is a different status: see [Container Shows Degraded](../instances/container/container-shows-degraded.md).

## Find the cause

Read the reason on the status of the data flow. [The first failed check gives the reason](README.md#the-first-failed-check-gives-the-reason) explains each reason. A stream processor's status shows no reason, so open its **Logs** and its **Metrics** and look for the cause there.

| Reason, after `degraded: ` | What to do |
|---|---|
| `restarting service`, or `failed to restart service: <error>` | Wait for the process to start again. If the reason keeps coming back, the process exits soon after it starts: open the flow's **Logs** to see why. |
| `uptime 4 s (< 10 s threshold)` | Wait. If the reason keeps coming back, the process keeps restarting: open the flow's **Logs** to see why. |
| `found error (clears in 4m12s): <the log line>` | Fix what the log line names. The flow's **Logs** show the lines around it. |
| `benthos reported 3 output errors in the last 10m, last one 4m ago`, or `benthos reported 6484 processor errors in the last 10m, last one 2m ago` | Open the flow's **Metrics** to see which part counted the errors, and its **Logs** for the errors behind the count. `debug_level: true` logs more detail. See [Enable debug logging](enable-debug-logging.md) for a bridge and [Stand-alone Flows](stand-alone-flow.md#enable-debug-logging) for a stand-alone flow. The count covers the last 10 minutes and clears by itself, so you do not need to reset it after the fix. When both outputs and processors counted errors, the reason names the one with more errors. |
| `benthos reports 1 input not connected`, or `benthos reports 1 output not connected` | An input or output lost its connection. The reason stays until Benthos reconnects it, and shows only while no errors count. The flow's **Logs** show the connection errors. |
| `no Benthos metrics yet` | umh-core has no reading for the flow. It shows for a single check when umh-core fails to read the latest reading. If it stays, open the flow's **Logs** to see whether Benthos runs. |
| `no fresh Benthos metrics` | The newest reading is more than 4.4 seconds old. Check whether Benthos still runs and whether the instance is short of CPU, which delays the readings. When this starts, the agent's log, `/data/logs/umh-core/current`, shows `last Benthos metrics sample is … old`. A flow that is still starting shows `healthchecks did not pass: live=false, ready=false` instead. |
| `healthchecks did not pass: live=true, ready=false` | Check that the input and the output of the flow can connect. The flow's **Logs** show the connection errors. |
| `healthchecks passing but not stable yet (40 %)` | Wait. The reason clears after 5 seconds. |

A flow that has not passed these checks yet stays in its starting state, and its reason names the check it waits for, such as `waiting for healthchecks to pass: healthchecks did not pass: live=true, ready=false`. The same rows apply. A new flow whose outputs or processors count an error leaves its starting state 10 minutes after the last error, without a restart.

The log check runs before the error checks, so while Benthos logs the errors, the reason shows `found error (clears in …)`.

## After the fix

Each output and processor error stops counting 10 minutes after it happened, so the flow recovers 10 minutes after the last error, without a restart, once its other checks pass.

Saving the changed configuration restarts the flow's Benthos process. For the first 10 seconds after the restart, the reason shows `uptime N s (< 10 s threshold)`. If the reason then counts errors again, at least one error happened after the restart, and the count shows how many.

## Error counts with the previous monitoring

With `USE_FSMV2_BENTHOS_METRICS=false` on the `docker run` command, umh-core starts a separate monitoring service for each running flow, and the output and processor error checks read the process's lifetime counters instead. The reason reads `benthos reported 3 output errors`, and the rows above for `benthos reported … in the last 10m`, `benthos reports … not connected`, `no Benthos metrics yet` and `no fresh Benthos metrics` do not apply.

A count starts when the process starts and does not go down while the process runs, so a flow with one counted error stays degraded until its process restarts. The process restarts when you save a change to the flow's configuration, when you stop and start the data flow, when the process exits and starts again, and when the container restarts. A bridge runs its read flow and its write flow in separate processes, so a change to one resets only its own counts. After a restart, the counts start at 0, and log lines from before the restart no longer count. [Environment Variables](../../reference/environment-variables.md) lists the values the variable accepts.
