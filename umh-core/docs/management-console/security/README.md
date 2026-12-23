# Management Console Security

Access to the Management Console is decided in two layers: identity and company access first, then permissions within that company. [Authentication](../authentication/README.md) and [Users and Permissions](../users-and-permissions/README.md) cover how you set both up, and [Enterprise Single Sign-On](../authentication/enterprise-sso.md) covers signing in through your own identity provider. This section covers the design behind them, for readers who have to sign off on it.

| Page | Answers |
| --- | --- |
| [End-to-End Encryption and Authenticity](end-to-end-encryption.md) | What our servers can see, how messages are protected, and which attacks remain possible |
| [Management Console Threat Model](threat-model.md) | Who this is designed to keep out, what it accepts as a risk, and what it does not cover |
| [Management Console Shared Responsibility](shared-responsibility.md) | Which parts of security are ours and which are yours |
| [Compliance](compliance.md) | How the controls map to OWASP, NIST and IEC 62443, including where they fall short |

Security on the instance itself is separate, because the instance runs on your hardware and inside your network. See [umh-core Security Controls](../../production/security/umh-core/security-controls.md).
