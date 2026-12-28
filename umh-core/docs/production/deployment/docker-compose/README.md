# Docker Compose

This documentation describes how to deploy umh-core using Docker Compose as an alternative to the standard `docker run` command mentioned in the [Getting Started section](../../../getting-started/README.md).

Use Docker Compose when you want to keep the settings of the container in a file, or when you run other services next to umh-core, such as a database, Grafana or a reverse proxy. In these docs the file is called `docker-compose.yaml`. The [Docker Compose documentation](https://docs.docker.com/compose/) explains its format.

For the configuration we recommend to most deployments, see the [Recommended UMH Stack](additional-services/recommended-umh-stack.md).
