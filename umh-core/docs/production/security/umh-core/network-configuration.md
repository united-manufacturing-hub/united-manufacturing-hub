# Network and Connections

This page explains which hosts umh-core and your browser connect to, and which certificates those hosts present. It also explains what to set when a corporate firewall or proxy is in the way. The steps need access to the Docker host and to the firewall and proxy settings, so you may need your IT department.

If an instance already shows as offline, start with [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md). Access to your instances is a different topic: it rests on a permission grant, not on a certificate, and your passphrase unlocks it. See [Passwords and Passphrases](../../../management-console/authentication/passwords-and-passphrases.md).

## Hosts to allowlist

Your firewall must let umh-core, your browser and the Docker host connect to these hosts.

| Host | Who connects | Protocol | Port |
| --- | --- | --- | --- |
| `management.umh.app` | umh-core for its API, your browser for the console, and the Docker host for image pulls | HTTPS | 443 |
| `auth.management.umh.app` | Your browser during sign-in | HTTPS | 443 |

No inbound connections from the internet are required.

Allowlist the hostnames, not IP addresses or certificate fingerprints. Both can change without notice. The leaf certificate changes at every renewal, and the intermediate certificate can change with it.

umh-core also sends error reports to UMH through Sentry, an error-tracking service, at `o4507265932394496.ingest.de.sentry.io` on port 443 (HTTPS). A report has the error message, the stack traces and version of umh-core, the instance ID and the hostname of the container. Error messages can contain names and values from the configuration. Allowlist this host to send the reports to UMH, or block it to stop them. umh-core works either way.

## Certificate authorities

If your network does not inspect TLS, there is nothing to install and nothing to pin. `management.umh.app` and `auth.management.umh.app` present certificates from a publicly trusted certificate authority (CA). They are renewed automatically and chain to public roots that browsers and operating systems include.

In the umh-core container, trust comes from the `ca-certificates` package in the image. The container does not use the trust store of the Docker host, so a CA you add there has no effect in the container. Follow [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) instead.

umh-core reads the trust store the first time it connects and does not read it again until it restarts. A CA you add to a running container takes effect only after the container restarts.

For the TLS versions and algorithms that UMH approves, see [Cryptography](../../../reference/cryptography.md).

## Corporate TLS inspection

A firewall that inspects TLS terminates the connection itself and presents a certificate signed by your corporate CA instead of the public one. The firewall decrypts the connection. It can read everything that passes through, including the credential that umh-core logs in with.

Where your firewall policy allows it, exclude `management.umh.app` from TLS inspection. The firewall then cannot read that connection, and umh-core can connect without your corporate CA.

For every connection that the firewall inspects, the client must trust your corporate CA:

- **Browser.** Sign-in on `auth.management.umh.app` and the console on `management.umh.app` work if your corporate CA is in the trust store of the operating system. Your IT usually manages that store.
- **umh-core.** It trusts only public roots, so it refuses the corporate certificate. `umh_fsmv2_worker_network_errors_total` rises, and the instance stays offline in the Management Console. Follow [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md) to check this and add your corporate CA.
- **Docker host.** `docker pull` fails with an x509 error until the Docker daemon trusts your corporate CA. See [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error).

## Proxy configuration

A proxy and TLS inspection usually go together. The container then needs both the proxy variables and your corporate CA.

umh-core connects to `management.umh.app` over HTTPS, so it uses `HTTPS_PROXY`. With only `HTTP_PROXY` set, it connects without the proxy. Set both. The lowercase variants work too, and the proxy can be an HTTP or an HTTPS proxy (`http://` or `https://`).

Bridges run in the same container and use the same variables. A bridge that connects to an external system over HTTP or HTTPS goes through the proxy, unless that system is in `NO_PROXY`. Add the systems on your own network to `NO_PROXY`, by the name or address that the bridge uses, such as `.plant.local` or `10.0.0.0/8`. An IP range matches only a bridge that connects by IP address, not by name.

These variables apply only inside the container. The Docker daemon pulls the image with its own proxy settings (see [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error)).

To add the variables to an existing container, you must remove it and start it again. Before you remove it, check where it keeps its `/data` volume. A new container without your volume or directory at `/data` starts without your configuration and data. Step 3 of [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) shows the check.

{% hint style="warning" %}
When you remove the container, umh-core and every bridge in it stop until the new one is running. Values the bridges would read during this time are not collected, and nothing is written. Plan this for a maintenance window.
{% endhint %}

Add the proxy variables to your `docker run` command. Then remove the container and start it again, as steps 3 and 4 of [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) describe. In the example, replace `<your original flags>` with the flags of your original command, one per line and each line ending in `\`.

```bash
docker run \
  -e HTTP_PROXY=http://proxy.company.com:8080 \
  -e HTTPS_PROXY=http://proxy.company.com:8080 \
  -e NO_PROXY=localhost,127.0.0.1,.local \
  <your original flags> \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

For a proxy that needs a login, put the credentials in the URL of both variables.

{% hint style="warning" %}
Anyone who can run `docker inspect` on the Docker host can read the credentials. So can anyone who can edit a bridge, because bridges run with the environment variables of the container and can read them. Use a proxy account that is used for nothing else.
{% endhint %}

```bash
  -e HTTP_PROXY=http://username:password@proxy.company.com:8080 \
  -e HTTPS_PROXY=http://username:password@proxy.company.com:8080 \
```

## ALLOW_INSECURE_TLS

From v0.44.44, `ALLOW_INSECURE_TLS` and `agent.communicator.allowInsecureTLS` have no effect. umh-core always validates the certificate of `management.umh.app`. A value that is still set does no harm. To trust a firewall that inspects TLS, follow [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container).

On v0.44.43 and earlier, the value `true` can turn off certificate validation for connections to `management.umh.app`. Anyone who can intercept the traffic can then read and change it.

{% hint style="warning" %}
An upgrade replaces the container, so umh-core and every bridge in it stop until the new one is running. Values the bridges would read during this time are not collected, and nothing is written. Plan a maintenance window.
{% endhint %}

Follow [Updating](../../deployment/docker/updating.md) to upgrade to v0.44.44 or later. If a firewall inspects TLS, add your corporate CA in the same step, as [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) describes. Otherwise umh-core cannot connect after the upgrade.
