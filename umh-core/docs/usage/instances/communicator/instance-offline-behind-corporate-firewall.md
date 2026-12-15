# Instance Stays Offline Behind a Corporate Firewall

This page explains how to find out why an instance behind a corporate firewall never shows as online in the Management Console, and how to fix it. The steps need access to the Docker host, to the firewall and proxy settings, and to the corporate CA certificate, so you may need your IT department.

The cause is usually one of three:

1. The firewall blocks the connection.
2. The network requires a proxy.
3. The firewall inspects TLS.

A firewall that inspects TLS decrypts HTTPS traffic. It replaces the certificate of each server with one that your company's own certificate authority signs, the corporate CA.

## Which error the instance reports

The Management Console does not show why the connection fails. The error counters of the communicator do. [Read the metrics](../agent/metrics.md#read-the-metrics) explains how to read them, and [Communicator Shows Degraded: Error counters](communicator-shows-degraded.md#error-counters) says what to do for each. Continue with [Find the cause](#find-the-cause) when `umh_fsmv2_worker_network_errors_total` rises. A proxy that refuses the connection raises this counter too. A firewall or proxy that answers with a block page raises `umh_fsmv2_worker_proxy_block_errors_total`. Any other status 403, from a firewall, a proxy or Cloudflare, raises `umh_fsmv2_worker_auth_failures_total`. If that counter rises and the `AUTH_TOKEN` is correct, find out who answers with 403. Run this on the Docker host. If the host uses a proxy, add `--proxy <proxy address>`:

```bash
curl -sI https://management.umh.app
```

- If the answer is `403` and contains the line `server: cloudflare`, Cloudflare blocked the request. Contact UMH support and include the `cf-ray` line of the answer.
- If the answer is `403` without that line, a firewall or proxy in your network answered. Ask your IT department whether a rule blocks `management.umh.app`, and check its log for the requests of the instance.

## Find the cause

Run this command on the Docker host. It connects to `management.umh.app` and prints who issued the certificate it receives. If the host uses an `http://` proxy, add `-proxy <proxy host>:<port>` before `-connect`.

```bash
echo | openssl s_client -connect management.umh.app:443 -servername management.umh.app 2>/dev/null | grep '^issuer='
```

`openssl s_client -proxy` talks plain HTTP to the proxy, so it cannot reach a proxy whose address starts with `https://`. For such a proxy, run this instead. It prints the issuer of the proxy's own certificate first and, as the last line, the issuer of the certificate for `management.umh.app`. The flags `-k --proxy-insecure` make `curl` accept certificates that the host does not trust. Without them, the check gives a wrong answer when the host does not trust the certificate of the proxy: `curl` 8.23 prints only the issuer of the proxy, and the `curl` in Ubuntu 24.04 and Debian 12 prints nothing. The command sends no credentials and you only read the issuer lines, so skipping the validation does no harm here:

```bash
curl -sv -k --proxy-insecure -o /dev/null --proxy https://<proxy host>:<port> https://management.umh.app 2>&1 | grep -i 'issuer:'
```

| What you see | Cause | What to do |
|---|---|---|
| A public certificate authority, for example `issuer=C=US, O=Let's Encrypt, …` | Nothing on the path replaces the certificate | Check that the instance uses the same proxy as the host. See [Network and Connections](../../../production/security/umh-core/network-configuration.md#proxy-configuration) |
| An issuer that names your company or your firewall product | The firewall inspects TLS | [Add your corporate CA to the container](#add-your-corporate-ca-to-the-container) |
| No output | The connection failed. The firewall blocks `management.umh.app`, or the network requires a proxy | Ask your IT department which one applies. Then allow the connections in [Hosts to allowlist](../../../production/security/umh-core/network-configuration.md#hosts-to-allowlist), or set the proxy variables in [Proxy configuration](../../../production/security/umh-core/network-configuration.md#proxy-configuration) |

A network that needs a proxy often inspects TLS too. Set the proxy first, then check the counters again.

## Add your corporate CA to the container

umh-core trusts only public certificate authorities. It rejects the certificate that the firewall puts in place, and `umh_fsmv2_worker_network_errors_total` rises. It always checks the certificate when it logs in to the Management Console. From v0.44.42, this check runs regardless of `ALLOW_INSECURE_TLS`, and from v0.44.44 every other certificate check does too (see [Network and Connections](../../../production/security/umh-core/network-configuration.md#allow_insecure_tls)).

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.

1. Get the corporate CA certificate file from your IT department in PEM format. A PEM file is text and starts with `-----BEGIN CERTIFICATE-----`. If you get a binary `.cer` or `.der` file instead, convert it:

   ```bash
   openssl x509 -inform der -in corporate-ca.cer -out corporate-ca.pem
   ```

2. Put the file in a directory on the Docker host. The container runs as user ID 1000. That user must be able to read the file:

   ```bash
   sudo mkdir -p /opt/umh/certs
   sudo cp corporate-ca.pem /opt/umh/certs/
   sudo chmod 644 /opt/umh/certs/corporate-ca.pem
   ```

3. Check where the container keeps its `/data` volume, which holds the configuration and data of the instance. Then stop and remove the container. Step 4 starts the container again from your original `docker run` command, with two new flags added. `docker restart` cannot add them, because it keeps the flags the container was created with. If you do not have the original command, note what `docker inspect <container name>` shows: the image, the name, the restart policy, the network, the environment variables, the published ports and the mounts. They are gone once you remove the container.

   Print the type, the name and the source of the `/data` mount before you remove the container:

   ```bash
   docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Type}} {{.Name}} {{.Source}}{{end}}{{end}}' <container name>
   ```

   The output prints the type of the mount first. A `bind` mount is a directory on the Docker host, named in the source. For a `volume`, the name of the volume follows the type. If the name is a long random ID, the volume is anonymous: Docker created it when the container started, and a new container would get a new, empty volume without your configuration and data. Write the name down. Any other name is a named volume. For a `bind` or a named volume, your data stays and you can go on.

   Docker deletes the anonymous volume of a container started with `--rm` when the container stops. This command prints `true` for such a container:

   ```bash
   docker inspect -f '{{.HostConfig.AutoRemove}}' <container name>
   ```

   If it prints `true` and `/data` is an anonymous volume, keep the volume alive across the stop: Docker deletes it with the container unless another container uses it. A helper container that never starts does that:

   ```bash
   docker create --name umh-data-helper --volumes-from <container name> <image>
   ```

   Replace `<image>` with the image the old container runs, which `docker inspect` shows. If `docker create` prints an error, resolve it before the `docker stop` below: without the helper, the stop deletes the volume with your data. A helper left over from an earlier attempt is the usual cause: `docker rm umh-data-helper`, then run the `docker create` again. After the `docker stop` below, remove the helper with `docker rm umh-data-helper`. The volume keeps everything umh-core writes while it shuts down, and step 4 mounts it by the name you wrote down.

   With `--rm`, `docker stop` also removes the container, so skip `docker rm` below.

   {% hint style="warning" %}
   Removing the container stops umh-core and every bridge in it until you start it again in the next step. A bridge reads from an external system, such as a PLC, and can write to one. Values the bridges would read during this time are not collected, and nothing is written. Plan this for a maintenance window.
   {% endhint %}

   ```bash
   docker stop <container name>
   docker rm <container name>
   ```

4. Start the container again with the same `docker run` command as before, and add two flags. The first mounts the directory. The second tells umh-core to load certificates from it. `SSL_CERT_DIR` replaces the container's default trust store, so its value lists both: the default `/etc/ssl/certs` and the mounted `/certs`. Leave the default in, or umh-core trusts only your corporate CA. If you wrote down an anonymous volume in the previous step, also add `-v <volume name>:/data` so the new container uses it. Leave the `/data` mount of your original command or notes out when you add this one, and any mount your original command has at `/certs`: Docker does not start a container with two mounts at one destination. If your original flags set `SSL_CERT_DIR`, combine its value with the example's and leave your own flag out: Docker keeps only the last `SSL_CERT_DIR`, so two flags silently drop one of the two trust stores. The `z` in `:ro,z` lets Docker relabel the directory on hosts with enforcing SELinux, such as RHEL and Rocky. Without it, the container cannot read the file there. Other hosts ignore it. In the example, `<your original flags>` stands for the flags of your original command. Replace it with those flags, one per line and each line ending in `\`, or delete the line if there are none. If you noted the settings in the previous step instead, turn them into flags: `-e` for each environment variable, `-p` for each published port, `-v` for each mount, `--name` for the name, `--restart` for the restart policy and `--network` for the network. Replace `<VERSION>` with the version the old container ran, so that this step changes nothing else.

   ```bash
   docker run \
     -v /opt/umh/certs:/certs:ro,z \
     -e SSL_CERT_DIR=/etc/ssl/certs:/certs \
     <your original flags> \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

   The bridges run in the same container and receive the same `SSL_CERT_DIR`.

5. Wait a minute. The instance shows as online in the Management Console, and [`umh_fsmv2_worker_network_errors_total`](../agent/metrics.md#read-the-metrics) stops rising.

## Image pulls fail with an x509 error

The Docker host pulls the umh-core image from `management.umh.app` through the same firewall. If the firewall inspects TLS, `docker pull` fails with an error that ends in `x509: certificate signed by unknown authority`. The steps above do not fix this, because Docker has its own trust store.

The proxy variables of the container do not apply here, because the Docker daemon pulls the image, not the container. If the host needs a proxy for the pull, configure it for the Docker daemon (see [Docker Engine](https://docs.docker.com/engine/daemon/proxy/) and [Docker Desktop](https://docs.docker.com/desktop/settings-and-maintenance/settings/#proxies)).

On Linux, put the corporate CA certificate file at `/etc/docker/certs.d/management.umh.app/ca.crt` on the Docker host. With rootless Docker, put it at `$XDG_CONFIG_HOME/docker/certs.d/management.umh.app/ca.crt` instead, which is normally `~/.config/docker/certs.d/management.umh.app/ca.crt`. On Docker Desktop, add it to the trust store of the operating system and restart Docker Desktop.
