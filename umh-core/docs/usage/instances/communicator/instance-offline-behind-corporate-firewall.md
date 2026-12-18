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
| A public certificate authority, for example `issuer=C=US, O=Let's Encrypt, …` | Nothing on the path replaces the certificate | Check that the instance uses the same proxy as the host. See [Connect Through a Proxy](../../../production/security/umh-core/connect-through-a-proxy.md) |
| An issuer that names your company or your firewall product | The firewall inspects TLS | [Add Your Corporate CA to the Container](../../../production/security/umh-core/add-your-corporate-ca.md) |
| No output | The connection failed. The firewall blocks `management.umh.app`, or the network requires a proxy | Ask your IT department which one applies. Then allow the connections in [Hosts to allowlist](../../../production/security/umh-core/network-configuration.md#hosts-to-allowlist), or set the proxy variables in [Connect Through a Proxy](../../../production/security/umh-core/connect-through-a-proxy.md) |

A network that needs a proxy often inspects TLS too. Set the proxy first, then check the counters again.

## Add your corporate CA to the container

umh-core trusts only public certificate authorities. It rejects the certificate that the firewall puts in place, and `umh_fsmv2_worker_network_errors_total` rises. Follow [Add Your Corporate CA to the Container](../../../production/security/umh-core/add-your-corporate-ca.md).

## Image pulls fail with an x509 error

The Docker host pulls the umh-core image from `management.umh.app` through the same firewall. If the firewall inspects TLS, `docker pull` fails with an error that ends in `x509: certificate signed by unknown authority`. Adding the CA to the container does not fix this, because Docker has its own trust store.

The proxy variables of the container do not apply here, because the Docker daemon pulls the image, not the container. If the host needs a proxy for the pull, configure it for the Docker daemon (see [Docker Engine](https://docs.docker.com/engine/daemon/proxy/) and [Docker Desktop](https://docs.docker.com/desktop/settings-and-maintenance/settings/#proxies)).

On Linux, put the corporate CA certificate file at `/etc/docker/certs.d/management.umh.app/ca.crt` on the Docker host. With rootless Docker, put it at `$XDG_CONFIG_HOME/docker/certs.d/management.umh.app/ca.crt` instead, which is normally `~/.config/docker/certs.d/management.umh.app/ca.crt`. On Docker Desktop, add it to the trust store of the operating system and restart Docker Desktop.
