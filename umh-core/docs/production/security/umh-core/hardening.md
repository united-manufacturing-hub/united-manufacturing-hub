# Harden the Deployment

These steps harden a umh-core deployment on the Docker host. They need access to the Docker host and to the instance in the Management Console. [Security Controls](security-controls.md) names the risks each step addresses.

## The AUTH_TOKEN

The AUTH_TOKEN is provided as an environment variable (`AUTH_TOKEN=xxx`) during the first container start and written to `/data/config.yaml` automatically. Subsequent starts read it from config.yaml; the environment variable is no longer required. This ensures configuration persists across container restarts without requiring environment variables every time.

Both storage locations are readable by all processes running as umhuser with UID 1000. Monitor network connections for unexpected outbound traffic, which can indicate exfiltration attempts. [Shared AUTH_TOKEN inside the container](security-controls.md#r3-shared-auth_token-inside-the-container) explains the risk. If the token may have been compromised, rotate it as in [Token Rotation](#token-rotation).

## Token Rotation

1. Create a new instance in Management Console.
2. Copy the new AUTH_TOKEN to the deployment configuration.
3. Update the container environment variable or config.yaml.
4. Remove the old instance from Management Console.

## Volume Permissions

The `/data` directory must be writable by UID 1000 (umhuser). Set ownership before starting:

```bash
sudo chown -R 1000:1000 /path/to/data
```

## Mounts

`/data` is the required mount for persistent storage. It holds the configuration files (config.yaml with AUTH_TOKEN), the logs (rolling logs for all services), and the Redpanda data (message broker storage). See [Access](security-controls.md#access) for the full access description.

Common additional mounts:

- Data files: network shares with CSV/JSON/XML production data
- Log files: from PLCs or other systems
- Use read-only mounts when bridges only need to read

Never mount:

- The entire host filesystem (`/`)
- The Docker socket (`/var/run/docker.sock`)
- Host `/etc` or `/var` directories

## Network Placement

Deploy umh-core in a DMZ at Purdue Level 3, with firewalls on both OT and IT boundaries, per IEC 62443-3-3 zone architecture. Isolate OT zones from IT and internet networks, and restrict protocol access by IP address with firewall rules. umh-core needs outbound HTTPS to `management.umh.app`. A bridge also reaches whatever external system it is configured for, so allow those addresses and nothing else. See [Network Configuration](network-configuration.md) for proxy settings and TLS inspection.

For Modbus TCP and S7, which lack native encryption, these firewall rules are the compensating controls mapped in [Industrial Protocol Security](security-controls.md#c7-industrial-protocol-security).

## Exposed HTTP Inputs

A data flow with an HTTP server input exposes a port within the container. Opening that port requires two teams: the application team configures the bridge via Management Console, and the security/infrastructure team explicitly exposes the container port. umh-core does not provide built-in authentication for HTTP inputs; deploy behind your standard reverse proxy (nginx, HAProxy) for authentication and TLS.

## Redpanda Ports

The Redpanda broker inside the container serves only umh-core's own processes. Its Kafka API (port 9092), admin API (port 9644) and schema registry (port 8081) have no authentication, because nothing outside the container is meant to reach them. Do not publish these ports, and do not make them reachable from your network. With the default Docker bridge network they are not reachable. With host networking (`--network host`), or in Kubernetes without a NetworkPolicy, they listen on the host's or the pod's address: anyone who can reach that address can read and write all Unified Namespace data, bypassing bridges, and delete it. If you run umh-core with host networking, block these ports in the host firewall.

## PLC Polling

Start with conservative polling rates. Consult your device manual for each PLC model's limits for concurrent connections, polling rates, and tag counts, and test polling rates in non-production before deployment. S7 is particularly sensitive to connection overload.

## Log Forwarding

Customers requiring tamper-proof logs should forward logs to external SIEM systems with append-only storage. Every process running as umhuser (UID 1000) can read and potentially modify the log files in /data/logs/; see [Container Security](security-controls.md#c1-container-security) for why.

## Corporate CA

If a firewall on your network inspects TLS, it replaces the certificate of `management.umh.app` with one that your corporate CA signs, and the container needs your corporate CA to connect. The steps are in [Network Configuration](network-configuration.md#corporate-tls-inspection).
