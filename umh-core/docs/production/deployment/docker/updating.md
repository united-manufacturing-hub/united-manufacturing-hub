# Update with Docker

To update umh-core, remove the container and start a new one from the new image, with the same `/data` volume. The steps need access to the Docker host.

{% hint style="warning" %}
The update stops every bridge and flow of this instance until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

> **Note:** The commands use the container name `umh-core`, the volume `umh-core-data` and the restart policy `unless-stopped` from [Set Up with Docker](setup.md). If you started your container with other values, use yours. On Linux without Docker group membership, prefix commands with `sudo`.

## Before you start

The new container needs the settings of the old one that `/data` does not store, so collect them first.

1. Find the latest version on the [Releases](https://github.com/united-manufacturing-hub/united-manufacturing-hub/releases) page.
2. Run `docker inspect umh-core` and note the environment variables, published ports, networks and mounts of the old container. They are gone once you remove the container. Leave out `AUTH_TOKEN`, `API_URL`, `RELEASE_CHANNEL`, `ALLOW_INSECURE_TLS` and the `LOCATION_<n>` variables: `/data` stores them, as [What the new container keeps](#what-the-new-container-keeps) explains.
3. Check whether the inspect output shows `"AutoRemove": true`. In that case, the container was started with `--rm`.
4. Check whether `/data` is an anonymous volume, whose name is a long random ID. [Write down the container's settings](../change-container-settings.md#write-down-the-containers-settings) shows how to print it. Note the ID.
5. If both apply, `docker stop` deletes the volume together with the container. Do only the section [Keep the /data volume](../change-container-settings.md#keep-the-data-volume), then come back here.

## Replace the container

Stop and remove the old container, then start the new one from the new image.

1. Stop the old container:

   ```bash
   docker stop umh-core
   ```

2. Remove the old container. Skip this if the inspect output showed `"AutoRemove": true`: `docker stop` already removed it.

   ```bash
   docker rm umh-core
   ```

3. Take this command for the new container and replace `<VERSION>` with the version you selected:

   ```bash
   docker run -d \
     --name umh-core \
     --restart unless-stopped \
     --volume umh-core-data:/data \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

4. Adjust the command where your setup differs:

   | If your setup has | Then |
   | --- | --- |
   | Settings from [Before you start](#before-you-start) that `/data` does not store | Add them as flags: `-e` for each environment variable, `-p` for each published port, `-v` for each mount, `--network` for the network |
   | A `/data` mount other than `umh-core-data` | Replace `--volume umh-core-data:/data` with your mount. For an anonymous volume, use `--volume <volume ID>:/data`. Docker does not start a container with two mounts at one destination |
   | `--rm` on the old container | Leave it out, and keep `--restart unless-stopped`. Docker does not start a container that has both |

5. Run the command.
6. If you created the helper container, remove it now. Until the new container ran, it kept the volume from being deleted:

   ```bash
   docker rm umh-data-helper
   ```

## Check that the instance runs

umh-core needs about a minute to start and connect.

1. Wait a minute.
2. Check that the instance shows as online in the Management Console and that its bridges show the badge **Active** again.

## What the new container keeps

The volume mounted at `/data` holds the configuration in `config.yaml`, the Redpanda data and the logs. [`docker rm`](https://docs.docker.com/reference/cli/docker/container/rm/) does not remove a named volume such as `umh-core-data`, so the new container starts with all of them.

The `docker run` command in [Set Up with Docker](setup.md) also sets `AUTH_TOKEN`, `LOCATION_0`, `RELEASE_CHANNEL` and `API_URL`. umh-core stores them in `config.yaml`, together with any other `LOCATION_<n>` variables and `ALLOW_INSECURE_TLS`. On a later start, `AUTH_TOKEN`, `API_URL` and `RELEASE_CHANNEL` change the stored value only when they are set and not empty, and `ALLOW_INSECURE_TLS` only when it turns the setting on. A non-empty `LOCATION_0` replaces all stored location levels, so set every level you need together with it. The other `LOCATION_<n>` variables take effect only together with a non-empty `LOCATION_0`. The update command leaves them out, and the instance keeps the values it has stored.

`/data` does not store the other settings of the old container. These are other [environment variables](../../../reference/environment-variables.md), such as `HTTP_PROXY`, published ports such as the metrics port 8080, and other mounts. [Restart an Instance](../restart-an-instance.md#what-a-restart-does-not-do) explains which settings a container keeps.

> **Using a custom data folder?** If you manually specified a folder path instead of a Docker volume, see [Files and Logs in the Container](../../../reference/container-layout.md#advanced-custom-data-location) for upgrade instructions.
