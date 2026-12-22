# Introduction

> **Looking for the old Kubernetes Helm stack?** See the [UMH Core vs UMH Classic FAQ](umh-core-vs-classic-faq.md) to understand which edition fits your project and the current migration path.

## What is UMH Core?

UMH Core is a **single Docker container that turns any PC, VM, or edge gateway into an Industrial Data Hub**.

In manufacturing, every system speaks a different language - PLCs use OPC UA, sensors use Modbus, MES systems use REST APIs. Connecting them all creates a tangled mess of point-to-point integrations. Change one thing, break ten others.

UMH Core creates a **Unified Namespace (UNS)** - a central data backbone where all your industrial data lives in one organized, validated place. Instead of 100 devices talking to each other (creating 1000s of connections), they all publish to one place, and consumers subscribe to what they need.

### What's Inside

That one Docker container includes everything you need:

* **Redpanda** – an embedded, Kafka-compatible broker that buffers every message.
* **Benthos-UMH** – a stream-processor engine with 50+ industrial connectors.
* **Agent** – a Go service that reads `config.yaml`, launches pipelines, watches health, and phones home to the Management Console.
* **S6 Supervisor** – keeps every subprocess alive and starts them in the correct order.

### Why teams pick UMH Core

| Benefit         | What it means in practice                                                                                               |
| --------------- | ----------------------------------------------------------------------------------------------------------------------- |
| **Simple**      | PLCs, sensors, ERP/MES, cloud services all talk to **one Unified Namespace (UNS)** instead of point-to-point spaghetti. |
| **Lightweight** | Runs on almost everything                                                                                               |
| **No lock-in**  | 100 % open-source stack: Redpanda, Benthos, S6, and much more                                                           |

### Core Concepts You'll Learn

Through our getting-started guide, you'll understand:

* **Instance** – A running UMH Core container identified by its location path
* **Management Console** – Cloud UI for deploying and managing instances without touching YAML
* **Unified Namespace (UNS)** – The event-driven data backbone that eliminates point-to-point connections
* **Bridge** – The gateway for external data into the UNS (**the ONLY way data enters**)
* **Topic** – How data is addressed: `location.contract.virtual_path.tag_name`
* **Tag** – A time-series data point (like a PLC variable or sensor reading)
* **Virtual Path** – Folder organization within topics for grouping related data
* **Data Model** – Templates that define and validate data structure
* **Data Contract** – Validation rules (`_raw` = no validation, `_modelname_v1` = enforced structure)

Advanced concepts (after getting-started):
* **Stream Processor** – Transforms messages already inside the UNS (e.g., device models → business models)
* **Stand-alone Flow** – Point-to-point when UNS buffering isn't wanted
* **State Machines** – Component lifecycle management (active/idle/degraded states)

### How It Works

```mermaid
flowchart LR
    subgraph Floor["Your Factory Floor"]
        PLC["PLCs (S7, Modbus)"]
        SEN["Sensors (OPC UA)"]
        MES["MES/ERP (REST)"]
    end
    subgraph Core["UMH Core"]
        UNS["Unified Namespace<br/>(organized data)"]
    end
    subgraph Sys["Your Systems"]
        DASH["Dashboards"]
        CLOUD["Cloud/MQTT"]
        DB["Databases"]
    end
    PLC -->|Bridge| UNS
    SEN -->|Bridge| UNS
    MES -->|Bridge| UNS
    UNS -->|Bridge| DASH
    UNS -->|Bridge| CLOUD
    UNS -->|Bridge| DB
```

1. **Bridges** connect PLCs, MES and other external systems to the UNS (50+ protocols supported) - they're the ONLY entry point
2. **Data flows** into organized topics: `enterprise.site.area.line._contract.virtual_path.tag`
3. **Models** validate critical data (optional but recommended for production)
4. **Consumers** subscribe to the data they need
5. **Configure** via Management Console UI or directly edit YAML files

_Every message is buffered, validated, and organized - no data loss, guaranteed structure._

## Getting Started

Sign up at [management.umh.app](https://management.umh.app) and deploy your first instance in 60 seconds through the UI.

**Prefer step-by-step learning?** Follow our progressive 4-step guide:

1. [**Install UMH Core**](getting-started/README.md) - One Docker command (5 minutes)
2. [**Connect Data**](getting-started/1-connect-data.md) - Create a Bridge and see data flow (10 minutes)
3. [**Organize Data**](getting-started/2-organize-data.md) - Scale from 1 to 1000s of tags automatically (15 minutes)
4. [**Validate Data**](getting-started/3-validate-data.md) - Add quality control with Data Models (20 minutes)

By the end, you'll have production-ready data pipelines with validation, organization, and monitoring.

## Documentation Structure

* [**User Guide**](usage/about.md) - Use UMH Core through the Management Console
  * [**Instances**](usage/instances/README.md) - The cards of an instance and its config file
  * [**Data Flows**](usage/data-flows/README.md) - Connect external systems and process data
  * [**Data Modeling**](usage/data-modeling/README.md) - Data models and data contracts
  * [**Topic Browser**](usage/unified-namespace/topic-browser.md) - The topics of your instances and their values
  * [**Unified Namespace**](usage/unified-namespace/README.md) - How topics are named and what their payloads contain
  * [**Historian**](usage/historian/README.md) - Store and query time-series data
  * [**Accounts and Access**](management-console/README.md) - Sign-in, users, permissions and billing
* [**Deployment Guide**](production/about.md) - Plan, install, connect, monitor, secure and assess UMH Core
  * [**Planning and Sizing**](production/plan-and-size.md) - Machines, disk and architecture
  * [**Install and Update**](production/deployment/README.md) - Docker and Docker Compose
  * [**Network and Connections**](production/security/umh-core/network-configuration.md) - Firewalls, proxies and certificate authorities
  * [**Monitoring**](production/monitoring.md) - Metrics for Prometheus
  * [**Security and Compliance**](production/security/README.md) - How UMH protects your data, and what is yours to secure
  * [**Reference**](reference/README.md) - Configuration, environment variables and the container

## Learn More About UNS

For deeper understanding of the concepts behind UMH Core:

* [**The Unified Namespace Course Series**](https://learn.umh.app/featured/) - 4-chapter comprehensive course
  * [Chapter 1: OT Foundations](https://learn.umh.app/lesson/chapter-1-the-foundations-of-the-unified-namespace-in-operational-technology/) - Automation pyramid challenges
  * [Chapter 2: The Rise of UNS](https://learn.umh.app/lesson/chapter-2-the-rise-of-the-unified-namespace/) - Core architecture principles
  * [Chapter 3: IT Foundations](https://learn.umh.app/lesson/chapter-3-the-foundations-of-the-unified-namespace-in-information-technology/) - Modern IT patterns
* [**Industrial IoT Architecture**](https://learn.umh.app/blog/cloud-native-technologies-on-the-edge-in-manufacturing/) - Edge computing in manufacturing
* [**MQTT vs UNS Comparison**](https://learn.umh.app/blog/what-is-mqtt-why-most-mqtt-explanations-suck-and-our-attempt-to-fix-them/) - Why data contracts matter

## Community & Support

* [**Get Help**](get-help.md) - Where to get help, and which contact fits which request
* [**GitHub Repository**](https://github.com/united-manufacturing-hub/united-manufacturing-hub) - Source code and issue tracking
* [**Management Console**](https://management.umh.app) - Web-based configuration and monitoring
* [**UMH Website**](https://www.umh.app/) - Company and product information
