# umh-core Shared Responsibility

This page says which parts of securing a umh-core deployment are UMH's and which are yours. It is for whoever runs the instance, and for the IT staff who run its host and network. umh-core's security splits at the container boundary: UMH secures the software inside the image, and you secure everything it runs on and everything it connects to. For what the software enforces and the residual risks it leaves, see [umh-core Security Controls](security-controls.md). For the steps on your side, see [Harden the Deployment](hardening.md). The split for the Management Console, which UMH operates, is on [Management Console Shared Responsibility](../../../management-console/security/shared-responsibility.md).

## Ours

| Area | What UMH does |
|---|---|
| **Software supply chain** | Container images, SBOM, vulnerability scanning. The tools and the standards mapping are on [C6 Supply Chain Security](security-controls.md#c6-supply-chain-security). |
| **Secure defaults** | Non-root execution, TLS enabled by default, a random `AUTH_TOKEN` per instance in place of a default password. |
| **Clear documentation** | Of protocol limitations and security considerations. |
| **Regular security updates** | Via our Docker registry and documented release process. |

## Yours

| Area | What this covers |
|---|---|
| **Infrastructure and runtime** | Docker/Kubernetes configuration, host OS security, network architecture |
| **Secrets lifecycle** | AUTH_TOKEN storage, rotation, access controls. See [The AUTH_TOKEN](hardening.md#the-auth_token) |
| **Volume permissions** | Making `/data` writable for the user the container runs as. See [Volume Permissions](hardening.md#volume-permissions) |
| **Monitoring** | Log aggregation, security monitoring, SIEM integration if required, intrusion detection and forensics. See [Log Forwarding](hardening.md#log-forwarding) |
| **Deployment security** | Capabilities, AppArmor/SELinux, resource limits, network policies |
| **Network segmentation and zone placement** | Deploy at Purdue Level 3 per IEC 62443-3-3 zone architecture, firewall rules for OT/IT boundaries. See [Network Placement](hardening.md#network-placement) |
| **PLC polling rate configuration** | Configure polling intervals per device specifications to prevent overload. See [PLC Polling](hardening.md#plc-polling) |
| **Physical security** | Secure deployment locations and restrict physical access per IEC 62443-3-3 SR 5.1 |
| **OT safety systems** | Keeping umh-core out of safety-instrumented systems. See [R5 Not for safety-instrumented systems](security-controls.md#r5-not-for-safety-instrumented-systems) |
| **Backup and disaster recovery** | Configuration backups, persistent volume snapshots, tested restore procedures per business continuity requirements |
| **High availability** | Use storage accessible from multiple nodes. See [High Availability](../../high-availability.md) |
| **TLS inspection** | Excluding `management.umh.app` from TLS inspection, or adding your corporate CA to the container. See [Corporate CA](hardening.md#corporate-ca) |

## Both

| Area | UMH | You |
|---|---|---|
| **Incident response** | UMH ships fixes and security updates for the software. | You watch your network and rotate credentials. |
| **Compliance** | UMH maps each control to the standards it applies to, on the [umh-core Security Controls](security-controls.md) page. | You decide whether your deployment satisfies your obligations. |

## Enterprise

The following security capabilities and documentation require an enterprise license:

- Security testing reports and penetration test results
- Software Bill of Materials (SBOM) access and vulnerability disclosure timelines
- Incident response playbooks and operational runbooks
- End-of-life policy, extended support, and long-term security update commitments
- Service Level Agreements (SLAs) for security patch response times
- Compliance attestations and audit support documentation

An enterprise license adds compliance documentation and SLA-backed support to the same software.

For enterprise licensing information, see [Commercial and account requests](../../../get-help.md#commercial-and-account-requests) on Get Help.

## References

For detailed OWASP/CIS compliance guidance, see:

- [OWASP Docker Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Docker_Security_Cheat_Sheet.html)
- [CIS Docker Benchmark](https://www.cisecurity.org/benchmark/docker)
- [Kubernetes Security Best Practices](https://kubernetes.io/docs/concepts/security/)
