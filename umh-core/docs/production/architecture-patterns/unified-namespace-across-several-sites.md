# Unified Namespace Across Several Sites

You can run UMH across several sites by connecting UMH Core instances to each other. Each site runs its own UMH Core instance, for example at the edge, in each plant and at a central site in the cloud. **Instance bridges** connect the instances and copy data between them, so the central site can have the data of every plant in its [Unified Namespace](../../usage/unified-namespace/README.md).

```mermaid
flowchart LR
    E["Edge site<br/>UMH Core with its Unified Namespace<br/>bridges read from machines and PLCs"]
    P["Plant site<br/>UMH Core with its Unified Namespace<br/>bridges read from the MES and ERP"]
    C["Central site<br/>UMH Core with its Unified Namespace<br/>write flows and stream processors"]
    E -- "instance bridge" --> P
    P -- "instance bridge" --> C
```

## How it works

- Every site runs one UMH Core instance with its own Unified Namespace. The bridges of a site read from its machines and business systems.
- You create an instance bridge from two [stand-alone flow](../../usage/data-flows/stand-alone-flow.md) templates in the Management Console: `uns_instance_bridge_sender` on the instance that sends the data and `uns_instance_bridge_receiver` on the instance that receives it. Both are listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md).
- The sending site opens the connection over HTTPS, so it needs outbound access only. An nginx at each site forwards the requests. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add it next to UMH Core. Allow only your own sites to reach the receiving path, for example with TLS client certificates.
- Every message keeps its topic, so a machine has the same topic in every instance its data reaches. The data of an edge site reaches the central site through the plant site.
- Create the same [data models and data contracts](../../usage/data-modeling/data-contracts.md) on every instance that the data reaches.

## When a site is offline

- Each site keeps running on its own. When the plant site or the central site is unavailable, an edge site still reads its machines, stores the data and runs its write flows.
- While the connection is down, the data waits in the sending instance. When the connection returns, the receiving instance gets everything it missed. A new instance keeps seven days of data, see [Disk](../sizing-guide.md#disk) in the Sizing Guide.
- After a connection drops, a message can arrive twice. Systems that read the data at the receiving site should handle duplicates.

## The broker in each instance

Each UMH Core instance includes a Kafka-compatible broker, [Redpanda](../../usage/unified-namespace/redpanda.md). It stores the instance's Unified Namespace and keeps the data while a connection to another site is down.

## Related

- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [High Availability](../high-availability.md) -- recovery from container and node failures
