# Shared Responsibility

Securing the account layer is split between UMH and you. The instance has its own split, see [Shared Responsibility Model](../../production/security/umh-core/deployment-security.md#shared-responsibility-model).

## Ours

| Area | What we do |
| --- | --- |
| Authentication | Run the identity-provider integration, issue sessions, store instance credentials so that we cannot read them |
| Authorization | Provide the role system, permission inheritance and location-based access |
| Secure defaults | The password policy we configure with our identity provider, credential storage the console itself cannot decrypt |
| Platform | Security of the Management Console application and its API |
| Audit logging | Record sign-ins and permission changes |
| UMH staff accounts | Identity, authentication and offboarding of the `@umh.app` accounts you invite. UMH staff reach your company only through an invitation you issue |

{% hint style="info" %}
[Compliance](compliance.md#audit) lists what the audit log records and who can read or export it. Retention settings you control, and forwarding into a SIEM, are planned and not built. If you need either, see [Get Help](../../get-help.md).
{% endhint %}

## Yours

| Area | What you do |
| --- | --- |
| The Account Owner | Protect the account that cannot be demoted, see [Emergency Access](../users-and-permissions/fallback-access.md) |
| Instance tokens | Store and transmit each instance's `AUTH_TOKEN` safely |
| Invitations | Send the invite key or the invite link only to the person you invite, see [Inviting a user](../users-and-permissions/managing-access.md#inviting-a-user) |
| Joiners and leavers | Remove people when they leave your organization |
| Access reviews | Check periodically who holds what, and where |
| Your identity provider | Configure and secure the single sign-on you connect, and monitor it for suspicious sign-ins |
| Devices | Secure the computers your users sign in from, with your own device management and endpoint security |
| UMH staff | Decide which UMH people to invite, and remove them when the work is done |

## Both

| Area | How it splits |
| --- | --- |
| Permission design | We provide the role system, you decide who holds which role at which location |
| Incident response | We watch the platform, you watch for misuse of your own credentials |
| Compliance | We provide the controls, you decide whether your use of them satisfies your obligations |
