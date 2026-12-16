# Bridges do not start

A bridge that waits shows "Pending Creation" in the Management Console, and its status shows the reason. This page explains what each reason means and what to do.

Before umh-core starts a new bridge, it runs bridge admission. A new bridge waits when one of the instance's resources is degraded, when its resource health is not proven yet, or when the instance has reached its bridge limit. The reason says which of the three it is. Bridge admission is on only while `agent.enableResourceLimitBlocking` is `true`.

## What the reason says

- **Cannot start a new bridge: [cause and what to do]** — the instance's CPU or memory is degraded. The reason names every cause and what to do, the most important first. The instance's CPU and memory health show the full report with its numbers. [What to do for each CPU status](../instances/container/container-shows-degraded.md#cpu) and [Memory](../instances/container/container-shows-degraded.md#memory) explain each cause. If the reason says tasks are waiting for a free CPU core while the machine has free cores, see [CPU contention while cores are free](../instances/container/cpu-contention-while-cores-are-free.md).
- **CPU degraded: [message]** — the CPU is degraded, but umh-core has no CPU measurement to name a cause. If the message contains "CPU not measured", umh-core cannot read a file it needs to measure the CPU. [What to do for each CPU status](../instances/container/container-shows-degraded.md#cpu) says how to check that file.
- **Memory degraded: Memory utilization critical** — memory is short. This reason appears only when the memory monitor is turned off (`USE_FSMV2_MEMORY_MONITOR=false`). Free memory on the host, or raise the container's memory limit.
- **Memory degraded: [any other message]** — umh-core has no memory reading, so it cannot name a cause. [Memory status](../instances/container/README.md#memory-status) explains this case.
- **Disk degraded: [message]** — the disk is short. Free space on the volume, or make the volume larger.
- **Resource health not proven yet** — umh-core has not yet shown the instance's resources to be healthy. A bridge always waits for this proof, so a fresh instance starts no bridges until its first health readings arrive. If the reason stays at "no health reading yet", the instance cannot read its own resources: use the emergency setting below and report it to UMH through [Get Help](../../get-help.md). The reason "instance not active yet" means the container has not reached the active state; the same advice applies. The reasons "container monitor not available", "container health status unavailable" and "CPU cores not measured yet" also mean umh-core has no reading yet. The same advice applies.
- **Cannot create bridge - limit exceeded (N bridges maximum with X CPU cores, 1 core reserved for Redpanda)** — the instance has reached its bridge limit. The count includes the bridges already created, running or stopped, and the waiting bridges listed before this one in config.yaml. [Bridge limit](#bridge-limit) explains the limit and what raises it.

## What to do

1. Read the reason on the bridge's status.
2. Fix the resource it names. For CPU, follow [What to do for each CPU status](../instances/container/container-shows-degraded.md#cpu). For the bridge limit, see [Bridge limit](#bridge-limit).
3. Wait. The bridge starts on its own once the resource is healthy again, or once the instance runs fewer bridges than its limit. Nothing needs to be redeployed.

## Bridge limit

An instance starts at most `(CPU cores − 1) × 5` bridges, rounded down: 15 on 4 cores, 7 with a CPU limit of 2.5 cores. CPU cores means the container's CPU limit. Without a limit, it means the cores the container may use: all of the machine's cores, or the cores it is pinned to with a cpuset. A container pinned to 2 of 8 cores starts at most 5 bridges. More cores raise the limit.

The limit is a safety cap: a machine sized by the limit alone is too small. The limit counts bridges, not workload: a bridge reading 10 tags counts the same as one reading 10,000. Stopped bridges and waiting bridges listed earlier in `config.yaml` count too. Stand-alone flows and stream processors do not. To size the machine, see the [Sizing Guide](../../production/sizing-guide.md).

## Emergency settings: Turn off bridge admission

Only if the bridge is needed now, use the emergency setting *Turn off bridge admission* (`agent.enableResourceLimitBlocking: false`). It turns off all three checks, including the bridge limit. Edit the instance's [Config File](../instances/edit-the-config-file.md):

```yaml
agent:
  enableResourceLimitBlocking: false
```

The setting takes effect without a restart. While it is `false`, the instance shows as degraded with the reason "Bridge admission is off", so the setting is not left in place by accident. The setting is an [emergency setting](../../product-features-and-supported-paths.md#emergency-settings): while bridge admission is off, nothing stops a new bridge from loading an instance that is already short on resources. Set it back to `true` once the resource problem is fixed.

## After a restart

After a restart, every bridge waits until the instance's resource health is proven. The first bridges in config.yaml order then start, up to the bridge limit. The rest keep waiting with the limit reason, and each starts once the instance runs fewer bridges than its limit, for example after another bridge is removed.
