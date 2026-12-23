# Enterprise Single Sign-On

{% hint style="warning" %}
Enterprise Single Sign-On is a paid add-on to the Enterprise plan. Contact your account executive to add it.
{% endhint %}

## Who this applies to

Companies on the Enterprise plan that want their users to sign in to the Management Console with their own identity provider (IdP).

## Connecting your identity provider

The UMH team sets up the connection together with your IT team and tests it with you before you switch over.

## Supported Methods

| Method | Type |
| --- | --- |
| SAML 2.0 | Custom |
| OpenID Connect (OIDC) | Custom |
| Okta | Native |
| Google Workspace | Native |
| Microsoft Azure AD (Microsoft Entra ID) | Native |
| ADFS | Native |
| LDAP / Active Directory | Native |
| Ping Federate | Native |

## Multi-factor authentication

When you federate access through your own identity provider, you set up multi-factor authentication (MFA) there. The Management Console does not ask for a second factor of its own.

MFA should not be confused with passphrases, which serve a distinct purpose: unlocking your access to your instances. For how sign-in and the passphrase work together, see [Sign-in and the passphrase](passwords-and-passphrases.md#sign-in-and-the-passphrase).