# About the User Guide

Use UMH through the Management Console. This guide is for the people who connect PLCs and other external systems, model and browse data, query the Historian and manage accounts. To install or secure it, see the [Deployment Guide](../production/about.md).

| Section | What you do there |
| --- | --- |
| [Instances](instances/README.md) | Read an instance's cards, such as Agent, Container, Communicator and Redpanda, add the [Historian](historian/README.md) plugin, and edit its config file |
| [Data Flows](data-flows/README.md) | Connect external systems with bridges, and move data with stream processors and stand-alone flows |
| [Data Modeling](data-modeling/README.md) | Define data models and data contracts, calculate new values from them, and look up how [topics are named and what messages contain](unified-namespace/README.md) |
| [Topic Browser](unified-namespace/topic-browser.md) | Browse the topics of your instances and their values |
| [Accounts and Access](../management-console/README.md) | Sign in, invite colleagues, assign roles and manage your plan |

The bridge pages show how to add a protocol in the Management Console, and [Supported Protocols and Systems](../reference/supported-protocols-and-systems.md) lists the templates it offers. Every field and option of a protocol is in the [benthos-umh docs](https://docs.umh.app/benthos-umh).
