# TLS and Certificates

This page covers the TLS connections to the Management Console: which hosts your browser and your umh-core instances connect to, who issues the certificates, and what happens when a corporate firewall inspects the traffic. The certificates that umh-core manages on the instance, and the access to your instances that a [passphrase](../management-console/authentication/passwords-and-passphrases.md) unlocks, are a different topic and are not covered here.

## Hosts and certificates

| Host | Who connects | Certificate |
| --- | --- | --- |
| `management.umh.app` | Your browser for the console, umh-core for its API, and Docker for image pulls | Issued by a publicly trusted certificate authority and renewed automatically |
| `auth.management.umh.app` | Your browser during sign-in | Issued by a publicly trusted certificate authority and renewed automatically |

Both certificates chain to roots carried by the major browser and operating-system trust stores. There is nothing to install and nothing to pin on your side. The leaf certificate changes at every renewal and the intermediate certificate can change with it, so allowlist the two hostnames in your firewall, not certificate fingerprints.

## Supported TLS versions

| Version | `management.umh.app` | `auth.management.umh.app` |
| --- | --- | --- |
| TLS 1.3 | Accepted | Accepted |
| TLS 1.2 | Accepted | Accepted |
| TLS 1.1 and older | Refused | Refused |

This table is what the two hosts accept today. What UMH requires, and from when, is in [Cryptography](cryptography.md).

Both hosts send HTTP Strict Transport Security headers, so a browser that has visited them once refuses plain HTTP afterwards. Both hosts also offer HTTP/2 and HTTP/3 to browsers.

umh-core validates the certificate against the trust store of its container. It sets no minimum version of its own, so it runs on the Go standard library's floor of TLS 1.2 and negotiates TLS 1.3 where the far side offers it. See [Cryptography](cryptography.md) for what UMH requires.

The browser-facing endpoints above are public endpoints, where UMH does not choose the software at both ends. The connection from umh-core to the Management Console is UMH-controlled at both ends, unless an inspecting firewall terminates it in between. [Cryptography](cryptography.md) sets a different requirement for each case.

## Certificate authorities

The Management Console does not run a certificate authority for its own endpoints. Trust comes from the public roots in the browser or operating system, and in the umh-core container from the `ca-certificates` package installed in the container image.

Certificate authorities inside umh-core, such as the one that signs certificates for your bridges and users, are unrelated to the TLS connection to the console.

## Corporate TLS inspection

A firewall that inspects TLS terminates the connection itself and presents a certificate signed by your corporate certificate authority instead of the public one.

- **Browser.** Sign-in and the console keep working as long as the corporate certificate authority is in the operating system's trust store, which your IT usually manages. This applies to `auth.management.umh.app` as well.
- **umh-core.** The container trusts only the public roots by default, so it refuses the corporate certificate. Add your corporate certificate authority to the container's trust store. See [Instance Stays Offline Behind a Corporate Firewall](../usage/instances/communicator/instance-offline-behind-corporate-firewall.md) for the steps. Proxy settings usually go together with inspection and are in [Network Configuration](../production/security/umh-core/network-configuration.md#proxy-configuration).

## ALLOW_INSECURE_TLS

From v0.44.42, `ALLOW_INSECURE_TLS` and `agent.communicator.allowInsecureTLS` no longer turn off certificate validation. umh-core always validates the certificate of `management.umh.app` when it logs in to the Management Console, and requires TLS 1.2 or higher. A value that is still set does no harm. To trust a firewall that inspects TLS, add your corporate certificate authority as described in [Instance Stays Offline Behind a Corporate Firewall](../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container).

On v0.44.41 and earlier, `true` turns off certificate validation for that connection, so anyone who can intercept the traffic can read it. Remove the setting and upgrade.
