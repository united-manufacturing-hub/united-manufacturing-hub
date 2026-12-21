# Connect Through a Proxy

If your network sends outbound traffic through a proxy, set `HTTPS_PROXY` on the umh-core container and recreate the container. A `docker restart` keeps the old environment, see [What a restart does not do](../../deployment/restart-an-instance.md#what-a-restart-does-not-do). Without `HTTPS_PROXY`, umh-core cannot reach `management.umh.app`, and the instance stays offline in the Management Console. The steps need access to the Docker host and the proxy settings, so you may need your IT department.

A network that needs a proxy often inspects TLS too. The container then needs both the proxy variables and your corporate CA, and [Set the proxy](#set-the-proxy) covers both.

> **Note:** On Linux without Docker group membership, prefix commands with `sudo`.

## What goes through the proxy

The proxy variables apply inside the container, to umh-core and to the bridges that run in it. Bridges are a [product feature](../../../product-features-and-supported-paths.md#product-features).

- **umh-core** connects to `management.umh.app` over HTTPS, so it uses `HTTPS_PROXY`. With only `HTTP_PROXY` set, it connects without the proxy. The lowercase variants work too. The proxy can be an HTTP or an HTTPS proxy (`http://` or `https://`).
- **Bridges** read from an external system, such as a PLC, and can write to one. A bridge that connects over HTTPS uses `HTTPS_PROXY`, unless the external system is in `NO_PROXY`. A bridge that connects over plain HTTP goes through the proxy only if `HTTP_PROXY` is set. Set `HTTP_PROXY` only if a bridge must use the proxy to reach an external system over plain HTTP.
- **`NO_PROXY`** lists the external systems on your own network, by the name or address that the bridge uses, such as `.plant.local` or `10.0.0.0/8`. An IP range matches only a bridge that connects by IP address, not by name.
- **Image pulls** run in the Docker daemon, which uses its own proxy settings. See [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error).

## Proxies with a login

For a proxy that needs a login, put the user name and password in the proxy URL, as in `http://username:password@proxy.company.com:8080`. Percent-encode special characters in them, for example `%2F` for `/`. umh-core and the bridges support only basic authentication with the proxy, not NTLM or Kerberos.

{% hint style="warning" %}
With an `http://` proxy, the user name and password cross your network unencrypted, so prefer an `https://` proxy. Anyone who can run `docker inspect` on the Docker host can read them. So can anyone who can edit a bridge or a stand-alone flow, because both run with the environment variables of the container. Stand-alone flows are a [supported path](../../../product-features-and-supported-paths.md#supported-paths). Use a proxy account that is used for nothing else and that can reach only the hosts that umh-core and your bridges need.
{% endhint %}

## Set the proxy

{% hint style="warning" %}
Removing the container stops umh-core and every bridge and flow in it until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

The proxy variables are environment variables of the container, so the change needs a new container.

1. Find out whether you also need your corporate CA. You need it if the firewall inspects TLS, or if your proxy is an `https://` proxy whose own certificate your corporate CA signed. [Find the cause](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#find-the-cause) prints the issuer of the certificate for `management.umh.app` and, for an `https://` proxy, of the proxy's own certificate. If you need the CA, do [Prepare the CA file](add-your-corporate-ca.md#prepare-the-ca-file).
2. Follow [Write down the container's settings](../../deployment/change-container-settings.md#write-down-the-containers-settings), [Keep the /data volume](../../deployment/change-container-settings.md#keep-the-data-volume) and [Remove the container](../../deployment/change-container-settings.md#remove-the-container) on Change Container Settings. If you have not created the container yet, skip this step. Add the proxy flags of step 3 to your install command, and the CA lines of step 6 if you need them.
3. Take this command with the proxy variables:

   ```bash
   docker run \
     <your original flags> \
     -e HTTPS_PROXY=http://proxy.company.com:8080 \
     -e NO_PROXY=localhost,127.0.0.1,<your plant systems> \
     management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
   ```

4. Replace the placeholders:
   - `HTTPS_PROXY`: the address of your proxy. For a proxy that needs a login, use the URL form of [Proxies with a login](#proxies-with-a-login).
   - `<your plant systems>`: the names and address ranges of the external systems on your network, as in `NO_PROXY` above.
   - `<your original flags>`: the flags of your original command, one per line and each line ending in `\`. If you noted the settings instead, turn them into flags as [Start the new container](../../deployment/change-container-settings.md#start-the-new-container) describes. Keep them before the other flags. Docker uses the last value it gets for a variable, so the flags after them win.
   - `<VERSION>`: the version the old container ran.
5. If `/data` was an anonymous volume, mount it with `-v <volume ID>:/data`. Leave out any other `/data` mount of your original flags.
6. If you prepared the CA file in step 1, add these two lines after the `NO_PROXY` line. Also check the table in [Start the container with the CA](add-your-corporate-ca.md#start-the-container-with-the-ca):

   ```bash
     -v /opt/umh/certs:/certs:ro,z \
     -e SSL_CERT_DIR=/etc/ssl/certs:/certs \
   ```

7. Run the command.
8. If you created the helper container, remove it now. Until the new container ran, it kept the volume from being deleted:

   ```bash
   docker rm umh-data-helper
   ```

## Check that the instance runs

umh-core needs about a minute to start and connect.

1. Wait a minute.
2. Check that the instance shows as online in the Management Console and that [`umh_fsmv2_worker_network_errors_total`](../../../usage/instances/agent/metrics.md#read-the-metrics) stops rising.
