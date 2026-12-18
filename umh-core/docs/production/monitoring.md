# Monitoring

This section explains how to watch UMH Core instances from your own monitoring system.

| Page | What it answers |
| --- | --- |
| [Metrics](../usage/instances/agent/metrics.md) | How to read the Prometheus metrics an instance serves on port 8080, and how umh-core names them |
| [Enable CPU Pressure Stats](../usage/instances/container/enable-cpu-pressure-stats.md) | How to switch on the Linux pressure stats that the CPU health check reads |
| [CPU Contention While Cores Are Free](../usage/instances/container/cpu-contention-while-cores-are-free.md) | What the CPU contention status means and how to lower the pressure |

The instance details page in the Management Console shows the health of each component on its card. When the Container card shows Degraded, see [Container Shows Degraded](../usage/instances/container/container-shows-degraded.md). When a data flow shows Degraded, see [Data Flow Shows Degraded](../usage/data-flows/data-flow-shows-degraded.md).

Each process in the container writes its logs to its own directory. [Files and Logs in the Container](../reference/container-layout.md) lists them.
