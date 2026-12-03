# Unified Namespace Across Several Sites

{% hint style="info" %}
This pattern applies when you run UMH Core on more than one layer, for example at the edge, in each plant and at a central site, and the higher layers need the data of the lower ones. If you run one instance per site and each site only uses its own data, you do not need it.
{% endhint %}

## The problem

A company with several plants wants the data of every plant in one place, for example at a central site in the cloud. Each plant still needs its own data while the connection to the central site is down. The networks of the lower layers often allow outbound connections only.

## The solution

Run one UMH Core instance per layer or site. Each instance has its own [Unified Namespace](../../usage/unified-namespace/README.md). The bridges of a site read from its machines and business systems and publish to the Unified Namespace of that site's instance. An **instance bridge** copies the Unified Namespace of a lower instance into the Unified Namespace of the next higher one. An instance bridge is a pair of [stand-alone flows](../../usage/data-flows/stand-alone-flow.md). It is named after the templates it is created from and is not one of the [bridges](../../usage/data-flows/bridges.md) of the Bridges page.

![Three UMH Core instances at an edge site, a plant site and a central site, each with its own Unified Namespace. An instance bridge connects the edge site to the plant site, and another connects the plant site to the central site. The lower site opens each connection.](./images/uns-across-several-sites.svg)

### How data moves between instances

The Management Console has a template for each end of an instance bridge. Both are listed in [Supported Protocols and Systems](../../reference/supported-protocols-and-systems.md):

- On the lower instance, a stand-alone flow from `uns_instance_bridge_sender` reads every message of the local Unified Namespace with the `kafka` input. It collects messages into batches of up to 64 kB or 5 seconds, keeps the metadata of each message, compresses the batch with LZ4 and writes it with the `http_client` output as an HTTP POST to the nginx of its own site, at `http://nginx/egress/uns_sync/`.
- The nginx of the lower site passes the request over HTTPS to the nginx of the higher site, at `/ingress/uns_sync/`.
- On the higher instance, a stand-alone flow from `uns_instance_bridge_receiver` accepts the request with the `http_server` input on port 8040. It decompresses the batch, restores the metadata of each message and publishes the messages with the `uns` output to the Unified Namespace of the higher instance.

