# Add Your Corporate CA to the Container

This page adds your corporate certificate authority (CA) to the umh-core container. umh-core trusts only public certificate authorities. Behind a firewall that inspects TLS, it rejects the certificate the firewall puts in place, `umh_fsmv2_worker_network_errors_total` rises, and the instance stays offline in the Management Console. With your corporate CA, umh-core trusts that certificate. It applies when [Find the cause](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#find-the-cause) shows an issuer that names your company or your firewall product. The steps need access to the Docker host and the corporate CA certificate, so you may need your IT department.

From v0.44.42, umh-core checks the certificate when it logs in to the Management Console, whatever [`ALLOW_INSECURE_TLS`](network-configuration.md#allow_insecure_tls) is set to. From v0.44.44, every other certificate check runs too. Behind such a firewall, adding your corporate CA is the way to connect.

A network that needs a proxy often inspects TLS too. If your network also sends traffic through a proxy, follow [Connect Through a Proxy](connect-through-a-proxy.md) instead. It sets the proxy and the CA in one `docker run` command.

The steps run in this order:

1. [Prepare the CA file](#prepare-the-ca-file)
2. [Remove the container](#remove-the-container), with three sections of Change Container Settings
3. [Start the container with the CA](#start-the-container-with-the-ca)
4. [Check that the instance runs](#check-that-the-instance-runs)

{% hint style="warning" %}
Removing the container stops umh-core and every bridge and flow in it until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.

## Prepare the CA file

The CA file must be on the Docker host before you remove the container.

1. Get the corporate CA certificate file from your IT department in PEM format. A PEM file is text and starts with `-----BEGIN CERTIFICATE-----`.
2. If you got a binary `.cer` or `.der` file instead, convert it:

   ```bash
   openssl x509 -inform der -in corporate-ca.cer -out corporate-ca.pem
   ```

3. Copy the file to a directory on the Docker host. The container runs as user ID 1000, and that user must be able to read the file:

   ```bash
   sudo mkdir -p /opt/umh/certs
   sudo cp corporate-ca.pem /opt/umh/certs/
   sudo chmod 644 /opt/umh/certs/corporate-ca.pem
   ```

## Remove the container

`docker restart` cannot add the CA, see [What a restart does not do](../../deployment/restart-an-instance.md#what-a-restart-does-not-do). Follow these sections of [Change Container Settings](../../deployment/change-container-settings.md), then come back here:

1. [Write down the container's settings](../../deployment/change-container-settings.md#write-down-the-containers-settings)
2. [Keep the /data volume](../../deployment/change-container-settings.md#keep-the-data-volume), only if both apply: the container was started with `--rm`, and `/data` is an anonymous volume
3. [Remove the container](../../deployment/change-container-settings.md#remove-the-container)

## Start the container with the CA

The new container gets two flags more than the old one: a mount with the CA file and the variable that points umh-core to it.

1. Take this command, with your original flags and the two new ones:

   ```bash
   docker run \
     <your original flags> \
     -v /opt/umh/certs:/certs:ro,z \
     -e SSL_CERT_DIR=/etc/ssl/certs:/certs \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

2. Replace the placeholders:
   - `<your original flags>`: the flags of your original command, one per line and each line ending in `\`. If you noted the settings instead, turn them into flags as [Start the new container](../../deployment/change-container-settings.md#start-the-new-container) describes. Delete the line if there are none. Keep them before the other flags. Docker uses the last value it gets for a variable, so the flags after them win.
   - `<VERSION>`: the version the old container ran, so that nothing else changes.
3. Adjust the command where your setup differs:

   | If your setup has | Then |
   | --- | --- |
   | An anonymous volume at `/data` | Mount it with `-v <volume ID>:/data`, the ID you wrote down, and leave out any other `/data` mount of your original flags |
   | `SSL_CERT_DIR` in your original flags | Combine its value with `/etc/ssl/certs:/certs` in the example and leave your own flag out. Docker keeps only the last `SSL_CERT_DIR`, so two flags silently drop the directories of one of them |
   | A mount at `/certs` in your original flags | Leave that mount out. Docker does not start a container with two mounts at one destination |

4. Run the command.
5. If you created the helper container, remove it now. Until the new container ran, it kept the volume from being deleted:

   ```bash
   docker rm umh-data-helper
   ```

The first new flag mounts the directory with the CA file. The `z` in `:ro,z` lets Docker relabel the directory on hosts with enforcing SELinux, such as RHEL and Rocky, so that the container can read the file. Other hosts ignore it. The second flag tells umh-core where to load certificates from. `SSL_CERT_DIR` replaces the default certificate directories of the container, so its value lists both: the default `/etc/ssl/certs` and the mounted `/certs`. The bridges run in the same container and use the same `SSL_CERT_DIR`.
## Check that the instance runs

umh-core needs about a minute to start and connect.

1. Wait a minute.
2. Check that the instance shows as online in the Management Console and that [`umh_fsmv2_worker_network_errors_total`](../../../usage/instances/agent/metrics.md#read-the-metrics) stops rising.

umh-core reads the trust store when it first connects. If you replace the CA file later, restart the container.

If `docker pull` on the Docker host fails with an x509 error, the Docker daemon needs the CA too. See [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error).
