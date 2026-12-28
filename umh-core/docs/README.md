# Introduction

UMH is a data integration layer for manufacturing. It connects PLCs, sensors, MES, ERP and databases to one Unified Namespace (UNS), so that each system is connected once and its data is available to every other system.

If you run the older Kubernetes version, see [UMH Core vs UMH Classic](umh-core-vs-classic-faq.md).

## What UMH consists of

| Part | What it is | Where it runs |
| --- | --- | --- |
| UMH Core | One Docker container that reads from and writes to your systems and holds the Unified Namespace. One running container is an *instance*. | On your hardware, for example an edge gateway, a server or a virtual machine |
| [Management Console](https://management.umh.app) | The web application to configure and monitor all your instances | Operated by UMH |
| [Historian](usage/historian/README.md) | A plugin that stores time-series data in TimescaleDB, where you query it with SQL | The database runs on your infrastructure |

Inside the UMH Core container, [Redpanda](usage/unified-namespace/redpanda.md) stores the messages of the Unified Namespace, Benthos runs the bridges and flows, and the [agent](usage/instances/agent/README.md) starts and watches them.

UMH Core is open source under the Apache License 2.0. The source code is on [GitHub](https://github.com/united-manufacturing-hub/united-manufacturing-hub). The Management Console is not open source, and [Plan Comparison](management-console/billing-and-plans/plan-comparison.md) shows what each plan includes.

UMH Core does not include dashboards, an MQTT broker or a database. You connect the ones you use. It is not a control system and must not be used for safety functions.

## How it works

```mermaid
flowchart LR
    SRC["PLCs, sensors, MES, ERP"] -->|read flow| UNS["Unified Namespace"]
    UNS -->|write flow| DST["Databases, cloud, MES, PLCs"]
    UNS <-->|stand-alone flow| CALC["Calculated values"]
```

1. **Connect.** A [bridge](usage/data-flows/bridges.md) connects one external system. Its read flow reads from the system and publishes to the Unified Namespace. Its write flow subscribes to topics and writes to the system. [Supported Protocols and Systems](reference/supported-protocols-and-systems.md) lists the templates, such as OPC UA, S7 and Modbus.
2. **Model.** Each value has its own [topic](usage/unified-namespace/topic-convention.md), which says where it comes from and what it is, for example `umh.v1.enterprise.chicago.packaging.line-1.pump-01._pump_v1.inlet_temperature`. A [data model](usage/data-modeling/README.md) defines which values a pump has, and its data contract rejects messages that don't match. Data without a model goes to `_raw`, which is not validated.
3. **Transform.** A bridge converts data while it reads or writes. A [stand-alone flow](usage/data-flows/stand-alone-flow.md) calculates new values from data that is already in the Unified Namespace.
4. **Deliver.** Write flows deliver data to databases, cloud services and machines. [Write Flow](usage/data-flows/write-flow.md) explains what happens to a message when a write fails.

## Start here

| You want to | Go to |
| --- | --- |
| Try UMH with a first instance and a first bridge | [Getting Started](getting-started/README.md) |
| Connect systems, model data and manage users in the Management Console | [User Guide](usage/about.md) |
| Plan, install, monitor, secure or assess UMH Core | [Deployment Guide](production/about.md) |
| Know what we promise for a feature before you build on it | [Support Status of Features](product-features-and-supported-paths.md) |
| Contact us or the community | [Get Help](get-help.md) |

The [UMH website](https://www.umh.app/solutions/unified-namespace) explains why manufacturers use a Unified Namespace, and the [course on learn.umh.app](https://learn.umh.app/featured/) teaches the concepts behind it.
