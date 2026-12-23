# Permission Grants

A permission grant states what a user may do and at which locations, or identifies an instance. The admins of your company issue permission grants in the Management Console, for example by inviting a user. This page is for security teams and applies when [end-to-end encryption](end-to-end-encryption.md) is on for your company.

## Difference from TLS certificates

Permission grants use the same technology as TLS certificates, X.509 ([RFC 5280](https://www.rfc-editor.org/rfc/rfc5280)), for a different purpose.

| | TLS certificate | Permission grant |
| --- | --- | --- |
| Purpose | Proves the identity of a server, a device or a person | States what a user may do, or identifies an instance |
| Issued by | A public or corporate certificate authority (CA) | An admin of your company, in the Management Console |
| Checked by | Browsers, operating systems and other software | Only the Management Console and the instances of your company |
| Replaced | On a schedule, before it expires | When a user's role changes, or when you [replace the `AUTH_TOKEN`](../../production/security/umh-core/hardening.md#token-rotation) of an instance. There is no expiry date for you to track |
| Access removed | Through a revocation list or by letting it expire | By [deleting the user or the instance](../users-and-permissions/managing-access.md#removing-access). Our servers check every request against the account, so a deleted user can no longer sign in or reach an instance through the Management Console, and a deleted instance can no longer communicate with it |

In a security review, permission grants therefore belong with your user accounts and roles. Your corporate CA can confirm who someone is, and an admin decides in the Management Console which role they hold at which location. An instance accepts only permission grants issued under the trust anchor of your company.

The connection to our servers does use TLS. If your firewall inspects it, the instance needs your corporate CA, see [Add Your Corporate CA to the Container](../../production/security/umh-core/add-your-corporate-ca.md).

## Trust anchor

The trust anchor is what every permission grant of your company can be traced back to. It is created in the browser of the person who registers the company, and its private key is used once, to sign that person's own permission grant. After that, each admin signs the permission grants they issue with their own private key. The private key of the trust anchor is stored on our servers, encrypted with a key derived from the passphrase of the person who registered the company, and our servers do not send it out again.

Each browser and each instance checks every signature between a permission grant and the trust anchor it accepted, and refuses a permission grant issued under a different one. It can therefore check who issued a permission grant and what it allows without relying on our servers. [Keys and Secrets](end-to-end-encryption-keys.md#where-private-keys-are-stored) describes how the trust anchor reaches them.

## Terms in X.509

| Term in our documentation | Term in X.509 |
| --- | --- |
| Permission grant | A certificate and its private key. For a user, an extension holds their roles and the locations the roles apply to |
| Trust anchor | A self-signed root, created when your company registers in the Management Console and separate from your corporate CA |
| Permission grant of an admin | An intermediate, which can issue further permission grants |
| Permission grant of any other user, or of an instance | An end entity, which cannot issue permission grants |
