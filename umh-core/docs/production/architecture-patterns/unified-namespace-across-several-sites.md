# Unified Namespace Across Several Sites

You can run UMH across several sites by connecting UMH Core instances to each other. Each instance has its own [Unified Namespace](../../usage/unified-namespace/README.md) and can run at the edge, in a plant or in the cloud. **Instance bridges** connect the instances and copy data between them, so one instance can have the data of other instances in its Unified Namespace. Instance bridges built from the templates in the Management Console are the supported path to connect UMH Core instances.

In the example below, three instances connect in a chain: Edge, Plant and Central.

```mermaid
flowchart BT
    C["Central<br/>UMH Core with its Unified Namespace<br/>write flows and stand-alone flows"]
    P["Plant<br/>UMH Core with its Unified Namespace<br/>bridges read from the MES and ERP"]
    E["Edge<br/>UMH Core with its Unified Namespace<br/>bridges read from machines and PLCs"]
    P -->|"instance bridge<br/>Plant opens the connection"| C
    E -->|"instance bridge<br/>Edge opens the connection"| P
```

The arrows show which instance opens the connection, not which way data moves. Data can also move the other way, see [How data moves between instances](#how-data-moves-between-instances).

## How it works

- Every instance has its own Unified Namespace. Its bridges read from external systems, such as PLCs, the MES or the ERP.
- An instance bridge connects two instances. One instance accepts the connection. The other opens it and needs outbound access only. Data can move in both directions, but the same instance always opens the connection.
- Which instance opens the connection depends on your network. Many sites require that a lower network zone makes only outgoing connections and accepts no incoming ones, following zone models such as the Purdue model and IEC 62443. In that case, the instance closer to the machines opens the connection to the instance above it.
- Which instance opens the connection is set per instance bridge, not per instance. An instance can open the connection on one instance bridge and accept it on another. In the diagram, Plant opens the connection to Central and accepts the connection from Edge.
- An instance bridge is a pair of [stand-alone flows](../../usage/data-flows/stand-alone-flow.md), one on each instance, not a separate feature of UMH Core. The table below lists them for each direction. Only the direction with templates is a supported path.
- The `http_server` input on the accepting instance has no built-in authentication.
- We recommend that you handle authentication and TLS termination in a reverse proxy, such as nginx or HAProxy, in front of each accepting instance. The reverse proxy is not part of UMH Core. Securing the instance bridge is ultimately your responsibility, see [Exposed HTTP Inputs](../security/umh-core/hardening.md#exposed-http-inputs). You run the reverse proxy and configure TLS, the certificates and the access rules, and you keep any credentials or tokens that your instance bridges use safe. Allow only your own instances that open connections to reach the accepting instance, for example with TLS client certificates. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add nginx next to UMH Core.
- The templates don't change the topic, so a machine has the same topic in every instance its data reaches. In the diagram, the data of Edge reaches Central through Plant.
- Sometimes a different topic structure on the accepting instance makes sense, for example when the topics of the opening instance have no clear structure. Set that up together with the UMH team.
- Create the same [data models and data contracts](../../usage/data-modeling/data-contracts.md) on every instance that the data reaches.

## How data moves between instances

In both directions, the opening instance connects over HTTP, and over HTTPS when a reverse proxy with TLS stands in front of the accepting instance.

| Direction | On the instance that opens the connection | On the instance that accepts it |
| --- | --- | --- |
| The opening instance sends data | Reads the Unified Namespace and sends the messages in batches with HTTP POST, through the `http_client` output. Template: `uns_instance_bridge_sender`. | Receives the batches with the `http_server` input and writes them to its Unified Namespace. Template: `uns_instance_bridge_receiver`. |
| The opening instance receives data back | Custom setup, no template: polls the accepting instance with HTTP GET and writes the data it gets to its Unified Namespace. | Answers the GET requests of each opening instance with an HTTP server, with the data meant for that instance. |

The templates for the first direction are in the Management Console and listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md). The second direction has no template. Set it up together with the UMH team, see [Get Help](../../get-help.md).

## When an instance is offline

- Each instance keeps running on its own. When the instance at the other end of an instance bridge is unavailable, the other instance still reads from its external systems, stores the data and runs its write flows.
- While the connection is down, the data waits in the Unified Namespace of the opening instance. A new instance keeps it for seven days, see [Disk](../sizing-guide.md#disk) in the Sizing Guide. When the connection returns, the templates deliver every message still kept there at least once, so a message can arrive twice. Systems that read the data at the accepting instance should handle duplicates.

## Related

- [Unified Namespace](../../usage/unified-namespace/README.md) -- how each instance stores its data
- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [High Availability](../high-availability.md) -- recovery from container and node failures
