# Data Flows Show Degraded

A data flow shows "degraded" in the Management Console, or a new flow stays in "starting", when its Benthos instance reported a failure recently. The flow's status shows the reason. This page explains what each reason means and what to do.

A flow can also show degraded when its connection or Redpanda is down, without a Benthos failure. The reason then names the connection or Redpanda. This page does not cover that case.

The page applies to bridges, stand-alone flows and stream processors. Each of them runs a Benthos instance.

## What the reason says

umh-core checks each Benthos instance in two ways. The log check reads the instance's log. The metric check reads the instance's error counters for outputs and processors.

- **found error (clears in 4m12s): [log line]**: the log check found an `error` line, or a `warning` line that contains "failed to", "connection lost" or "unable to". The line stops counting 10 minutes after it was logged.
- **benthos reported 3 output errors** or **benthos reported 3 processor errors**: the metric check found errors in the counter it names. Without the early-access flag, the counter counts every error since Benthos started, so the reason stays until Benthos restarts. Benthos restarts after any change to the flow's configuration.

{% hint style="info" %}
**Early access:** With `USE_FSMV2_BENTHOS_METRICS=true` on the `docker run` command, the metric check gives other reasons. [Environment Variables](../../reference/environment-variables.md) lists the values the variable accepts.

- **benthos reported 3 output errors in the last 10m, last one 4m ago**: the counter rose in the last 10 minutes. The reason clears 10 minutes after the last error, and Benthos does not need to restart.
- **benthos reports 1 input not connected** or **benthos reports 1 output not connected**: an input or output lost its connection. The reason stays until Benthos reconnects it. An output counts as connected again once Benthos has written the message it held when the connection dropped. Some inputs and outputs log a broken connection as an error instead. The log check then reports it.
- **no Benthos metrics yet**: umh-core has no reading for the flow. This is normal for the first seconds after a flow starts or after umh-core restarts. It also shows for a single check when umh-core briefly fails to read the latest reading.
- **no fresh Benthos metrics**: the newest reading is more than three seconds old. The flow's health check fails at the same age, so a flow that is still starting shows `healthchecks did not pass: live=false, ready=false` instead.

The status shows the log check's reason first. Benthos logs most outages, so the metric check's reason appears only while the log is clean. The reason names errors before connections. It names a count and the kind of error, not the output or processor.

The last two reasons do not report a failure. The flow may still be moving data. Only umh-core's view of it is missing.
{% endhint %}

## What to do

1. Read the reason on the flow's status.
2. For the log check, find the log line in the flow's logs and fix what it names.
3. For the metric check, find the error behind the counter in the flow's logs. The logs usually also show the input or output that lost its connection.
4. Wait. A log-check failure clears on its own 10 minutes after the line was logged. If no new failure arrived and the metric check passes, the flow then leaves degraded without a redeploy. It shows idle until it processes data again. A new failure marks the flow degraded again at once. Without the early-access flag, a metric-check failure clears only when Benthos restarts: redeploy the flow after the fix.

If the reason stays at `no Benthos metrics yet` or `no fresh Benthos metrics`:

1. Read the flow's logs to see whether Benthos still runs. Benthos may not be serving its metrics port, and the logs usually show why it did not start.
2. Check whether the instance is short of CPU, because that delays the readings.
3. If the flow's logs are clean, umh-core may fail to collect the metrics. Look for errors about Benthos metrics in the agent's log, `/data/logs/umh-core/current`.

## Keep expected failures out of the counters

Some failures are part of normal operation. An example is a cache lookup for a key that does not exist yet. The counters still count them, so they keep the flow degraded.

- Check for the key before `cache get`. The `cache` processor's `exists` operator writes `true` or `false` into the message and never fails. A missing key then does not count as a processor error. The operator also writes `false` when the cache itself fails. Do not use it where a cache outage must not look like a missing key.
- `cached` cannot replace `cache get` here. It stores processor results, and it cannot read values that the flow did not store through it.
- A failure inside `catch` still counts. `catch` handles the message afterwards, but the processor error is already counted.
