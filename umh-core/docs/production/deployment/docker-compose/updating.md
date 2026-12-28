# Update with Docker Compose

To update umh-core, edit the image tag in your `docker-compose.yaml` and restart the stack.

{% hint style="warning" %}
The update stops every bridge and flow of this instance until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

1. Find the latest version on the [Releases](https://github.com/united-manufacturing-hub/united-manufacturing-hub/releases) page and replace `ENTER_VERSION_HERE` with your selected version.

2. Update the umh-core image tag in `docker-compose.yaml`:

```yaml
services:
  umh:
    # make sure to include 'v' in the version string like so: v0.44.31
    image: management.umh.app/oci/united-manufacturing-hub/umh-core:ENTER_VERSION_HERE
```

3. Pull the new image and restart:

```bash
docker compose up -d
```

The named volumes keep the configuration, the Redpanda data and the logs.

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.
