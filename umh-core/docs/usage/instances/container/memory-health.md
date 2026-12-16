# Memory Health

{% hint style="info" %}
The memory monitor is on by default. To go back to the previous memory reading, add `-e USE_FSMV2_MEMORY_MONITOR=false` to the `docker run` command that starts the container. The flag is read at startup, so changing it means recreating the container. See [Container: Configuration](README.md#configuration).
{% endhint %}

The memory health check decides whether the container has the memory it needs. The Management Console shows the result in the Memory row of the Container card and, while the memory is degraded, as the [Memory status](README.md#memory-status) in its badge reason.

## When memory health is degraded

umh-core measures memory once per second. Memory health is degraded while any of these readings is past its threshold:

- Instance memory or Machine memory: the container is close to its memory limit, or the whole machine is close to full.
- Memory pressure: processes in the container wait for memory.
- OOM kills: the kernel stopped a process in the container because memory ran out.

[Container: Memory thresholds](README.md#memory-thresholds) gives the value of each reading and when it is measured.

[Container Shows Degraded: Memory](container-shows-degraded.md#memory) says what to do for each status.

## Metrics

The memory monitor reports each reading as a Prometheus gauge. See [Container: Memory monitor gauges](README.md#memory-monitor-gauges).

## With the memory monitor turned off

With `USE_FSMV2_MEMORY_MONITOR=false`, memory health is judged on one number: the memory the container uses, as a share of its memory limit, or of the machine's memory when the container has no limit. The memory degrades above 80% and recovers at or below 80%.

While the memory is degraded, the badge reason of the Container card reads `Memory degraded: Memory utilization critical`, and a new bridge waits to start with the same reason. Raise the memory limit of the container, or remove bridges or flows. [Sizing Guide: Memory](../../../production/sizing-guide.md#memory) lists how much memory UMH Core needs.

The Memory row shows no 60-second means and has no info button, and the [memory monitor gauges](README.md#memory-monitor-gauges) do not exist.
