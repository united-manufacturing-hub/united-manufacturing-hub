# Network and Connections

This page explains which hosts your firewall must let umh-core, your browser and the Docker host reach, and which certificates those hosts present. It also explains what to set when a corporate firewall or proxy keeps the instance from showing as online in the Management Console. The steps need access to the Docker host and to the firewall and proxy settings, so you may need your IT department.

If an instance already shows as offline, start with [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md). This page does not cover access to your instances. Your passphrase unlocks that access, and behind it is a permission grant, which does not depend on the certificates on this page. See [Passwords and Passphrases](../../../management-console/authentication/passwords-and-passphrases.md).

## Hosts to allowlist

Your firewall must let umh-core, your browser and the Docker host connect to these hosts.

| Host | Who connects | Protocol | Port |
| --- | --- | --- | --- |
| `management.umh.app` | umh-core for the Management Console API, your browser for the console, and the Docker host for image pulls | TCP (HTTPS) | 443 |
| `auth.management.umh.app` | Your browser during sign-in | TCP (HTTPS) | 443 |

Sign-in with Google, LinkedIn or single sign-on also sends your browser to that provider. The sign-in pages also contact other hosts for analytics and images, and work when your firewall blocks them.

umh-core needs only outbound connections to the internet. If you publish a port with `-p`, bind it to an address on a trusted network. The [metrics](../../../usage/instances/agent/metrics.md) endpoint on port 8080, for example, accepts any client that reaches it.

Allowlist the hostnames, not IP addresses or certificate fingerprints. Both can change without notice. The leaf certificate changes at every renewal, and the intermediate certificate can change with it.

## Certificate authorities

`management.umh.app` and `auth.management.umh.app` present certificates from a publicly trusted certificate authority (CA). UMH renews them automatically. They chain to public roots that browsers and operating systems ship with. Without TLS inspection, there is nothing to install and nothing to pin.

In the umh-core container, trust comes from the `ca-certificates` package in the image. The container ignores the trust store of the Docker host, including a CA you add there. Follow [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) instead.

umh-core reads the trust store when it first connects, so it uses a CA you add to a running container only after the container restarts.

For the TLS versions and algorithms that UMH approves, see [Cryptography](../../../reference/cryptography.md).

## Corporate TLS inspection

A firewall that inspects TLS decrypts HTTPS traffic. It replaces the certificate of each server with one that your company's own certificate authority signs, the corporate CA. The firewall can then read the credential that umh-core logs in with. That credential does not expire: whoever reads it can log in to the Management Console as this instance until you replace the instance.

Where your firewall policy allows it, exclude `management.umh.app` from TLS inspection. The firewall then cannot read that connection, and umh-core can connect without your corporate CA. This does not apply to an `https://` proxy whose own certificate your corporate CA signed. umh-core checks that certificate too, so it still needs your corporate CA.

For every connection that the firewall inspects, the client must trust your corporate CA:

- **Browser.** Sign-in on `auth.management.umh.app` and the console on `management.umh.app` work if your corporate CA is in the trust store of the operating system. Your IT department often manages that store.
- **umh-core.** It trusts only public certificate authorities and rejects the corporate certificate. The error counter `umh_fsmv2_worker_network_errors_total` rises, and the instance stays offline in the Management Console. Follow [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md) to check this and add your corporate CA.
- **Docker host.** `docker pull` fails with an x509 error until the Docker daemon trusts your corporate CA. See [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error).

## Proxy configuration

A network that needs a proxy often inspects TLS too. The container then needs both the proxy variables and your corporate CA.

umh-core connects to `management.umh.app` over HTTPS, so it uses `HTTPS_PROXY`. With only `HTTP_PROXY` set, it connects without the proxy. The lowercase variants work too, and the proxy can be an HTTP or an HTTPS proxy (`http://` or `https://`).

Bridges are a [product feature](../../../product-features-and-supported-paths.md). They read from an external system, such as a PLC, and can write to one. They run in the same container and use the same variables: `HTTPS_PROXY` for HTTPS and `HTTP_PROXY` for plain HTTP. A bridge that connects to an external system over HTTPS goes through the proxy, unless that system is in `NO_PROXY`. Over plain HTTP, it goes through the proxy only if `HTTP_PROXY` is set. Set `HTTP_PROXY` only if a bridge must reach a system over plain HTTP through the proxy. Add the systems on your own network to `NO_PROXY`, by the name or address that the bridge uses, such as `.plant.local` or `10.0.0.0/8`. An IP range matches only a bridge that connects by IP address, not by name.

