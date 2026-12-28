# Grafana

In this example you'll learn how to add Grafana to a umh-core Docker Compose stack. If you're not sure about umh-core and Docker Compose stacks, start with [Set Up with Docker Compose](../setup.md).

[Grafana](https://grafana.com/) is an open-source visualization platform. It draws charts and dashboards from a data source, such as the TimescaleDB database that the Historian writes umh-core data to.

Grafana's admin account defaults to `admin` / `admin`, and port 3000 is published to the host. The variable names follow Grafana's `GF_<SECTION>_<KEY>` convention, documented in the [Grafana configuration reference](https://grafana.com/docs/grafana/latest/setup-grafana/configure-grafana/).

## Complete docker-compose.yaml

umh-core with Grafana. Copy this into `docker-compose.yaml` and fill in the fields marked `TODO`.

> **IMPORTANT:** Compose refuses to start the stack until you set `GRAFANA_ADMIN_PASSWORD` in your shell or in a `.env` file next to `docker-compose.yaml`. Do not commit the `.env` file to version control. Do not use `${` in the password: Grafana treats `${...}` as a reference to an environment variable and stores the password with the reference replaced, so you cannot log in with the password you set.

```yaml
services:
  umh:
    # TODO: set your desired container version here 
    # e.g. `umh-core:v0.44.31`
    image: management.umh.app/oci/united-manufacturing-hub/umh-core:ENTER_VERSION_HERE
    restart: unless-stopped
    volumes:
      - umh-data:/data
    environment:
      # TODO: Enter your instance's Auth Token. 
      # You'll find it in your instance's configuration
      # file on management.umh.app.
      - AUTH_TOKEN=your_auth_token
      # TODO: Change the LOCATION_0 parameter
      # to your desired Level 0 Location name
      - LOCATION_0=your_level_0_location
      # Optional: Define more levels
      # - LOCATION_1=your_level_1
      # - LOCATION_2=your_level_2
      # - LOCATION_3=your_level_3
      # - LOCATION_4=your_level_4
      - RELEASE_CHANNEL=stable
      - API_URL=https://management.umh.app/api

  grafana:
    image: management.umh.app/oci/grafana/grafana:12.3.0
    restart: unless-stopped
    ports:
      - 3000:3000
    environment:
      # Anyone who can reach this host can reach Grafana on port 3000.
      - GF_SECURITY_ADMIN_USER=admin
      - "GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_ADMIN_PASSWORD:?Set GRAFANA_ADMIN_PASSWORD before you start the stack}"
    volumes:
      - grafana-data:/var/lib/grafana
    healthcheck:
      test: ["CMD-SHELL", "curl --fail http://grafana:3000/api/health"]
      interval: 10s
      timeout: 5s
      retries: 3

volumes:
  umh-data: {}
  grafana-data: {}
```

To start the stack, see [Starting the Stack](../setup.md#starting-the-stack).

## Already running umh-core?

Add the following to the `docker-compose.yaml` you already have. Your existing `umh:` service stays as it is.

**1. One new service inside `services:`**

```yaml
  grafana:
    image: management.umh.app/oci/grafana/grafana:12.3.0
    restart: unless-stopped
    ports:
      - 3000:3000
    environment:
      # Anyone who can reach this host can reach Grafana on port 3000.
      - GF_SECURITY_ADMIN_USER=admin
      - "GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_ADMIN_PASSWORD:?Set GRAFANA_ADMIN_PASSWORD before you start the stack}"
    volumes:
      - grafana-data:/var/lib/grafana
    healthcheck:
      test: ["CMD-SHELL", "curl --fail http://grafana:3000/api/health"]
      interval: 10s
      timeout: 5s
      retries: 3
```

**2. One more entry under `volumes:`**

```yaml
  grafana-data: {}
```

**3. Apply the changes**

```bash
docker compose up -d
```

See [Starting the Stack](../setup.md#starting-the-stack) for the other compose commands.

## Connecting to Grafana
Once the stack is running, Grafana is reachable at `http://localhost:3000`.

To log into Grafana, use the username from `docker-compose.yaml` and the password you set `GRAFANA_ADMIN_PASSWORD` to. Grafana sets that password only the first time it starts with an empty `grafana-data` volume; change it in Grafana's UI afterward. If your `grafana-data` volume already exists, log in with the password Grafana first started with: a new value in `GRAFANA_ADMIN_PASSWORD` changes nothing, and no error points to the cause.

## Add the Historian database as a data source

This needs the [TimescaleDB](timescaledb.md) services in the same stack, as in the [Recommended UMH Stack](recommended-umh-stack.md). Without a database, Grafana has nothing to query.

Grafana can only chart what the Historian has stored, so complete Steps 1–5 of [Use the Historian](../../../../usage/historian/use-the-historian.md) first. To add the database as a data source, follow [Step 8 of Use the Historian](../../../../usage/historian/use-the-historian.md#step-8-build-a-grafana-dashboard).

To get a query for a tag, see [Use the Historian](../../../../usage/historian/use-the-historian.md#step-6-get-a-query-for-a-tag).
