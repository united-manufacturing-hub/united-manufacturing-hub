# Network and Connections

This page explains which hosts your firewall must let umh-core, your browser and the Docker host reach, and which certificates those hosts present. It also links the steps for when a corporate firewall or proxy keeps the instance from showing as online in the Management Console. The steps need access to the Docker host and to the firewall and proxy settings, so you may need your IT department.

If an instance already shows as offline, start with [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md).

## Hosts to allowlist

Your firewall must let umh-core, your browser and the Docker host connect to these hosts.

| Host | Who connects | Protocol | Port |
| --- | --- | --- | --- |
| `management.umh.app` | umh-core for the Management Console API, your browser for the console, and the Docker host for image pulls | TCP (HTTPS) | 443 |
| `auth.management.umh.app` | Your browser during sign-in | TCP (HTTPS) | 443 |

umh-core needs only outbound connections to the internet. The ports umh-core listens on are listed in [umh-core Security Controls](security-controls.md#network-access). If you publish a port with `-p`, bind it to an address on a trusted network. The [metrics](../../../usage/instances/agent/metrics.md) endpoint on port 8080, for example, accepts any client that reaches it.

Allowlist the hostnames, not IP addresses or certificate fingerprints. Both can change without notice. The leaf certificate changes at every renewal, and the intermediate certificate can change with it.

## Certificate authorities

`management.umh.app` and `auth.management.umh.app` present certificates from a publicly trusted certificate authority (CA). UMH renews them automatically. They chain to public roots that browsers and operating systems ship with. Without TLS inspection, there is nothing to install and nothing to pin.

In the umh-core container, trust comes from the `ca-certificates` package in the image. The container ignores the trust store of the Docker host, including a CA you add there. Follow [Add Your Corporate CA to the Container](add-your-corporate-ca.md) instead.

For the TLS versions and algorithms that UMH approves, see [Cryptography](../../../reference/cryptography.md).

## If your firewall inspects TLS

A firewall that inspects TLS can read the credential umh-core uses to log in to the Management Console, and that credential does not expire. Whoever can read the traffic that the firewall decrypts can log in as this instance until you replace the instance.

Such a firewall decrypts HTTPS traffic. It replaces the certificate of each server with one that your company's own certificate authority signs, the corporate CA.

Where your firewall policy allows it, exclude `management.umh.app` from TLS inspection. The firewall then cannot read that connection, and umh-core can connect without your corporate CA. This does not apply to an `https://` proxy whose own certificate your corporate CA signed. umh-core checks that certificate too, so it still needs your corporate CA.

For every connection that the firewall inspects, the client must trust your corporate CA:

- **Browser.** Sign-in on `auth.management.umh.app` and the console on `management.umh.app` work if your corporate CA is in the trust store of the operating system. Your IT department often manages that store.
- **umh-core.** It trusts only public certificate authorities and rejects the corporate certificate. Follow [Add Your Corporate CA to the Container](add-your-corporate-ca.md).
- **Docker host.** `docker pull` fails with an x509 error until the Docker daemon trusts your corporate CA. See [Image pulls fail with an x509 error](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#image-pulls-fail-with-an-x509-error).

## If your network sends traffic through a proxy

Set `HTTPS_PROXY` on the container and recreate the container. [Connect Through a Proxy](connect-through-a-proxy.md) has the steps and says which connections of umh-core and the bridges use the proxy.

## ALLOW_INSECURE_TLS

From v0.44.44, `ALLOW_INSECURE_TLS` and `agent.communicator.allowInsecureTLS` no longer turn off certificate validation. umh-core always validates the certificate of `management.umh.app`. To trust a firewall that inspects TLS, follow [Add Your Corporate CA to the Container](add-your-corporate-ca.md).

umh-core stores the value `true` in `config.yaml`. If you ever go back to v0.44.43 or earlier, that version reads it again. Remove the variable from your `docker run` command and `agent.communicator.allowInsecureTLS` from [the config file](../../../usage/instances/edit-the-config-file.md).

On v0.44.41 and earlier, the value `true` turns off certificate validation in the communicator that `USE_FSMV2_TRANSPORT=true` replaces. That communicator runs by default up to v0.44.17. On v0.44.18 to v0.44.41, it runs only when `USE_FSMV2_TRANSPORT` is set to a false value, such as `false` or `0`. Anyone who can intercept its connections to `management.umh.app` can then read and change them.

To upgrade from v0.44.43 or earlier, first find out whether a firewall inspects TLS, with the command in [Find the cause](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#find-the-cause). If one does, do [Prepare the CA file](add-your-corporate-ca.md#prepare-the-ca-file) before you upgrade. Behind such a firewall, umh-core needs your corporate CA to connect after the upgrade.

{% hint style="warning" %}
The update stops every bridge and flow of this instance until the new container has started them again. Values your devices send in that time may be lost. Plan a maintenance window.
{% endhint %}

Follow [Update with Docker](../../deployment/docker/updating.md) to upgrade to v0.44.44 or later. If you prepared the CA file, add the two flags of [Start the container with the CA](add-your-corporate-ca.md#start-the-container-with-the-ca) to its `docker run` command.
