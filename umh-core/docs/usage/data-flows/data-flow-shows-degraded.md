# Data Flow Shows Degraded

Follow this page when a bridge, a stand-alone flow or a stream processor shows Degraded because a check on one of its flows failed. That is the state `degraded` of a stand-alone flow, and `degraded_dfc` of a bridge or a stream processor. [Bridge states](bridges.md#bridge-states), [Stand-alone flow states](stand-alone-flow.md#stand-alone-flow-states) and [Stream processor states](stream-processor.md#stream-processor-states) explain the other states. A degraded container is a different status: see [Container Shows Degraded](../instances/container/container-shows-degraded.md).

## Find the cause

Read the reason on the status of the data flow. [The first failed check gives the reason](README.md#the-first-failed-check-gives-the-reason) explains each reason. A stream processor's status shows no reason, so open its **Logs** and its **Metrics** and look for the cause there.

| Reason, after `degraded: ` | What to do |
|---|---|
| `restarting service`, or `failed to restart service: <error>` | Wait for the process to start again. If the reason keeps coming back, the process exits soon after it starts: open the flow's **Logs** to see why. |
| `uptime 4 s (< 10 s threshold)` | Wait. If the reason keeps coming back, the process keeps restarting: open the flow's **Logs** to see why. |
| `found error (clears in 4m12s): <the log line>` | Fix what the log line names. The flow's **Logs** show the lines around it. |
| `benthos reported 3 output errors`, or `benthos reported 6484 processor errors` | Open the flow's **Metrics** to see which part counted the errors, and its **Logs** for the errors behind the count. For a stand-alone flow, [`debug_level: true`](stand-alone-flow.md#enable-debug-logging) logs more detail. After the fix, reset the counts as described in [After the fix](#after-the-fix). |
| `healthchecks did not pass: live=true, ready=false` | Check that the input and the output of the flow can connect. The flow's **Logs** show the connection errors. |
| `healthchecks passing but not stable yet (40 %)` | Wait. The reason clears after 5 seconds. |

A flow that has not passed these checks yet stays in its starting state, and its reason names the check it waits for, such as `waiting for healthchecks to pass: healthchecks did not pass: live=true, ready=false`. The same rows apply.

## After the fix

Saving the changed configuration restarts the flow's Benthos process and resets its counts. If you fixed something outside the flow, stop and start the data flow to reset them.

For the first 10 seconds after the restart, the reason shows `uptime N s (< 10 s threshold)`. If the reason then counts errors again, at least one error happened after the restart, and the count shows how many.
