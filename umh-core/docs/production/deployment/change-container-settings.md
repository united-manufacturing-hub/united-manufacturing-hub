# Change Container Settings

To change a flag of the umh-core container, such as an environment variable or a mount, remove the container. Then start a new one with the same `/data`. Docker fixes these settings when it creates a container, so `docker restart` keeps the old ones ([What a restart does not do](restart-an-instance.md#what-a-restart-does-not-do)). The steps need access to the Docker host.

{% hint style="warning" %}
Removing the container stops umh-core and every bridge and flow in it until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.

## Write down the container's settings

The new container needs every setting of the old one. `/data` holds the configuration, the Redpanda data and the logs, but stores only some of the settings.

The commands use `<container name>`. If your `docker run` command set no `--name`, `docker ps` shows the name Docker gave the container.

1. Keep the `docker run` command that started the container. Without it, note these settings from `docker inspect <container name>`: the image, the name, the restart policy, the network, the environment variables, the published ports and the mounts. They are gone once you remove the container.
2. Print the type, the name and the source of the `/data` mount:

   ```bash
   docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Type}} {{.Name}} {{.Source}}{{end}}{{end}}' <container name>
   ```

   | The output shows | It is | What to do |
   | --- | --- | --- |
   | `bind` and a directory | A directory on the Docker host | Nothing. The new container mounts it again |
   | `volume` and a name you chose | A named volume | Nothing. The new container mounts it again |
   | `volume` and a long random ID | An anonymous volume, which a new container does not reuse | Write the ID down. You mount it by this name in [Start the new container](#start-the-new-container) |

3. Check whether the container was started with `--rm`. This command prints `true` for such a container:

   ```bash
   docker inspect -f '{{.HostConfig.AutoRemove}}' <container name>
   ```

## Keep the /data volume

Do this section only if both apply: the container was started with `--rm`, and `/data` is an anonymous volume. Docker deletes such a volume when the container stops, unless another container uses it. A helper container that uses the volume keeps it until the new container runs.

1. Create a helper container that uses the volume and never starts. Replace `<image>` with the image the old container runs, which `docker inspect` shows:

   ```bash
   docker create --name umh-data-helper --volumes-from <container name> <image>
   ```

2. If `docker create` prints an error, resolve it before you stop the container. Without the helper, the stop deletes the volume with your data. A helper left over from an earlier attempt is the usual cause: run `docker rm umh-data-helper`, then the `docker create` again.

## Remove the container

The settings of the container are gone once you remove it, so finish the sections above first.

1. Stop the container:

   ```bash
   docker stop <container name>
   ```

2. Remove the container. Skip this for a container started with `--rm`: `docker stop` already removed it.

   ```bash
   docker rm <container name>
   ```

If another page sent you here, go back to it now. It has the command for the new container.

## Start the new container

Start the new container from the same image, with the settings you noted and the change you came for.

1. Take your original `docker run` command and add the change you came for. If you noted the settings instead, turn them into flags:

   | Setting | Flag |
   | --- | --- |
   | Runs in the background | `-d` |
   | Name | `--name` |
   | Restart policy | `--restart` |
   | Network | `--network` |
   | Each environment variable | `-e` |
   | Each published port | `-p` |
   | Each mount | `-v` |

   ```bash
   docker run \
     <your original flags> \
     <the flags you add or change> \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

2. Replace the placeholders:
   - `<your original flags>`: the flags of your original command, one per line and each line ending in `\`. Keep them before the other flags. Docker uses the last value it gets for a variable, so the flags after them win.
   - `<VERSION>`: the version the old container ran, so that nothing else changes. To move to a new version, follow [Update with Docker](docker/updating.md) instead.
3. If `/data` was an anonymous volume, mount it with `-v <volume ID>:/data`. Leave out any other `/data` mount of your original flags, because Docker does not start a container with two mounts at one destination.
4. Run the command.
5. If you created the helper container, remove it now. Until the new container ran, it kept the volume from being deleted:

   ```bash
   docker rm umh-data-helper
   ```

## Check that the instance runs

umh-core needs about a minute to start and connect.

1. Wait a minute.
2. Check that the instance shows as online in the Management Console and that its bridges show the badge **Active** again.
