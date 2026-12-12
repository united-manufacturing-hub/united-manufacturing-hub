# Harden the Deployment

These steps harden a umh-core deployment on the Docker host. They need access to the Docker host, and Token Rotation needs a Management Console role that may add and remove instances. See [Residual Risks](security-controls.md#residual-risks) for the risks these steps reduce.

## The AUTH_TOKEN

The `AUTH_TOKEN` is the instance's credential, so treat it like a password. Every process in the container can read it, see [R3 Shared AUTH_TOKEN inside the container](security-controls.md#r3-shared-auth_token-inside-the-container).

- Keep a copy in your password manager or secret store, not in scripts or tickets.
- Limit who can read `/data` on the host, and who can run `docker inspect` on the container, which shows its environment variables.
- Watch the container's outbound connections. A connection you did not configure can mean that a bridge or data flow configuration sends the token out.
- If the token may have leaked, replace it, see [Token Rotation](#token-rotation).

## Token Rotation

1. In the Management Console, add a new instance and copy its `AUTH_TOKEN`. Adding and removing instances needs a role that may create and delete instances, see [Roles Reference](../../../management-console/users-and-permissions/roles-reference.md).
2. Remove the container and start a new one with the new token in `AUTH_TOKEN` and the same volume at `/data`, as [Updating](../../deployment/docker/updating.md) shows. The configuration stays in `/data`, so the new container keeps it.
3. Once the new instance shows as online in the Management Console, remove the old instance.

Editing the token in `config.yaml` is not enough: a container that still has the old `AUTH_TOKEN` set writes it back into `config.yaml` at its next start.

## Volume Permissions

`/data` must be writable by UID 1000 (umhuser), the user every process in the container runs as. A named Docker volume, as in [Setup](../../deployment/docker/setup.md), needs nothing. If you mount a host directory at `/data` instead, give UID 1000 ownership before the first start:

```bash
sudo chown -R 1000:1000 /path/to/data
```

On hosts with SELinux, add `:z` to the mount, see [Custom Data Location](../../../reference/container-layout.md#advanced-custom-data-location).

## Mounts

`/data` is the required mount for persistent storage. See [Filesystem Access](security-controls.md#filesystem-access) for what it holds.

Common additional mounts:

- Data files: network shares with CSV/JSON/XML production data
- Log files: from PLCs or other systems
- Use read-only mounts when bridges only need to read

Never mount:

- The entire host filesystem (`/`)
- The Docker socket (`/var/run/docker.sock`)
- Host `/etc` or `/var` directories

## Network Placement

Deploy umh-core in a DMZ at Purdue Level 3, with firewalls on both OT and IT boundaries, per IEC 62443-3-3 zone architecture. Isolate OT zones from IT and internet networks, and restrict protocol access by IP address with firewall rules. To be managed from the Management Console, umh-core needs to reach `management.umh.app`. [Hosts to allowlist](network-configuration.md#hosts-to-allowlist) lists it with the other hosts, and says how to stop umh-core's error reports. Each bridge also connects to the external systems it is configured for. Allow these connections and block all others. See [Network and Connections](network-configuration.md) for proxy settings and TLS inspection.

For Modbus TCP and S7, which lack native encryption, these firewall rules are the compensating controls mapped in [Industrial Protocol Security](security-controls.md#c7-industrial-protocol-security).

## Exposed HTTP Inputs

umh-core has no built-in authentication for HTTP inputs. When a data flow's HTTP server input becomes reachable depends on the container's network, see [C4 Network Security](security-controls.md#c4-network-security).

1. Put a reverse proxy, such as nginx or HAProxy, in front of the input for authentication and TLS.
2. Let only the reverse proxy reach the input. With Docker's default bridge network, publish the input's port only on an address that the reverse proxy reaches. With host networking, or in Kubernetes, block the port in the host firewall or with a NetworkPolicy.

## Redpanda Ports

The Redpanda broker inside the container serves only umh-core's own processes. Its Kafka API (port 9092), admin API (port 9644) and schema registry (port 8081) have no authentication, because nothing outside the container is meant to reach them. Do not publish these ports, and do not make them reachable from your network. With the default Docker bridge network they are not reachable. With host networking (`--network host`), or in Kubernetes without a NetworkPolicy, they listen on the host's or the pod's address: anyone who can reach that address can read and write all Unified Namespace data, bypassing bridges, and delete it. If you run umh-core with host networking, block these ports in the host firewall.

## PLC Polling

Start with conservative polling rates. Consult your device manual for each PLC model's limits for concurrent connections, polling rates, and tag counts, and test polling rates in non-production before deployment. S7 is particularly sensitive to connection overload.

## Log Forwarding

To keep logs that no process in the container can change, forward them to a SIEM or another system with append-only storage. See [R8 Logs writable by every process](security-controls.md#r8-logs-writable-by-every-process) for why.

## Corporate CA

If a firewall on your network inspects TLS, it replaces the certificate of `management.umh.app` with one that your corporate CA signs, and the container needs your corporate CA to connect. The steps are in [Corporate TLS inspection](network-configuration.md#corporate-tls-inspection).
