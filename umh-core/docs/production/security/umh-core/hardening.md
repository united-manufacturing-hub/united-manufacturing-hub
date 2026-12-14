# Harden the Deployment

These steps harden a umh-core deployment on the Docker host. They need access to the Docker host and to the firewalls on its networks. Token Rotation also needs a Management Console role that may create and delete instances. See [Residual Risks](security-controls.md#residual-risks) for the risks these steps reduce.

## The AUTH_TOKEN

The `AUTH_TOKEN` is the instance's credential, so treat it like a password. Every process in the container can read it, see [R3 Shared AUTH_TOKEN inside the container](security-controls.md#r3-shared-auth_token-inside-the-container).

- Store a copy in your password manager or secret store, and keep it out of scripts and tickets.
- Limit who can read `/data` on the host, and who can run `docker inspect` on the container, which shows its environment variables.
- Watch the container's outbound connections, for example in the log of the connections your firewall blocks, see [Network Placement](#network-placement). Any connection other than the ones you configured can mean that a bridge or data flow configuration sends the token out.
- If the token may have leaked, replace it, see [Token Rotation](#token-rotation).

## Token Rotation

On the Community Plan, your company can register only one instance, see [Billing and Plans](../../../management-console/billing-and-plans/README.md). On that plan, remove the old instance first, then do steps 1 and 2.

1. In the Management Console, add a new instance and copy its `AUTH_TOKEN`. Adding and removing instances needs a role that may create and delete instances, see [Roles Reference](../../../management-console/users-and-permissions/roles-reference.md).
2. Remove the container and start a new one with the same volume at `/data`, as steps 2 and 3 of [Updating](../../deployment/docker/updating.md) show. Add `--env AUTH_TOKEN=<new token>` to the `docker run` command, because `/data` still holds the old token. The configuration stays in `/data`, so the new container keeps it.
3. Once the new instance shows as online in the Management Console, remove the old instance.

In a container that still has the old `AUTH_TOKEN` set, a token changed only in `config.yaml` gets overwritten: the container writes the old token back into `config.yaml` at its next start.

## Volume Permissions

`/data` must be writable by UID 1000 (umhuser), the user every process in the container runs as. A named Docker volume, as in [Setup](../../deployment/docker/setup.md), works as it is. If you mount a host directory at `/data` instead, give UID 1000 ownership before the first start, and close the directory to the other users on the host, because `config.yaml` in it holds the `AUTH_TOKEN`:

```bash
sudo mkdir -p /path/to/data
sudo chown -R 1000:1000 /path/to/data
sudo chmod 700 /path/to/data
```

On hosts with SELinux, add `:z` to the mount, see [Custom Data Location](../../../reference/container-layout.md#advanced-custom-data-location).

## Mounts

`/data` is the required mount for persistent storage. See [Filesystem Access](security-controls.md#filesystem-access) for what it holds.

Common additional mounts:

- Data files: network shares with CSV/JSON/XML production data
- Log files: from PLCs or other systems
- Use read-only mounts when bridges only need to read

Keep these host paths out of the container:

- The entire host filesystem (`/`)
- The Docker socket (`/var/run/docker.sock`)
- Host `/etc` or `/var` directories

## Network Placement

Deploy umh-core in a DMZ at Purdue Level 3, with firewalls on both OT and IT boundaries, per IEC 62443-3-3 zone architecture. Isolate OT zones from IT and internet networks, and restrict protocol access by IP address with firewall rules. To be managed from the Management Console, umh-core needs to reach `management.umh.app`. [Hosts to allowlist](network-configuration.md#hosts-to-allowlist) lists it with the other hosts. Each bridge also connects to the external systems it is configured for. A bridge's **IP Address** and **Port** settings name its external system, see [Bridges](../../../usage/data-flows/bridges.md#configuration). Allow these connections and block all others. Inbound, allow only the ports that other machines must reach, because every port umh-core listens on accepts any client that reaches it, see [Network Access](security-controls.md#network-access). See [Network and Connections](network-configuration.md) for proxy settings and TLS inspection.

For Modbus TCP and S7, these firewall rules are the compensating controls mapped in [C7 Industrial Protocol Security](security-controls.md#c7-industrial-protocol-security).

## Exposed HTTP Inputs

A data flow's HTTP server input accepts any client that reaches it. When it becomes reachable depends on the container's network, see [C4 Network Security](security-controls.md#c4-network-security).

1. Put a reverse proxy, such as nginx or HAProxy, in front of the input for authentication and TLS.
2. Give the input a fixed port for the reverse proxy: set `address` in its `http_server` configuration, such as `address: 0.0.0.0:4195`. Otherwise the input listens on a port that umh-core picks and that can change at every start.
3. Let only the reverse proxy reach the input. With a Docker bridge network, publish the input's port only on an address that the reverse proxy reaches. If the reverse proxy runs in a container on the same Docker network, it reaches the input directly, so leave the port unpublished. Every container on that network can reach the input, so share the network only with containers you trust. With host networking, block the port in the host firewall. In Kubernetes, use a NetworkPolicy.

## Redpanda Ports

The Redpanda broker inside the container serves only umh-core's own processes. Its Kafka API (port 9092), admin API (port 9644), schema registry (port 8081) and HTTP proxy (port 8082) accept any client that reaches them, because they are meant for those processes alone. Anyone who can reach them can read, write and delete all Unified Namespace data, bypassing bridges. The broker also listens on port 33145 for its internal RPC. Leave all five ports unpublished, and keep them off your network. With a Docker bridge network, the default, they stay out of reach of other machines, but every container on the same Docker network can reach them, such as the other services of a Docker Compose stack. Share that network only with containers you trust. With host networking (`--network host`), or in Kubernetes, they listen on the host's or the pod's address. If you run umh-core with host networking, block these ports in the host firewall. In Kubernetes, use a NetworkPolicy.

## PLC Polling

Start with conservative polling rates. Consult your device manual for each PLC model's limits for concurrent connections, polling rates, and tag counts, and test polling rates in non-production before deployment. S7 is particularly sensitive to connection overload.

## Log Forwarding

To keep a copy of the logs safe from changes by the processes in the container, forward them to a SIEM or another system with append-only storage. The logs are the files under `/data/logs/`, see [Container Layout](../../../reference/container-layout.md#logs). See [R8 Logs writable by every process](security-controls.md#r8-logs-writable-by-every-process) for why.

## Corporate CA

If a firewall on your network inspects TLS, exclude `management.umh.app` from the inspection where your firewall policy allows it, because the firewall can otherwise read the credential that umh-core logs in with, see [Corporate TLS inspection](network-configuration.md#corporate-tls-inspection). If the inspection has to stay, the container needs your corporate CA to connect. The steps are in [Add your corporate CA to the container](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container).
