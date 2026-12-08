# Unified Namespace Across Several Sites

You can run UMH across several sites by connecting UMH Core instances to each other. Each instance has its own [Unified Namespace](../../usage/unified-namespace/README.md) and can run at the edge, in a plant or in the cloud. **Instance bridges** connect the instances and copy data between them, so one instance can have the data of other instances in its Unified Namespace.

In the example below, three instances connect in a chain: Edge, Plant and Central.

```mermaid
flowchart BT
    C["Central<br/>UMH Core with its Unified Namespace<br/>write flows and stream processors"]
    P["Plant<br/>UMH Core with its Unified Namespace<br/>bridges read from the MES and ERP"]
    E["Edge<br/>UMH Core with its Unified Namespace<br/>bridges read from machines and PLCs"]
    P -->|"instance bridge<br/>Plant opens the connection"| C
    E -->|"instance bridge<br/>Edge opens the connection"| P
```

The arrows show which instance opens the connection, not which way data moves. Data can also move the other way, see [How data moves between instances](#how-data-moves-between-instances).

## How it works

- Every instance has its own Unified Namespace. The bridges of an instance read from its machines and business systems.
- An instance bridge connects two instances. One instance accepts the connection. The other opens it and needs outbound access only. Data can move in both directions, but the same instance always opens the connection.
- This is the reverse of how a plant floor usually connects. With OPC UA, Modbus TCP or EtherNet/IP, the supervising side opens the connection down to the PLC. UMH Core works the same way: as an OPC UA, Modbus TCP or EtherNet/IP client, it opens the connection to the PLC. Across sites, the instance closer to the machines usually opens the connection to the instance above it, so the firewall in front of it needs no inbound rule. [OPC UA Reverse Connect](https://reference.opcfoundation.org/specs/OPC-10000-6/7.1.3) works the same way: the server opens the connection, so it needs no open inbound port.
- Which instance opens the connection depends on the instance bridge, not on the instance. An instance can open the connection on one instance bridge and accept it on another. In the diagram, Plant opens the connection to Central and accepts the connection from Edge.
- An instance bridge is a pair of [stand-alone flows](../../usage/data-flows/stand-alone-flow.md), one on each instance. The table below lists them for each direction.
- At each instance that accepts connections, an nginx forwards the incoming requests to the instance bridge. Terminate TLS and check who connects at the nginx, because the HTTP inputs in UMH Core have no built-in authentication. See [Network Security](../security/umh-core/deployment-security.md#network-security) in the umh-core security page. You configure TLS, the certificates and the access rules, and you keep any credentials or tokens that your instance bridges use safe. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add it next to UMH Core. Allow only your own instances that open connections to reach the paths of the accepting instance, for example with TLS client certificates.
- Every message keeps its topic, so a machine has the same topic in every instance its data reaches. In the diagram, the data of Edge reaches Central through Plant.
- Create the same [data models and data contracts](../../usage/data-modeling/data-contracts.md) on every instance that the data reaches.

## How data moves between instances

In both directions, the opening instance connects over HTTPS.

| Direction | On the instance that opens the connection | On the instance that accepts it |
| --- | --- | --- |
| The opening instance sends data | Reads the Unified Namespace and sends the messages in batches with HTTP POST, through the `http_client` output. Template: `uns_instance_bridge_sender`. | Receives the batches with the `http_server` input and writes them to its Unified Namespace. Template: `uns_instance_bridge_receiver`. |
| The opening instance receives data back | Custom setup, no template: polls the accepting instance with HTTP GET and writes the data it gets to its Unified Namespace. | Answers the GET requests of each opening instance with an HTTP server, with the data meant for that instance. |

The templates for the first direction are in the Management Console and listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md). The second direction has no template yet. Set it up together with the UMH team, see [Get help](../../get-help.md).

## When an instance is offline

- Each instance keeps running on its own. When the instance at the other end of an instance bridge is unavailable, the other instance still reads from its own machines and business systems, stores the data and runs its write flows.
- From the opening instance to the accepting instance, the data waits in the opening instance while the connection is down. When the connection returns, the accepting instance gets the data that the opening instance still keeps. A new instance keeps seven days of data, and a byte cap can shorten that under heavy load. An older `config.yaml` without `defaultTopicCleanupPolicy` uses `compact` instead and keeps only the latest message per key. See [Disk](../sizing-guide.md#disk) in the Sizing Guide.
- After a connection drops, a message can arrive twice. Systems that read the data at the accepting instance should handle duplicates.

## The broker in each instance

Each UMH Core instance includes a Kafka-compatible broker, [Redpanda](../../usage/unified-namespace/redpanda.md). It stores the instance's Unified Namespace and keeps the data while a connection to another instance is down.

## Related

- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [High Availability](../high-availability.md) -- recovery from container and node failures
