# umh-core Security Controls

umh-core protects external industrial systems from compromise caused by vulnerabilities in the software. It does not protect against a malicious operator, a misconfiguration, or a compromised host. This page lists the controls that do the protecting, and the limits they leave standing. [Shared Responsibility](shared-responsibility.md) names who runs each control. For who could attack and what they could do, see the [Threat Model](../../../management-console/security/threat-model.md).

Each control and limit below carries an identifier. An identifier is never reused and never renumbered: when something is withdrawn it is marked withdrawn and kept, so a requirement cited in an assessment still means the same thing later.

## Controls

umh-core's security controls span container security, logging and audit, access control, network security, cryptography, supply chain integrity, and industrial protocol handling. Each control is mapped to applicable industry standards (NIST, IEC 62443, OWASP).

### C1 Container Security

**Applicable Standards**: OWASP Docker Security Cheat Sheet requirement 2 (non-root user), NIST SP 800-190 (least privilege principle for containers), IEC 62443-4-2 CR 2.1 (authorization enforcement and least privilege at Security Level 2)

**Implementation**: All umh-core processes run as non-root user umhuser with UID 1000, preventing privilege escalation attacks. Each component operates in a separate process namespace isolated from the host, with limited filesystem access restricted to explicitly mounted paths only. The minimal Alpine Linux base image reduces the attack surface by excluding unnecessary system utilities and libraries.

**Deployment Considerations**: All bridges and [data flows](../../../usage/data-flows/) run as the same Linux user within the container, with no per-component user isolation. This design prioritizes non-root security over internal process isolation, as user switching requires root capabilities unavailable in non-root containers.

The container boundary remains enforced despite shared user access. Bridges cannot access the host filesystem except through explicitly mounted paths, cannot see host processes, and network isolation applies unless explicitly disabled with host networking mode.

The container cannot escalate to root privileges even if a bridge is compromised. It runs in Kubernetes environments that do not permit privileged containers or special permissions.

