# Unified Namespace Across Several Sites

You can run UMH across several sites by connecting UMH Core instances to each other. Each site runs its own UMH Core instance, for example at the edge, in each plant and at a central site in the cloud. **Instance bridges** connect the instances and copy data between them, so the central site can have the data of every plant in its [Unified Namespace](../../usage/unified-namespace/README.md).

```mermaid
flowchart TB
    C["Central site<br/>UMH Core with its Unified Namespace<br/>write flows and stream processors"]
    P["Plant site<br/>UMH Core with its Unified Namespace<br/>bridges read from the MES and ERP"]
    E["Edge site<br/>UMH Core with its Unified Namespace<br/>bridges read from machines and PLCs"]
    C <-->|"instance bridge<br/>the plant site opens the connection"| P
    P <-->|"instance bridge<br/>the edge site opens the connection"| E
```

## How it works

- Every site runs one UMH Core instance with its own Unified Namespace. The bridges of a site read from its machines and business systems.
- An instance bridge connects two instances. One of them is the **upper instance** and accepts the connection. The other is the **lower instance** and opens it, so it needs outbound access only. Data can move in both directions, but the lower instance always opens the connection.
- The roles belong to an instance bridge, not to an instance. An instance in the middle can be the lower instance on one instance bridge and the upper instance on another. In the diagram, the plant site is the lower instance towards the central site and the upper instance towards the edge site.
- An instance bridge is a pair of [stand-alone flows](../../usage/data-flows/stand-alone-flow.md), one on each instance. The table below lists them for each direction.
- At each upper instance, an nginx forwards the incoming requests to the instance bridge. Terminate TLS and check who connects at the nginx, because the HTTP inputs in UMH Core have no built-in authentication. See [Network Security](../security/umh-core/deployment-security.md#network-security) in the umh-core security page. You configure TLS, the certificates and the access rules, and you keep any credentials or tokens that your instance bridges use safe. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add it next to UMH Core. Allow only your own lower instances to reach the paths of the upper instance, for example with TLS client certificates.
- Every message keeps its topic, so a machine has the same topic in every instance its data reaches. The data of an edge site reaches the central site through the plant site.
- Create the same [data models and data contracts](../../usage/data-modeling/data-contracts.md) on every instance that the data reaches.

## How data moves between sites

| Direction | Stand-alone flow on the lower instance | Stand-alone flow on the upper instance | Connection |
| --- | --- | --- | --- |
| Lower to upper instance | Reads the Unified Namespace and sends the messages in batches with HTTP POST. Template: `uns_instance_bridge_sender`. | Receives the batches with an HTTP server and writes them to its Unified Namespace. Template: `uns_instance_bridge_receiver`. | HTTPS, opened by the lower instance |
| Upper to lower instance | Custom setup, no template: polls the upper instance with HTTP GET and writes the data it receives to its Unified Namespace. | Answers the GET requests of each lower instance with an HTTP server, with the data meant for that instance. | HTTPS, opened by the lower instance |

The templates for the first direction are in the Management Console and listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md). The second direction has no template yet. Set it up together with the UMH team, see [Get help](../../get-help.md).

## When an instance is offline

- Each instance keeps running on its own. When the instance at the other end of an instance bridge is unavailable, the other instance still reads from its own machines and business systems, stores the data and runs its write flows.
- From a lower to an upper instance, the data waits in the lower instance while the connection is down. When the connection returns, the upper instance gets the data that the lower instance still keeps. A new instance keeps seven days of data, and a byte cap can shorten that under heavy load. An older `config.yaml` without `defaultTopicCleanupPolicy` uses `compact` instead and keeps only the latest message per key. See [Disk](../sizing-guide.md#disk) in the Sizing Guide.
- After a connection drops, a message can arrive twice. Systems that read the data at the upper instance should handle duplicates.

## The broker in each instance

Each UMH Core instance includes a Kafka-compatible broker, [Redpanda](../../usage/unified-namespace/redpanda.md). It stores the instance's Unified Namespace and keeps the data while a connection to another site is down.

## Related

- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [High Availability](../high-availability.md) -- recovery from container and node failures
