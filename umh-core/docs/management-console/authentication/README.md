# Authentication

Access to the Management Console works in two layers:

- **Identity and company access.** Who you are, and whose instances you are allowed to reach. This page covers that layer.
- **Permissions.** What you may do once you are inside a company. See [Users and Permissions](../users-and-permissions/README.md).

## How you sign in

The method your account uses decides how you sign in. Sign-ins with an email code, a social login, or an Enterprise username and password go through our identity provider. Community accounts created with a password use an older password login instead, see [Username and Password](username-and-password.md). The identity provider also lets us tailor access per company: each company can be linked to its own organization with a default connection, and Enterprise customers can connect their own identity provider through [single sign-on](enterprise-sso.md).

| Method | Who it applies to |
| --- | --- |
| An email code | The default for all Community users |
| Community username and password | Accounts that were set up with a password in the past |
| Enterprise username and password | The default for Enterprise accounts without the SSO add-on |
| Single sign-on through your company's own identity provider | Enterprise, as an add-on that is paid for separately |

The sign-in screen also offers **Continue with Google** and **Continue with LinkedIn**, which sign you in with the address held by that provider.

Your browser signs in on `auth.management.umh.app`. Sign-in with Google, LinkedIn or single sign-on also sends it to that provider. The sign-in pages also contact other hosts for analytics and images. Sign-in still works if your firewall blocks those hosts. [Hosts to allowlist](../../production/security/umh-core/network-configuration.md#hosts-to-allowlist) lists the hosts your firewall must let through.

As an Enterprise Plan customer, your account executive will help you get started with the SSO package. By default, your account's login method will be username and password. Our [Enterprise Single-Sign On](enterprise-sso.md) page explains this in detail. 

Depending on your account, the Management Console can ask you for two different secrets: a password and a passphrase. They do different jobs, and only the password can be reset. See [Passwords and Passphrases](passwords-and-passphrases.md).

## Which company you sign in to

Companies are separated at sign-in, and one email address can belong to more than one company.

A company can be linked to its own organization with our identity provider. Where that link exists, the organization holds the company's connections, and sign-ins through them belong to that company. A company that is not linked yet, which happens for a while after an upgrade from Community, is not separated this way.

An organization accepts sign-ins through one or more **connections**. A connection is an identity source: your corporate SAML or OIDC provider, a social login, or an email code.

On an Enterprise plan you pick a **default connection** for your team, and invitations go through it too. Point it at your own identity provider, and your usual single sign-on, multi-factor and offboarding rules apply to the sign-ins that go through it. Pointing a default connection at your own identity provider is the single sign-on add-on, which is paid for on top of the Enterprise plan. Contact your account executive to enable it.
