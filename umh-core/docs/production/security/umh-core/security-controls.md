# umh-core Security Controls

umh-core protects external systems from compromise caused by vulnerabilities in the software. A malicious operator, a misconfiguration and a compromised host are outside that protection, see [Residual Risks](#residual-risks). This page lists the controls the software enforces, the residual risks they leave, the deployment model, and what umh-core accesses and why. It is written for the IT and security staff who assess a umh-core deployment. For which parts of securing a deployment are UMH's and which are yours, see [umh-core Shared Responsibility](shared-responsibility.md). For who could attack through the Management Console, and what they could do, see the [Management Console Threat Model](../../../management-console/security/threat-model.md). The steps on the Docker host are in [Harden the Deployment](hardening.md).

A control's identifier starts with C, a residual risk's with R. An item keeps its identifier, a new item gets a new one, and a withdrawn item stays on the page, marked withdrawn, so an identifier cited in an assessment keeps its meaning.

## Controls

umh-core's security controls span container security, logging and audit, access control, network security, cryptography, supply chain integrity, and industrial protocol handling. Each control is mapped to applicable industry standards (NIST, IEC 62443, OWASP).

### C1 Container Security

**Applicable Standards**: OWASP Docker Security Cheat Sheet requirement 2 (non-root user), NIST SP 800-190 (least privilege principle for containers), IEC 62443-4-2 CR 2.1 (authorization enforcement and least privilege at Security Level 2)

**Implementation**: All umh-core processes run as non-root user umhuser with UID 1000, preventing privilege escalation attacks. The container's processes run in their own process namespace, isolated from the host, with limited filesystem access restricted to explicitly mounted paths only. The minimal Alpine Linux base image reduces the attack surface by excluding unnecessary system utilities and libraries.

**Deployment Considerations**: All processes in the container run as the same Linux user, see [R7 One Linux user for all processes](#r7-one-linux-user-for-all-processes).

The container boundary remains enforced despite shared user access. Bridges reach the host filesystem only through explicitly mounted paths and see only the container's own processes. Network isolation applies by default, and host networking mode turns it off.

The container's processes stay non-root even if a bridge is compromised. The container runs unprivileged with Docker's default Linux capabilities and needs some of them to start. In Kubernetes, it fits the baseline Pod Security Standard. The restricted standard requires dropping every capability, which stops the container at start. With a read-only root filesystem, give the container writable `/run` and `/tmp` that allow running programs, such as `--tmpfs /run:exec --tmpfs /tmp:exec` in Docker or an `emptyDir` volume at each in Kubernetes.

### C2 Logging and Audit Trail

**Applicable Standards**: NIST SP 800-53 AU-2 and AU-3 (comprehensive audit logging with timestamps, event types, and outcomes), NIST SP 800-92 (log generation, storage, and protection), IEC 62443-4-2 CR 2.8 (auditable events for security-relevant actions)

**Implementation**: All services write structured logs to `/data/logs/` with S6 supervision, with a date and time on every line, such as `2026-12-14 10:15:55.365653137`, see [Files and Logs in the Container](../../../reference/container-layout.md#logs). FSM state transitions are tracked for all components, with rolling log rotation to manage storage. Logs capture configuration changes, component lifecycle events, and connection status for all industrial protocols and data flows.

**Deployment Considerations**: Logging tracks system events and component states and leaves out individual user actions performed through the Management Console interface. Every process in the container can modify the logs, see [R8 Logs writable by every process](#r8-logs-writable-by-every-process).

### C3 Access Control and Authentication

**Applicable Standards**: NIST SP 800-53 AC-6 (least privilege access control), IEC 62443-4-2 CR 1.2 (software process and device identification and authentication), NIST SP 800-171 IA-2 (identification and authentication of organizational users)

**Implementation**: Each umh-core instance authenticates to the Management Console with its `AUTH_TOKEN`. The token is generated in your browser when you add the instance in the Management Console, from 32 bytes of cryptographically secure randomness, in place of a default value. It is the instance's credential: anyone who holds it can log in to the Management Console as that instance. Users sign in only to the Management Console, see [Management Console Security](../../../management-console/security/README.md). TLS protects the connection to `management.umh.app`, see [C5 Cryptography and TLS](#c5-cryptography-and-tls).

**Deployment Considerations**: The `AUTH_TOKEN` is one secret for the whole instance, and every process in the container can read it, see [R3 Shared AUTH_TOKEN inside the container](#r3-shared-auth_token-inside-the-container).

### C4 Network Security

**Applicable Standards**: NIST SP 800-82 (defense in depth for OT/ICS environments and network segmentation), IEC 62443-3-3 SR 5.1 (zone and conduit architecture for edge gateway deployment), IEC 62443-4-2 CR 5.1 (network segmentation support)

**Implementation**: umh-core runs at the edge only. See [Deployment Model: Edge-Only Architecture](#deployment-model-edge-only-architecture) for the network architecture. By default, network isolation is enforced through separate network namespaces. A data flow can have an HTTP server input that listens inside the container and accepts any client that reaches it. With a Docker bridge network, the default, other machines reach the input only through a port that the container publishes when it starts, and deploying a data flow leaves the published ports as they are. Every container on the same Docker network, such as the other services of a Docker Compose stack, can reach the input directly. With host networking, or in Kubernetes, the input is reachable at the host's or the pod's address as soon as the data flow runs. A host firewall or a NetworkPolicy can limit who reaches it. The steps are in [Exposed HTTP Inputs](hardening.md#exposed-http-inputs). The other ports umh-core listens on are reachable in the same way, and [Network Access](#network-access) lists them.

**Deployment Considerations**: The connection to the Management Console is optional, so umh-core also runs at an air-gapped site, see [Deployment Model: Edge-Only Architecture](#deployment-model-edge-only-architecture). For defense in depth, you configure network segmentation and firewall rules, see [Network Placement](hardening.md#network-placement).

### C5 Cryptography and TLS

**Applicable Standards**: NIST SP 800-52 (TLS 1.2+ configuration with modern cipher suites), NIST SP 800-53 SC-8 (transmission confidentiality and integrity), IEC 62443-4-2 CR 4.3 (use of cryptography conforming to applicable standards and regulations)

**Implementation**: Connections to `management.umh.app` use TLS. TLS 1.3 is used where both ends support it, and TLS 1.2 is the floor: a corporate proxy or inspecting firewall terminates the connection and opens its own, and that segment can be limited to TLS 1.2. For the algorithms UMH approves, see [Cryptography](../../../reference/cryptography.md).

**Deployment Considerations**: From v0.44.44, certificate validation and the TLS 1.2 floor apply in every configuration. On earlier versions, `ALLOW_INSECURE_TLS` could turn validation off, see [ALLOW_INSECURE_TLS](network-configuration.md#allow_insecure_tls). Behind a firewall that inspects TLS, exclude `management.umh.app` from the inspection or add your corporate CA to the container, see [Corporate CA](hardening.md#corporate-ca).

### C6 Supply Chain Security

**Applicable Standards**: OWASP Docker Security Cheat Sheet requirement 0 (regular image updates and vulnerability scanning), NIST SP 800-161 (SBOM generation, vulnerability management, and supply chain risk controls), IEC 62443-4-1 SR-5 (product defect management and security vulnerability tracking)

**Implementation**: All container images undergo automated vulnerability scanning with Aikido. SBOM and OSS License Compliance is tracked through FOSSA. The compliance dashboard at trust.umh.app tracks standards alignment (such as ISO27001 or NIST) through Vanta.

**Deployment Considerations**: Supply chain security depends on timely updates from upstream dependencies and proper image verification during deployment.

### C7 Industrial Protocol Security

**Applicable Standards**: OWASP OT Top 10 number 9 (legacy protocol security limitations and risks), IEC 62443-3-3 SR 5.1 (network segmentation for operational technology protocols), IEC 62443-4-2 CR 3.1 (communication integrity requirements)

**Implementation**: umh-core supports industrial protocols including OPC UA (with certificate-based security), MQTT (with TLS support), Modbus TCP, and S7 communication. Connections are managed through protocol-specific bridges with configurable security parameters where the underlying protocol provides security features.

**Deployment Considerations**: Modbus TCP and S7 protocols lack native encryption capabilities due to inherent protocol design limitations. Compensating controls include network segmentation to isolate OT zones from IT and internet networks, physical security requirements for deployment locations, and firewall rules to restrict protocol access by IP address. You implement these compensating controls as part of your IEC 62443-3-3 zone architecture, see [Network Placement](hardening.md#network-placement).

## Residual Risks

The controls above leave the following risks. Where a step on your side reduces a risk, the risk links to it.

### R1 Malicious operator or misconfiguration

An operator with access to the Management Console UI or direct filesystem access to `config.yaml` can deploy bridge configurations that connect to external systems, exfiltrate the AUTH_TOKEN via outbound network requests, or read sensitive data from mounted volumes. Accidental misconfiguration poses similar risks: operators copying configuration snippets from the internet (blog posts, forums, examples) may inadvertently expose ports, enable insecure settings, or introduce vulnerable patterns.

### R2 Compromised runtime, host, or control plane

Whoever compromises the underlying container runtime, host operating system or Kubernetes control plane also gains control of umh-core.

### R3 Shared AUTH_TOKEN inside the container

The AUTH_TOKEN is passed as an environment variable at the first container start and stored in `/data/config.yaml`. Both are readable by every process in the container, including any code that a bridge or data flow configuration runs, so a bridge or data flow configuration can send the token out of the container. See [The AUTH_TOKEN](hardening.md#the-auth_token) and [Token Rotation](hardening.md#token-rotation).

### R4 No role check in the Management Console for instance actions

`AUTH_TOKEN` authorizes the umh-core instance to communicate with the Management Console. The Management Console does not check a user's role before it passes the user's action on to the instance, see [Where these roles apply](../../../management-console/users-and-permissions/README.md#where-these-roles-apply). When [end-to-end encryption](../../../management-console/security/end-to-end-encryption.md) is on for your company, the instance checks the role itself before it acts on an encrypted command. Without it, do not rely on a user's role to limit what they can do on an instance.

### R5 Not for safety-instrumented systems

{% hint style="danger" %}
umh-core is not SIL-rated and must not be used in safety-instrumented systems. Refer to IEC 61508/61511 for safety requirements.
{% endhint %}

### R6 PLC overload

Aggressive polling can overwhelm PLCs and cause CPU overload or crashes. See [PLC Polling](hardening.md#plc-polling) for how to choose polling rates.

### R7 One Linux user for all processes

Every process in the container runs as the same user, umhuser, UID 1000. Each process can read `/data/config.yaml`, which holds the AUTH_TOKEN, access the same mounted directories, and read the other processes' environment variables and configuration files. Separate users per process would need CAP_SETUID and CAP_SETGID, which only root has. umh-core runs as non-root so that a compromised bridge holds only the privileges of umhuser, see [C1 Container Security](#c1-container-security). Mount only what bridges need, see [Mounts](hardening.md#mounts).

### R8 Logs writable by every process

Every process in the container can read and modify the logs in `/data/logs/`, so the logs on the instance are open to tampering. See [Log Forwarding](hardening.md#log-forwarding).

### R9 Unlimited CPU and memory per bridge

The bridges and data flows of an instance share the container's CPU and memory, and each of them can use all of it, so one busy bridge can slow down the others. By default, umh-core starts a new bridge only while the instance's CPU, memory and disk are healthy and the instance is below its bridge limit, see [Bridges Do Not Start](../../../usage/data-flows/bridges-do-not-start.md).

## Deployment Model: Edge-Only Architecture

umh-core is built for deployment at the edge, on-premises at customer sites, at the boundary between the OT and IT networks, with a firewall on each side. [Network Placement](hardening.md#network-placement) gives the steps. Its connection to the Management Console is outbound only: the Management Console queues configuration changes, and instances pull them on their own schedule. [Network Access](#network-access) lists the connections to allow and the ports umh-core listens on. The Management Console is optional: an air-gapped site runs umh-core on its own and configures it through `config.yaml` on the host. To install it there, copy the image to the host with `docker save` and `docker load`, then run the command in [Set Up with Docker](../../deployment/docker/setup.md) and leave out `AUTH_TOKEN` and `API_URL`.

## What umh-core Accesses and Why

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

**Outbound**:

- HTTPS to `management.umh.app`, while the instance is managed from the Management Console
- The connections each bridge makes to the external systems it is configured for

For the hosts to allowlist, proxies and TLS inspection, see [Network and Connections](network-configuration.md).

**Inbound**: No service is designed for connections from the internet. Inside the container, umh-core listens on the [metrics](../../../usage/instances/agent/metrics.md) endpoint on port 8080, the broker's ports, a port of each benthos-umh process for its health and metrics, the HTTP server inputs of data flows, and, if you turn it on, the [Topic Browser GraphQL API](../../../reference/http-api/topic-browser-graphql.md) on port 8090. Each of these ports accepts any client that reaches it. Who can reach them depends on the container's network, as [C4 Network Security](#c4-network-security) describes. See [Exposed HTTP Inputs](hardening.md#exposed-http-inputs) and [Redpanda Ports](hardening.md#redpanda-ports).

### Process Model

Every component runs as the same Linux user, see [R7 One Linux user for all processes](#r7-one-linux-user-for-all-processes). The components are the agent, each bridge and data flow as its own benthos-umh process with its own configuration, the Redpanda broker, and helper processes, such as the one that feeds the Topic Browser. They share that one broker: every bridge writes to the same topic, `umh.messages`, and any process that reaches the broker can read and write all of it. They also share the container's CPU and memory, see [R9 Unlimited CPU and memory per bridge](#r9-unlimited-cpu-and-memory-per-bridge).
