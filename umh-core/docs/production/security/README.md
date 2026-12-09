# Security

UMH is two systems, and the security documentation splits the same way they do: by who operates the thing.

| System | Who operates it | Where its security is documented |
| --- | --- | --- |
| Management Console | UMH | [Management Console security](../../management-console/security/README.md) |
| umh-core | You, on your own hardware and network | [umh-core security](umh-core/deployment-security.md) |

That split decides which page answers a question. "Who can sign in, and what may they do" is the Management Console's, because UMH runs the thing that decides it. "What the container may reach, and which user it runs as" is umh-core's, because you run it.

Each side states what it protects, what it leaves to the other side, and what neither covers. [Shared Responsibility](../../management-console/security/shared-responsibility.md) holds the full split.

For the algorithms both sides require, see [Cryptography](../../reference/cryptography.md).
