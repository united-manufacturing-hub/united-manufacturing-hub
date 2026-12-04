# Unified Namespace Across Several Sites

You can run UMH across several sites by connecting UMH Core instances to each other. Each site runs its own UMH Core instance, for example at the edge, in each plant and at a central site in the cloud. An **instance bridge** copies the data of one instance into the next higher one, so the central site has the data of every plant in its [Unified Namespace](../../usage/unified-namespace/README.md). You do not need a separate Kafka cluster or MQTT broker between the sites.

```mermaid
flowchart LR
    E["Edge site<br/>UMH Core with its Unified Namespace<br/>bridges read from machines and PLCs"]
    P["Plant site<br/>UMH Core with its Unified Namespace<br/>bridges read from the MES and ERP"]
    C["Central site<br/>UMH Core with its Unified Namespace<br/>write flows and stream processors"]
    E -- "instance bridge<br/>opened by the edge site" --> P
    P -- "instance bridge<br/>opened by the plant site" --> C
```

## How it works

- Every site runs one UMH Core instance with its own Unified Namespace. The bridges of a site read from its machines and business systems.
- You create an instance bridge from two [stand-alone flow](../../usage/data-flows/stand-alone-flow.md) templates in the Management Console: `uns_instance_bridge_sender` on the lower instance and `uns_instance_bridge_receiver` on the higher one. Both are listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md).
- The lower site opens the connection over HTTPS, so it needs outbound access only. An nginx at each site forwards the requests. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add it next to UMH Core. Allow only your own sites to reach the receiving path, for example with TLS client certificates.
- Every message keeps its topic, so a machine has the same topic in every instance its data reaches. The data of an edge site reaches the central site through the plant site.
- Create the same [data models and data contracts](../../usage/data-modeling/data-contracts.md) on every instance that the data reaches.

## When a site is offline

- Each site keeps running on its own. When the plant site or the central site is unavailable, an edge site still reads its machines, stores the data and runs its write flows.
- While the connection is down, the data waits in the lower instance. When the connection returns, the higher instance receives everything it missed. A new instance keeps seven days of data, see [Disk](../sizing-guide.md#disk) in the Sizing Guide.
- After a connection drops, a message can arrive twice. Systems that read the data at the higher site should handle duplicates.

## Why not a separate broker between the sites

Each UMH Core instance already has a broker that keeps the data while a connection is down. It checks the topic and the data contract of every message before storing it, which a broker outside UMH Core does not do. Data models, data contracts and write flows work on the data in their own instance's Unified Namespace. With the data of every plant in the central instance, you can model, validate and act on all of it there. [Why is Kafka (Redpanda) embedded](../../umh-core-vs-classic-faq.md#why-is-kafka-redpanda-embedded-instead-of-its-own-container) explains the design.

## Limits

- Data moves toward the site that accepts the connection. A site that may only open outbound connections can send its data to a higher site, but cannot receive data from it.

## Related

- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [High Availability](../high-availability.md) -- recovery from container and node failures
