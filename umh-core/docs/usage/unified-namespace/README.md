# Topics and Messages

The Unified Namespace (UNS) is the one place in an instance where all data is published, organized by topic. Bridges and flows publish messages to it, and other flows and systems subscribe to the topics they need without connecting to the source. The [UMH website](https://www.umh.app/solutions/unified-namespace) explains why manufacturers use one.

The Unified Namespace is a [product feature](../../product-features-and-supported-paths.md).

| Page | What it explains |
|---|---|
| [Topic Convention](topic-convention.md) | The parts of a topic, the characters it allows and how to match topics with a pattern |
| [Message Format](payload-formats.md) | What a message with one time-series value or one relational record contains |
| [Message Metadata](metadata-and-tracing.md) | Which bridge, device tag and data contract a message comes from |

The [Topic Browser](topic-browser.md) shows the topics of your instances and their latest messages. [Redpanda](redpanda.md) stores the messages.
