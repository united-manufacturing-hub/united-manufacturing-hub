# Step 1: Install UMH Core

This tutorial installs one UMH Core instance, connects a first data source and validates its data. You need a machine with Docker and a browser. A PLC is optional.

The tutorial uses time-series data, as a PLC or a sensor sends it. For records from an ERP or MES, see [Data Modeling](../usage/data-modeling/README.md#what-to-use-for-which-data).

## System requirements

**Machine size:** see the [Sizing Guide](../production/sizing-guide.md) for the recommended machine and what it covers.

**Architecture:**

* x86_64 (Intel/AMD 64-bit)
* ARM64 (64-bit ARM, but NOT Raspberry Pi - Redpanda requires 48-bit virtual address space)

**CPU health reporting:**

UMH Core runs on any of the above. Its CPU pressure signal also needs Linux pressure stats (PSI) and cgroup v2. The Red Hat family ships PSI off, and version 8 of RHEL, Rocky, AlmaLinux and Oracle Linux also boots cgroup v1. Without them, CPU health still works from throttling, steal and headroom. An instance with no CPU limit has no throttling to measure either, so it reports limited visibility. [Enable CPU Pressure Stats](../usage/instances/container/enable-cpu-pressure-stats.md) covers how to check and how to switch them on. [CPU Health](../usage/instances/container/cpu-health.md) explains how UMH Core judges CPU health.

## Installation using the Management Console

1. **Sign up** at [management.umh.app](https://management.umh.app)
2. Click **"Add a new instance"**

![Instance setup screen](./images/instance-setup.png)

3. **Configure your instance:**
   - **Name** (1): A name for the instance, for example `my-first-umh`
   - **Type** (2): Select "Core" from the dropdown
   - **Location** (3): Enter your location path:
     - **Level 0**: `your-company` (required - your enterprise name)
     - **Level 1**: `Your level 1 name` (optional - e.g., site or plant)
     - **Level 2-4**: Leave empty for now (optional)
   - Click **"Add Instance"** (4)

4. **Copy the Docker command** that appears
5. **Run it** on any machine with Docker installed

## Check that the instance is connected

The instance shows as **Active** in the instance list of the Management Console after about a minute.

## Troubleshooting

**Volume permission errors**
Named volumes automatically handle permissions for the container user (UID 1000). If you still see permission errors like `s6-svscan: warning: unable to stat benthos-dataflow-*`, try removing the container and recreating the volume:

```bash
docker rm -f umh-core && docker volume rm umh-core-data && docker volume create umh-core-data
```

Then re-run the `docker run` command.

For advanced users needing bind mounts (custom data locations), see [Files and Logs in the Container](../reference/container-layout.md#advanced-custom-data-location).

**Corporate firewall/proxy issues**
If `docker run` fails with an x509 error while it pulls the image, see [Image pulls fail with an x509 error](../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error). If the container runs but the instance stays offline and your corporate network inspects TLS, follow [Add Your Corporate CA to the Container](../production/security/umh-core/add-your-corporate-ca.md).

If your network requires a proxy, see [Connect Through a Proxy](../production/security/umh-core/connect-through-a-proxy.md) for the variables to add to your `docker run` command.

---

## Coming from UMH Classic?

See the [Migration Guide](../production/migration-from-classic.md) for step-by-step migration instructions, including data contract changes and configuration updates.

---

## Concepts Learned

- **UMH Core** - The Docker container that connects your systems and holds the Unified Namespace
- **Management Console** - Cloud UI for managing instances
- **Instance** - A running UMH Core deployment
- **Location hierarchy** - Organizational structure (enterprise → site → area → line)
- **Docker container** - How UMH Core runs

## Next step

[Step 2: Connect Data](1-connect-data.md)
