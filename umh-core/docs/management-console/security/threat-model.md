# Threat Model

This page names who could attack the Management Console, what each of them could do, and whether we protect against it. We follow [RFC 3552](https://www.rfc-editor.org/rfc/rfc3552) for this: name every attack, then say whether we protect against it and why. Some measures are ours to run and some are yours. The full split is on [Shared Responsibility](shared-responsibility.md) for the Management Console, and on [Shared Responsibility Model](../../production/security/umh-core/deployment-security.md#shared-responsibility-model) for an instance. [Compliance](compliance.md) maps the measures to the standards they follow.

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

An actor plus a device or credential they control, or a special role they hold, is a variant with its own row, for example "3, with a compromised device", "1, with a taken-over account" or "3, as the Account Owner". A threat that several actors could carry out is written once, under the actor who needs the least to carry it out.

## What we assume

The Management Console has three network connections: to your browser, to our identity provider, and to your instances. Every row of the table in [What happens when an actor misbehaves](#what-happens-when-an-actor-misbehaves) assumes that the following statements are true:

- Traffic between your browser and the Management Console is encrypted with TLS. After sign-in, the browser holds the session in a cookie that JavaScript cannot read.
- Sign-in uses OAuth 2.0 through our identity provider. The identity provider stores your credentials and runs multi-factor challenges. We do not operate its infrastructure, so a security incident there is outside what the Management Console can prevent. It does not by itself grant access to your instances, because signing in also asks for your passphrase where your account has one, see [Why every sign-in asks for the passphrase](../authentication/passwords-and-passphrases.md#why-every-sign-in-asks-for-the-passphrase). With the [single sign-on add-on](../authentication/enterprise-sso.md), your users sign in through your own identity provider instead, and sign-in security then depends on your setup rather than ours. Monitoring your identity provider for suspicious sign-ins is on your side, see [Shared Responsibility](shared-responsibility.md#yours).
- Each instance proves its identity with the `AUTH_TOKEN` it is given at its first container start, see [Access Control and Authentication](../../production/security/umh-core/deployment-security.md#access-control-and-authentication).

## What happens when an actor misbehaves

Each row says what an actor could do and how we protect against it, whether that protection is complete, and what we decided where it is not. The last column, What you do, names what is on your side.

| Actor | What can they do, on purpose or by mistake? | Status | Decision | What you do |
| --- | --- | --- | --- | --- |
| 1 | Guess or replay your credentials, by credential stuffing, phishing or brute force. Sign-in runs through our identity provider, which rate-limits attempts and checks them for anomalies | Mitigated | | Use a unique, strong password. With the [single sign-on](../authentication/enterprise-sso.md) add-on, your own identity provider can require multi-factor and password rotation for every user |
| 1 | Steal a session. JavaScript cannot read the session cookie, so a cross-site scripting bug cannot pass the session to an attacker. All traffic is encrypted with TLS | Mitigated | | If you suspect someone holds your session, sign in again: that ends the existing session, see [One session per account](../authentication/sessions.md#one-session-per-account) |
| 1 | Phish or intercept an invitation. An invitation is issued for one email address, and joining also needs the invite key that the admin sends through another channel, see [Inviting a user](../users-and-permissions/managing-access.md#inviting-a-user). A forwarded invitation email alone is not enough | Mitigated | | Send invite keys through a channel other than the invitation email, see [Shared Responsibility](shared-responsibility.md#yours) |
| 1, with a taken-over account | Do everything that user could do in the Management Console, including on the instances their company connects. Removing the user cuts their access at their next request, because every request is checked against the account. The Management Console does not check the role behind an action sent to an instance, see [Where these roles apply](../users-and-permissions/README.md#where-these-roles-apply) | Partially mitigated | Accepted, no fix planned | Remove the user as soon as you suspect a takeover, see [Removing access](../users-and-permissions/managing-access.md#removing-access). Invite them again once the account is secured. The [audit log](compliance.md#audit) records sign-ins, user removals, and changes to invitations, permission grants and instance registrations. It does not show what the account did on an instance, see [Logging and Audit Trail](../../production/security/umh-core/deployment-security.md#logging-and-audit-trail) |
| 2 | Reach another company's data. A sign-in belongs to one company at a time. A company linked to its own organization with our identity provider can only be joined through that organization, see [Which company you sign in to](../authentication/README.md#which-company-you-sign-in-to) | Mitigated | | |
| 3 | Grant themselves more permissions, by editing a request in the browser. Editing a request grants nothing, because the backend checks every role an admin assigns against what that admin holds at that location, and an admin can only grant permissions where they are already an admin | Mitigated | | Review roles and location access periodically, and remove people who leave your company, see [Shared Responsibility](shared-responsibility.md#yours) |
| 3, as the Account Owner | Take over the company. The Account Owner cannot be demoted, so that one account keeps full control when every other admin is locked out. Not every company has one | Not mitigated | Accepted, no fix planned | Register the Account Owner on an address your company owns and monitors, not on an employee's personal account. Use it only when no other admin can act, see [Emergency Access](../users-and-permissions/fallback-access.md) |
| 3, with a compromised device | Do everything the device's user could do. The Management Console cannot tell a compromised device from its real user, so whoever controls the device holds that user's access to your company | Not mitigated | Accepted, no fix planned | Apply your own device management and endpoint security, and sign out when you leave your workstation. See [Shared Responsibility](shared-responsibility.md#yours) for the split |
| 4 | Reach your instances using UMH's own access. Signing in also asks for your passphrase, where your account has one, and the passphrase unlocks your access to your instances, see [Why every sign-in asks for the passphrase](../authentication/passwords-and-passphrases.md#why-every-sign-in-asks-for-the-passphrase) | Partially mitigated | Accepted, no fix planned | Set a passphrase on every account that reaches an instance |
| 6, controlling an instance's host | Control an instance. It runs on hardware outside our control, so we cannot tell whether it has been compromised. See [Threat Model (Simplified)](../../production/security/umh-core/deployment-security.md#threat-model-simplified) | Not mitigated | Accepted, no fix planned | Harden the host and the network the instance sits in. See [Shared Responsibility Model](../../production/security/umh-core/deployment-security.md#shared-responsibility-model) for the instance's split |
