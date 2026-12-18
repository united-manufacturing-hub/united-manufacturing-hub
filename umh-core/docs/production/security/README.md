# Security and Compliance

UMH is two systems, the Management Console and umh-core, and each has its own security documentation.

| System | Who operates it | Where its security is documented |
| --- | --- | --- |
| Management Console | UMH | [Management Console Security](../../management-console/security/README.md) |
| umh-core | You, on your own hardware and network | [umh-core Security Controls](umh-core/security-controls.md) |

Questions about accounts and permissions are answered in [Accounts and Access](../../management-console/README.md), because UMH operates it. Questions about the container, such as what it may reach and which user it runs as, are answered on umh-core's pages, because you operate it.

Each system's pages state what it protects and what it leaves to the other. The split between UMH and you is on [Management Console Shared Responsibility](../../management-console/security/shared-responsibility.md) for the Management Console, and on [umh-core Shared Responsibility](umh-core/shared-responsibility.md) for umh-core.

For the algorithms both systems require, see [Cryptography](../../reference/cryptography.md).
