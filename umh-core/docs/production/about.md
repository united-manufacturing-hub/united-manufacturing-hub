# About the Deployment Guide

Install, connect, monitor, secure and assess UMH Core. This guide is for IT, security, monitoring and architecture teams. To use the product through the Management Console, see the [User Guide](../usage/about.md).

| Section | What you do there |
| --- | --- |
| [Planning and Sizing](plan-and-size.md) | Choose a machine, plan the Historian's disk and pick an architecture |
| [Install and Update](deployment/README.md) | Install UMH Core with Docker or Docker Compose, update it, change its container settings and migrate from UMH Classic |
| [Network and Connections](security/umh-core/network-configuration.md) | Allowlist the hosts UMH Core reaches, connect through a proxy and add your corporate CA |
| [Monitoring](monitoring.md) | Collect the metrics with Prometheus and keep the CPU health measurable |
| [Security and Compliance](security/README.md) | Assess how the Management Console and umh-core are protected, and harden your deployment |
| [Reference](../reference/README.md) | Look up `config.yaml` keys, environment variables, state machines, files and logs, and cryptography |