![The stand-alone flow uns_instance_bridge_sender reads the Unified Namespace of the lower instance with the kafka input and writes with the http_client output over HTTPS through nginx to the stand-alone flow uns_instance_bridge_receiver on the higher instance, which publishes to that instance's Unified Namespace with the uns output.](./images/uns-instance-bridge.svg)

Each message keeps its UNS topic, so a machine's topic, with its full location path, is the same in every instance it reaches. A plant instance copies everything in its Unified Namespace, including the messages it got from the edge instances. The data of an edge site therefore reaches the central site through the plant site. One receiver accepts requests from several lower instances.

You configure both nginx servers yourself. [Nginx](../deployment/docker-compose/additional-services/nginx.md) shows how to add nginx next to UMH Core and route a path to a port of the UMH Core container. The `http_server` input does not authenticate requests, so restrict access to the ingress path in nginx, for example with TLS client certificates.

### Who opens the connection

The lower site opens every connection: its nginx sends HTTPS requests to the nginx of the higher site. The lower site needs outbound HTTPS only. The higher site accepts inbound HTTPS on its nginx, and port 8040 of its UMH Core container only needs to be reachable from that nginx.

Data moves only from the instance that opens the connection to the instance that accepts it. The receiving end of an instance bridge is an HTTP server, so a site that may only open outbound connections can pass its data to a higher site but cannot get data from it.

## What the pattern guarantees

### When the connection drops

The sender stores its position in the Unified Namespace of the lower instance only after the higher instance has confirmed the batch. The receiver confirms a batch with HTTP 200 only after the `uns` output has written every message of the batch to the Unified Namespace of the higher instance. Otherwise the receiver answers with an error, and the sender reads the same messages again and repeats the request.

While the connection is down, the messages wait in the Unified Namespace of the lower instance. When the connection returns, the sender continues from the last confirmed position. This also holds after either instance restarts, because the position is stored in the lower instance's Unified Namespace on the `/data` volume.

The time a lower site can stay disconnected without losing data is its retention. A new instance keeps seven days of messages. Messages older than the retention are deleted before the sender reaches them. An instance whose `config.yaml` has no `defaultTopicCleanupPolicy` keeps only the latest message per topic instead. [Disk](../sizing-guide.md#disk) in the Sizing Guide explains both settings and how to change the retention.

Delivery is at least once. When the higher instance has stored a batch but its answer does not reach the lower instance, the sender repeats the request and the higher instance stores the batch a second time. Systems that read the data at the higher site have to handle duplicate messages.

The first time a sender starts, it begins at the oldest message the lower instance still keeps. The first deployment therefore copies the whole retained history of the lower instance.

### When the higher site is unavailable

Each instance runs without the others. Bridges publish to the Unified Namespace of their own instance, and stream processors and write flows subscribe to the Unified Namespace of their own instance. When the plant site or the central site is down, an edge site still reads from its machines, stores the data and runs its write flows. Only its sender waits for the connection.

### Validation at the higher instance

The `uns` output of the receiver validates each message against the [data contracts](../../usage/data-modeling/data-contracts.md) of the higher instance, as it does for every message written to its Unified Namespace. Create the same data models and data contracts on every instance that the data reaches. When the higher instance does not have the data contract version that a message names, it stores the message without validation and sets the metadata `data_contract_bypassed` to `true`.

## Why each instance has its own Unified Namespace

A separate Kafka cluster between the layers is not needed. The Redpanda embedded in each instance is both the buffer that keeps messages while a connection is down and the log the sender reads from. The embedded Redpanda also gives guarantees that a broker outside UMH Core does not:

- **Every message is validated before it is stored.** Bridges, stream processors and the receiver of an instance bridge write through the `uns` output, which checks the UNS topic and the data contract of each message before Redpanda stores it. A message written to an external broker skips this check. [Why is Kafka (Redpanda) embedded](../../umh-core-vs-classic-faq.md#why-is-kafka-redpanda-embedded-instead-of-its-own-container) explains the design.
- **Data models, data contracts and write flows depend on it.** A write flow subscribes to topics of its own instance's Unified Namespace, and its topic patterns must name a data contract that exists on that instance ([Topic validation](../../usage/data-flows/write-flow.md#topic-validation)). A write flow at the central site can use the data of every plant only when that data is in the central instance's Unified Namespace.
- **The Kafka port is meant for the processes in the container.** Redpanda advertises its Kafka address as `127.0.0.1`, so another instance or an external Kafka client cannot use it as a shared broker. The instance bridge uses HTTP for this reason.

## Scaling the central site

UMH Core runs Redpanda as a single node. Several instances do not form a cluster, and one Unified Namespace does not span several instances. The central instance therefore grows with a larger machine:

- Plan CPU and memory for the flows of the central instance with the [Sizing Guide](../sizing-guide.md). One receiver counts as one flow, whatever the number of lower sites it accepts requests from.
- Plan the disk of the central instance for the sum of the message rates of all sites it gets data from. The disk formula is in [Disk](../sizing-guide.md#disk).
- For recovery from container and node failures, see [High Availability](../high-availability.md).

When one machine is not enough, split the plants across several central instances. Each central instance then holds the data of its own plants only. UMH Core does not combine their Unified Namespaces.

## When this pattern does not apply

- **All your data is used at the site where it is collected.** A single instance per site needs no instance bridge.
- **A lower site needs data from a higher site, and the lower site may only open outbound connections.** An instance bridge moves data only toward the site that accepts the connection.

## Related

- [Redundant Data Collection](redundant-data-collection.md) -- two instances that read from redundant PLCs
- [High Availability](../high-availability.md) -- infrastructure-level recovery (container restarts, storage, node rescheduling)
- [Sizing Guide](../sizing-guide.md) -- CPU, memory and disk per instance
- [Architecture Patterns](README.md) -- overview of all deployment patterns