These variables apply only inside the container. The Docker daemon pulls the image with its own proxy settings (see [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error)).

For a proxy that needs a login, put the user name and password in the proxy URL, as in `http://username:password@proxy.company.com:8080`. Percent-encode special characters in them, for example `%2F` for `/`. umh-core and the bridges support only basic authentication with the proxy, not NTLM or Kerberos.

{% hint style="warning" %}
With an `http://` proxy, the user name and password cross your network unencrypted, so prefer an `https://` proxy. Anyone who can run `docker inspect` on the Docker host can read them. So can anyone who can edit a bridge or a stand-alone flow. Both run with the environment variables of the container and can read them. Use a proxy account that is used for nothing else and that can reach only the hosts that umh-core and your bridges need.
{% endhint %}

Remove and recreate the container for the variables to apply, because `docker restart` keeps the old environment. Before you remove it, check where it keeps its `/data` volume. A new container without your volume or directory at `/data` starts without your configuration and data.

{% hint style="warning" %}
Removing the container stops umh-core and every bridge in it until you start it again. Values the bridges would read during this time are not collected, and nothing is written. With `--rm` and an anonymous volume at `/data`, follow step 3 of that section to keep the volume alive, or removing the container also deletes your configuration and data. Plan this for a maintenance window.
{% endhint %}

If the firewall also inspects TLS, or your proxy is an `https://` proxy whose own certificate your corporate CA signed, first do steps 1 and 2 of [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container). Then follow step 3 of that section to check `/data` and remove the container. If you do not know whether either applies, [Find the cause](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#find-the-cause) prints the issuer of the certificate for `management.umh.app` and, for an `https://` proxy, of the proxy's own certificate.

Start the container again with the proxy variables, as in the example. A named volume or a bind mount in your original command keeps mounting `/data`: leave its flag as it is. If you wrote down an anonymous volume, add the mount that step 4 of that section describes in its place. The example also carries the two flags of step 4, which also says what to do if your original command already sets `SSL_CERT_DIR` or mounts a directory at `/certs`. Leave the `-v /opt/umh/certs` and the `SSL_CERT_DIR` lines out if you did not do steps 1 and 2. Replace `<your plant systems>` with the names and address ranges from above. Replace `<your original flags>` with the flags of your original command, one per line and each line ending in `\`. Replace `<VERSION>` with the version the old container ran.

```bash
docker run \
  -e HTTPS_PROXY=http://proxy.company.com:8080 \
  -e NO_PROXY=localhost,127.0.0.1,<your plant systems> \
  -v /opt/umh/certs:/certs:ro,z \
  -e SSL_CERT_DIR=/etc/ssl/certs:/certs \
  <your original flags> \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

Wait a minute. The instance shows as online in the Management Console, and `umh_fsmv2_worker_network_errors_total` stops rising.

## ALLOW_INSECURE_TLS

From v0.44.44, `ALLOW_INSECURE_TLS` and `agent.communicator.allowInsecureTLS` no longer turn off certificate validation. umh-core always validates the certificate of `management.umh.app`. To trust a firewall that inspects TLS, follow [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container).

umh-core stores the value `true` in `config.yaml`. If you ever go back to v0.44.43 or earlier, that version reads it again. Remove the variable from your `docker run` command and `agent.communicator.allowInsecureTLS` from [the config file](../../../usage/instances/edit-the-config-file.md).

On v0.44.41 and earlier, the value `true` turns off certificate validation in the communicator that `USE_FSMV2_TRANSPORT=true` replaces. That communicator runs by default up to v0.44.17. On v0.44.18 to v0.44.41, it runs only when `USE_FSMV2_TRANSPORT` is set to a false value, such as `false` or `0`. Anyone who can intercept its connections to `management.umh.app` can then read and change them.

To upgrade from v0.44.43 or earlier, first find out whether a firewall inspects TLS, with the command in [Find the cause](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#find-the-cause). If one does, do steps 1 and 2 of [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) before you upgrade. Behind such a firewall, umh-core needs your corporate CA to connect after the upgrade.

{% hint style="warning" %}
The update stops every bridge and flow of this instance until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

Follow [Updating](../../deployment/docker/updating.md) to upgrade to v0.44.44 or later. If you did steps 1 and 2, add the two flags of step 4 to its `docker run` command.
