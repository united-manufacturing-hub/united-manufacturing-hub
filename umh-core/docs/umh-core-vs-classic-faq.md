# UMH Core vs UMH Classic

UMH Classic is the older version of UMH. It runs on Kubernetes and is installed with a Helm chart. UMH Core replaces it with one Docker container. To move, follow [Migration from Classic](production/migration-from-classic.md).

## What is different

| | UMH Classic | UMH Core |
|---|---|---|
| Installation | A Helm chart on Kubernetes, with many pods | One container on any machine that runs Docker |
| Isolation | One pod per component | One supervised process per component in the container. When one stops, it is restarted and the others keep running |
| Health | The state of the pods | A [state for each component](reference/state-machines.md), from its logs, metrics and configuration |
| Changing the configuration | Helm values and Node-RED flows | The Management Console or `config.yaml` |
| Node-RED, Grafana, MQTT broker | Part of the Helm chart | Not included. Run your own next to UMH Core |
| Open source | Only the Helm chart | UMH Core, under the Apache License 2.0 |
| Database | TimescaleDB, part of the Helm chart | Your own TimescaleDB, connected with the [Historian](usage/historian/README.md) plugin |

## Does UMH Core run on Kubernetes?

It can, but it doesn't need Kubernetes. [Install and Update](production/deployment/README.md) describes Docker and Docker Compose. [High Availability](production/high-availability.md) explains what happens when a container or a machine fails, and which storage a k3s cluster needs.

## How do I connect MQTT devices?

Run your own MQTT broker, such as HiveMQ CE or Mosquitto, and create a [bridge](usage/data-flows/bridges.md) that subscribes to its topics. A bridge can also publish data from the Unified Namespace to the broker, for applications that expect MQTT.

## Why is Redpanda part of the container?

[Redpanda](usage/unified-namespace/redpanda.md) stores the messages of the Unified Namespace. Bridges publish to it through an output that checks the topic and the data contract first. Clients that write to Redpanda directly would skip these checks.

## Where did Node-RED go?

Run it in its own container and update it when you want. For JavaScript inside a bridge, use the `nodered_js` processor. [Migration from Classic](production/migration-from-classic.md) shows how to move your flows.

## How do I connect two instances?

With instance bridges, see [Unified Namespace Across Several Sites](production/architecture-patterns/unified-namespace-across-several-sites.md).

## How do I look at the data?

In the [Topic Browser](usage/unified-namespace/topic-browser.md) of the Management Console. The [HTTP API](reference/http-api/README.md) gives programs access to the same topics, and the [Historian](usage/historian/README.md) stores time-series data for SQL queries.
