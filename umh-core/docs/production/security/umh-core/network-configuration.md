# Network and Connections

What umh-core connects to, which certificates it expects, and what to change when a corporate firewall sits in the way.

## Hosts to allowlist

| Host | Who connects | Protocol | Port |
| --- | --- | --- | --- |
| `management.umh.app` | umh-core for its API, your browser for the console, and Docker for image pulls | HTTPS | 443 |
| `auth.management.umh.app` | Your browser during sign-in | HTTPS | 443 |

No inbound connections from the internet are required.

Allowlist the hostnames, not IP addresses or certificate fingerprints. The leaf certificate changes at every renewal and the intermediate certificate can change with it, so a fingerprint allowlist breaks without notice.

## Certificate authorities

Both hosts present certificates from a publicly trusted certificate authority, renewed automatically. They chain to public roots that ship with every current browser and operating system, so there is nothing to install and nothing to pin.

In the umh-core container, trust comes from the `ca-certificates` package in the container image. The container does not use the Docker host's trust store: it sees only the image's own filesystem, so a certificate authority added on the host has no effect inside it.

umh-core reads the trust store once, when it starts. A certificate authority added to a running container is not picked up until the container starts again, and a `docker exec` used to test it will succeed while umh-core keeps failing, because the test runs as a new process.

For the TLS versions and algorithms these connections use, see [Cryptography](../../../reference/cryptography.md).

## Corporate TLS inspection

A firewall that inspects TLS terminates the connection itself and presents a certificate signed by your corporate certificate authority instead of the public one.

- **Browser.** Sign-in and the console keep working as long as your corporate certificate authority is in the operating system's trust store, which your IT usually manages. This applies to `auth.management.umh.app` as well.
- **umh-core.** The container trusts only the public roots, so it refuses the corporate certificate, `umh_fsmv2_worker_network_errors_total` rises, and the instance stays offline in the Management Console. Add your corporate certificate authority to the container's trust store. [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md) shows how to confirm this and gives the steps.

## Proxy configuration

In most corporate environments a proxy and TLS inspection go together, and the container then needs both the proxy variables and your corporate certificate authority.

Add the proxy variables to the `docker run` command. An existing container must be removed and started again with the new flags, as in [step 4](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) of the corporate CA steps. The container's bridges stop until it is back up.

```bash
docker run \
  -e HTTP_PROXY=http://proxy.company.com:8080 \
  -e HTTPS_PROXY=http://proxy.company.com:8080 \
  -e NO_PROXY=localhost,127.0.0.1,.local \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

`HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` are supported, and their lowercase variants. HTTP and HTTPS proxies are supported.

For an authenticated proxy, put the credentials in the URL:

```bash
-e HTTP_PROXY=http://username:password@proxy.company.com:8080
```

## ALLOW_INSECURE_TLS

From v0.44.42, `ALLOW_INSECURE_TLS` and `agent.communicator.allowInsecureTLS` no longer turn off certificate validation. umh-core always validates the certificate of `management.umh.app` when it logs in to the Management Console. A value that is still set does no harm. To trust a firewall that inspects TLS, add your corporate certificate authority as described in [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container).

On v0.44.41 and earlier, `true` turns off certificate validation for that connection, so anyone who can intercept the traffic can read it. Remove the setting and upgrade.
