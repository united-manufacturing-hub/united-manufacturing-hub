# Security

UMH is two systems, the Management Console and umh-core, and each has its own security documentation.

| System | Who operates it | Where its security is documented |
| --- | --- | --- |
| Management Console | UMH | [Management Console Security](../../management-console/security/README.md) |
| umh-core | You, on your own hardware and network | [umh-core Security](umh-core/deployment-security.md) |

Questions about accounts and permissions are answered on the Management Console's pages, because UMH operates it. Questions about the container, such as what it may reach and which user it runs as, are answered on umh-core's pages, because you operate it.

Each system's pages state what it protects and what it leaves to the other. The split between UMH and you is on [Shared Responsibility](../../management-console/security/shared-responsibility.md) for the Management Console, and on [Shared Responsibility Model](umh-core/deployment-security.md#shared-responsibility-model) for umh-core.

For the algorithms both systems require, see [Cryptography](../../reference/cryptography.md).
