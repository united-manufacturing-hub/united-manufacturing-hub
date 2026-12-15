# Updating

To update umh-core, remove the container and start a new one from the new image, with the same `/data` volume. The steps need access to the Docker host.

{% hint style="warning" %}
The update stops every bridge and flow of this instance until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

1. Find the latest version on the [Releases](https://github.com/united-manufacturing-hub/united-manufacturing-hub/releases) page.
2. Run `docker inspect umh-core` and note the environment variables, published ports and mounts of the old container. `/data` does not store all of them, as [What the new container keeps](#what-the-new-container-keeps) explains, and they are gone once you remove the container.

   If the output shows `"AutoRemove": true`, the container was started with `--rm`. If `/data` is then an anonymous volume, whose name is a long random ID, `docker stop` deletes it. Pause the container and copy the data out first. While it is paused, umh-core writes nothing; data written between the copy and the `docker stop` in step 3 would otherwise be lost with the volume. The copy holds the `AUTH_TOKEN` of the instance, so the last two commands make it readable for user ID 1000 and no other user:

   ```bash
   docker pause umh-core
   sudo rm -rf /opt/umh/data-backup
   sudo mkdir -p /opt/umh/data-backup
   sudo docker cp umh-core:/data/. /opt/umh/data-backup
   sudo chown -R 1000:1000 /opt/umh/data-backup
   sudo chmod 700 /opt/umh/data-backup
   ```

   The `rm` starts the copy from an empty folder: `docker cp` adds and replaces files but deletes none, so files of an earlier backup would otherwise remain. The `/.` copies the contents of `/data` into the folder, not the folder itself. The user ID 1000 is the one umh-core runs as inside the container; Docker with `userns-remap`, and rootless Docker, map it to a different user ID on the host, which `/etc/subuid` lists. In step 3, mount it with `--volume /opt/umh/data-backup:/data:z` instead of `umh-core-data`, and skip `docker rm`, because `docker stop` already removes the container.
3. Stop and remove the old container, then start the new one. Replace `<VERSION>` with your selected version, and add the settings from step 2 that `/data` does not store:

   ```bash
   docker stop umh-core
   docker rm umh-core

   docker run -d \
     --name umh-core \
     --restart unless-stopped \
     --volume umh-core-data:/data \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

   The commands use the container name `umh-core`, the volume `umh-core-data` and the restart policy `unless-stopped` from [Setup](setup.md). If you started your container with other values, use yours.

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.

## What the new container keeps

The volume mounted at `/data` holds the configuration in `config.yaml`, the Redpanda data and the logs. [`docker rm`](https://docs.docker.com/reference/cli/docker/container/rm/) does not remove a named volume such as `umh-core-data`, so the new container starts with all of them.

The `docker run` command in [Setup](setup.md) also sets `AUTH_TOKEN`, `LOCATION_0`, `RELEASE_CHANNEL` and `API_URL`. umh-core stores them in `config.yaml`, together with any other `LOCATION_<n>` variables and `ALLOW_INSECURE_TLS`. On a later start, `AUTH_TOKEN`, `API_URL` and `RELEASE_CHANNEL` change the stored value only when they are set and not empty, and `ALLOW_INSECURE_TLS` only when it is `true`. A non-empty `LOCATION_0` replaces all stored location levels, so set every level you need together with it. The other `LOCATION_<n>` variables take effect only together with a non-empty `LOCATION_0`. The update command leaves them out, and the instance keeps the values it has stored.

`/data` does not store the other settings of the old container. These are other [environment variables](../../../reference/environment-variables.md), such as `HTTP_PROXY`, published ports such as the metrics port 8080, and other mounts. [Restart an instance](../restart-an-instance.md#what-a-restart-does-not-do) explains which settings a container keeps.

> **Using a custom data folder?** If you manually specified a folder path instead of a Docker volume, see [Container Layout](../../../reference/container-layout.md#advanced-custom-data-location) for upgrade instructions.