**Note**: Mounted volumes must be writable by UID 1000. See [Volume Permissions](hardening.md#volume-permissions).

### C2 Logging and Audit Trail

**Applicable Standards**: NIST SP 800-53 AU-2 and AU-3 (comprehensive audit logging with timestamps, event types, and outcomes), NIST SP 800-92 (log generation, storage, and protection), IEC 62443-4-2 CR 2.8 (auditable events for security-relevant actions)

**Implementation**: All services write structured logs to /data/logs/ with S6 supervision, with an ISO 8601 timestamp on every line. FSM state transitions are tracked for all components, with rolling log rotation to manage storage. Logs capture configuration changes, component lifecycle events, and connection status for all industrial protocols and data flows.

**Deployment Considerations**: Logging tracks system events and component states but does not capture individual user actions performed through the Management Console interface.

### C3 Access Control and Authentication

**Applicable Standards**: NIST SP 800-53 AC-6 (least privilege access control), IEC 62443-4-2 CR 1.2 (software process and device identification and authentication), NIST SP 800-171 IA-2 (identification and authentication of organizational users)

**Implementation**: Each umh-core instance authenticates to the Management Console using a unique AUTH_TOKEN shared secret combined with a per-instance InstanceUUID. The AUTH_TOKEN is generated in your browser when you add the instance, from 32 bytes of cryptographically secure randomness, and it has no default value. UMH's servers receive and store only a hash of a hash of it, so the Management Console cannot read the token back. You pass it to the container yourself and keep the only copy. The Management Console provides the user authentication layer for operator access. TLS encryption protects authentication tokens during transmission to management.umh.app.

**Deployment Considerations**: The AUTH_TOKEN is instance-level and shared across all components within the container.

### C4 Network Security

**Applicable Standards**: NIST SP 800-82 (defense in depth for OT/ICS environments and network segmentation), IEC 62443-3-3 SR 5.1 (zone and conduit architecture for edge gateway deployment), IEC 62443-4-2 CR 5.1 (network segmentation support)

**Implementation**: umh-core runs at the edge only; see [Deployment Model: Edge-Only Architecture](#deployment-model-edge-only-architecture) for the network architecture. By default, no services listen for inbound internet connections. However, customers can configure data flows with HTTP server inputs that expose ports within the container. umh-core does not provide built-in authentication for HTTP inputs. The input listens inside the container, and it is reachable from outside only if the container publishes that port, which is set when the container starts. A data flow configuration alone does not publish a port. Network isolation is enforced through separate network namespaces unless explicitly configured otherwise.

**Deployment Considerations**: An air-gapped site runs umh-core without the Management Console and is configured through `config.yaml`; see [Deployment Model: Edge-Only Architecture](#deployment-model-edge-only-architecture). Network segmentation and firewall rules must be configured properly by the customer to achieve defense in depth. The steps are in [Network Placement](hardening.md#network-placement).

### C5 Cryptography and TLS

**Applicable Standards**: NIST SP 800-52 (TLS 1.2+ configuration with modern cipher suites), NIST SP 800-53 SC-8 (transmission confidentiality and integrity), IEC 62443-4-2 CR 4.3 (use of cryptography conforming to applicable standards and regulations)

**Implementation**: All connections to management.umh.app use TLS, with certificate validation always on from v0.44.42, using Go's standard library crypto packages. TLS 1.3 is used where both ends support it, and TLS 1.2 is the floor: a corporate proxy or inspecting firewall terminates the connection and opens its own, and that segment can be limited to TLS 1.2. For the algorithms UMH approves, see [Cryptography](../../../reference/cryptography.md).

**Deployment Considerations**: From v0.44.42 no configuration option disables certificate validation, and the minimum TLS version cannot be lowered. On v0.44.41 and earlier, `ALLOW_INSECURE_TLS` turns validation off for the connection to the Management Console, so a deployment on those versions does not have this property until it is upgraded, see [ALLOW_INSECURE_TLS](network-configuration.md#allow_insecure_tls). Corporate environments with TLS inspection should add their corporate CA certificate to the container's trusted certificates instead. See [Instance Stays Offline Behind a Corporate Firewall](../../../usage/instances/communicator/instance-offline-behind-corporate-firewall.md#add-your-corporate-ca-to-the-container) for the steps.

### C6 Supply Chain Security

**Applicable Standards**: OWASP Docker Security Cheat Sheet requirement 0 (regular image updates and vulnerability scanning), NIST SP 800-161 (SBOM generation, vulnerability management, and supply chain risk controls), IEC 62443-4-1 SR-5 (product defect management and security vulnerability tracking)

**Implementation**: All container images undergo automated vulnerability scanning with Aikido. SBOM and OSS License Compliance is tracked through FOSSA. The compliance dashboard at trust.umh.app tracks standards alignment (such as ISO27001 or NIST) through Vanta.

**Deployment Considerations**: Supply chain security depends on timely updates from upstream dependencies and proper image verification during deployment.

### C7 Industrial Protocol Security

**Applicable Standards**: OWASP OT Top 10 number 9 (legacy protocol security limitations and risks), IEC 62443-3-3 SR 5.1 (network segmentation for operational technology protocols), IEC 62443-4-2 CR 3.1 (communication integrity requirements)

**Implementation**: umh-core supports industrial protocols including OPC UA (with certificate-based security), MQTT (with TLS support), Modbus TCP, and S7 communication. Connections are managed through protocol-specific bridges with configurable security parameters where the underlying protocol provides security features.

**Deployment Considerations**: Modbus TCP and S7 protocols lack native encryption capabilities due to inherent protocol design limitations. Compensating controls include network segmentation to isolate OT zones from IT and internet networks, physical security requirements for deployment locations, and firewall rules to restrict protocol access by IP address. These compensating controls must be implemented by the customer as part of their overall IEC 62443-3-3 zone architecture.

## Limits

The controls above leave the following standing. Each item says what is not covered, and why.

### R1 Malicious operator or misconfiguration

An operator with access to the Management Console UI or direct filesystem access to config.yaml can deploy bridge configurations that connect to external industrial systems, exfiltrate the AUTH_TOKEN via outbound network requests, or read sensitive data from mounted volumes. Accidental misconfiguration poses similar risks: operators copying configuration snippets from the internet (blog posts, forums, examples) may inadvertently expose ports, enable insecure settings, or introduce vulnerable patterns without understanding the security implications.

### R2 Compromised runtime, host, or control plane

umh-core cannot protect against compromise of the underlying container runtime, host operating system, or Kubernetes control plane.

### R3 Shared AUTH_TOKEN inside the container

The AUTH_TOKEN is provided as an environment variable during the first container start and written to `/data/config.yaml`, where it persists across restarts. Both storage locations are readable by all processes running as umhuser with UID 1000: all bridges handling protocol converters, data flows, and stream processors, any process started within the container, and any code executed via bridge configurations. A malicious bridge configuration could exfiltrate the AUTH_TOKEN via outbound network requests. See [Token Rotation](hardening.md#token-rotation) for the rotation steps.

### R4 No per-user enforcement on the instance

AUTH_TOKEN authorizes the umh-core instance to communicate with Management Console. Once authorized, any user within that organization can perform all actions on this instance through the Management Console UI. The instance does not enforce per-user permissions; the Management Console's decision is final.

### R5 Not for safety-instrumented systems

{% hint style="danger" %}
umh-core is NOT SIL-rated and must not be used in safety-instrumented systems. Refer to IEC 61508/61511 for safety requirements.
{% endhint %}

### R6 PLC overload

Aggressive polling can overwhelm PLCs and cause CPU overload or crashes. Each PLC model has different limits for concurrent connections, polling rates, and tag counts. S7 protocol is particularly sensitive to connection overload. See [PLC Polling](hardening.md#plc-polling) for the steps to take before deployment.

## Deployment Model: Edge-Only Architecture

umh-core is designed for edge-only deployment with a specific network architecture. The system requires outbound HTTPS connections to management.umh.app for configuration synchronization and, if you allow it, to UMH's Sentry host for error reports, see [Hosts to allowlist](network-configuration.md#hosts-to-allowlist). It supports outbound connections to external systems such as MQTT brokers, OPC UA servers, Modbus devices and APIs. No services are designed for inbound internet connections.

The deployment position is the boundary between the OT and IT networks, on-premises at customer sites, with a firewall on each side. [Network Placement](hardening.md#network-placement) gives the steps. No service listens for inbound connections from the internet. The Management Console queues configuration changes, and instances pull them on their own schedule. umh-core sits between the OT network and IT infrastructure, at the boundary.

umh-core runs with or without a connection to the Management Console. When `API_URL` or `AUTH_TOKEN` is unset it starts and supervises its flows as usual and records that it is running without the Console. An air-gapped site therefore runs umh-core, and gives up the Console: configuration happens through `config.yaml` on the host.

## Access

### Filesystem Access

**Required**: `/data` directory (persistent storage)
- Configuration files (config.yaml with AUTH_TOKEN)
- Logs (rolling logs for all services)
- Redpanda data (message broker storage)

**Optional**: Customer-defined mounts for file-based inputs
- CSV/JSON/XML data files from network shares
- Log files from other systems
- Production reports from local disks

**Why**: Bridges need to read data files and persist configuration across container restarts.

**Access pattern**: Access depends on mount configuration (e.g., `:ro` for read-only, `:rw` for read-write).

The `/data` directory must be writable by UID 1000 (umhuser). See [Volume Permissions](hardening.md#volume-permissions).

### Network Access

**Required outbound**: HTTPS to `management.umh.app` for configuration sync and status reporting.

See [Network and Connections](./network-configuration.md) for details on proxy settings and TLS inspection.

**External system connections**: Customer-defined bridge connections to PLCs, MES and other external systems.

**Inbound**: No services designed for internet exposure; see [Deployment Model: Edge-Only Architecture](#deployment-model-edge-only-architecture).

### Process Model

All components run as the same Linux user: the main umh-core agent, all bridges implemented as benthos-umh instances, all data flows, the Redpanda broker, and internal services. See [Container Security](#c1-container-security) for the non-root execution model, process isolation, and filesystem access restrictions.

Bridges do not interfere with each other's data processing, as Redpanda isolates message flows by topic. Bridges are not resource-limited together; each bridge can have separate CPU and memory limits configured via s6-softlimit. Data is not shared between bridges, as each benthos instance maintains separate configuration and state.
