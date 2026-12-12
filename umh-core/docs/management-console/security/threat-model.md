# Threat Model

This page names who could attack the Management Console, what each of them could do, and whether we protect against it. Some measures are ours to run and some are yours. The full split is on [Shared Responsibility](shared-responsibility.md) for the Management Console, and on [Shared Responsibility Model](../../production/security/umh-core/deployment-security.md#shared-responsibility-model) for an instance. [Compliance](compliance.md) maps the measures to the standards they follow.

## Actors

Every row of the table in [What happens when an actor misbehaves](#what-happens-when-an-actor-misbehaves) names one of six actors, each defined by what they already have:

| # | Actor | Already has |
| --- | --- | --- |
| 1 | Anyone on the internet | nothing |
| 2 | User of another company | a UMH account, in another company |
| 3 | User of the same company | a role in this company, from viewer to admin |
| 4 | Someone with UMH's access | an employee acting alone, or someone who broke into our cloud |
| 5 | UMH as a whole | the one exclusion: we do not protect against UMH deliberately shipping malicious code through its reviewed release process |
| 6 | Someone in the customer network | access to a network zone, but no role in UMH |

An actor plus a device or credential they control, or a special role they hold, is a variant with its own row, for example "3, with a compromised device", "3, as the Account Owner" or "6, controlling an instance's host". A threat that several actors could carry out is written once, under the actor who needs the least to carry it out.

## What we assume

The Management Console has three network connections: to your browser, to our identity provider, and to your instances. Every row of the table in [What happens when an actor misbehaves](#what-happens-when-an-actor-misbehaves) assumes that the following statements are true:

- Traffic between your browser and the Management Console is encrypted with TLS. After sign-in, the browser holds the session in a cookie that JavaScript cannot read.
- We do not operate the infrastructure of our identity provider, so a security incident there is outside what the Management Console can prevent. With the [single sign-on add-on](../authentication/enterprise-sso.md), your users sign in through your own identity provider instead, and sign-in security then depends on your setup rather than ours. Monitoring your identity provider for suspicious sign-ins is on your side, see [Shared Responsibility](shared-responsibility.md#yours).
- Each instance proves its identity with the `AUTH_TOKEN` it is given at its first container start, see [Access Control and Authentication](../../production/security/umh-core/deployment-security.md#access-control-and-authentication).

## What happens when an actor misbehaves

Each row says what an actor could do and how we protect against it, whether that protection is complete, and what we decided where it is not. The last column, What you do, names what is on your side.

| Actor | What can they do, on purpose or by mistake? | Status | Decision | What you do |
| --- | --- | --- | --- | --- |
| 1 | Read the session cookie through a cross-site scripting bug. The session cookie is HttpOnly, so script in the page cannot read it | Mitigated | | If you suspect someone holds your session, sign in again: that ends the existing session, see [One session per account](../authentication/sessions.md#one-session-per-account) |
| 2 | Read or change another company's users, permission grants, audit logs or instances by naming them in a request. A sign-in belongs to one company at a time, and every request is scoped to the company of the signed-in user | Mitigated | | |
| 3, as the Account Owner | Take over the company. The Account Owner cannot be demoted, so that one account keeps full control when every other admin is locked out. Not every company has one | Not mitigated | Accepted, no fix planned | Register the Account Owner on an address your company owns and monitors, not on an employee's personal account. Use it only when no other admin can act, see [Emergency Access](../users-and-permissions/fallback-access.md) |
| 3, with a compromised device | Do everything the device's user could do. The Management Console cannot tell a compromised device from its real user, so whoever controls the device holds that user's access to your company | Not mitigated | Accepted, no fix planned | Apply your own device management and endpoint security, and sign out when you leave your workstation. See [Shared Responsibility](shared-responsibility.md#yours) for the split |
| 6, controlling an instance's host | Control an instance. It runs on hardware outside our control, so we cannot tell whether it has been compromised. See [Threat Model (Simplified)](../../production/security/umh-core/deployment-security.md#threat-model-simplified) | Not mitigated | Accepted, no fix planned | Harden the host and the network the instance sits in. See [Shared Responsibility Model](../../production/security/umh-core/deployment-security.md#shared-responsibility-model) for the instance's split |
