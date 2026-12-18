# Threat Model: End-to-End Encryption and Authenticity

This threat model covers only the messages between your browser and your instances, for companies where end-to-end encryption is on. [End-to-End Encryption](end-to-end-encryption.md) explains how those messages are protected. The Management Console as a whole has its own [Management Console Threat Model](threat-model.md).

## Actors

The actor numbers, and variants such as "3, with a compromised device", are defined in [Management Console Threat Model](threat-model.md#actors).

## What we assume

- If your passphrase is separate from your password, only your browser sees it. A passphrase [cannot be reset](../authentication/passwords-and-passphrases.md).
- Browsers and instances run the code UMH released. The last row for actor 4 covers a browser that runs different code.
- You secure your own devices, hosts and networks, as [Management Console Shared Responsibility](shared-responsibility.md) describes.

## What happens when an actor misbehaves

The columns are explained in [Management Console Threat Model](threat-model.md#what-happens-when-an-actor-misbehaves).

| Actor | What can they do, on purpose or by mistake? | Status | Decision | What you do |
| --- | --- | --- | --- | --- |
| 1 | Read or change a message in flight. Only the recipient can decrypt it, and it checks the signature before acting on the message | Mitigated | | |
| 2 | Read your company's messages, or send commands to your instances. Messages are encrypted to your users and instances only, and each browser and each instance accepts only messages whose sender has a permission grant under your company's trust anchor | Mitigated | | |
| 3 | Send commands beyond their role by editing a request. The instance reads the role only from the signed part of the permission grant | Mitigated | | Review the roles and locations of your users periodically, and delete the users of people who leave your company |
| 3, after their role was lowered | Keep using their previous permission grant by stopping their browser from applying the new one. They keep only the access they already had, and only while they are still a user of your company | Partially mitigated | Accepted: the user was trusted with this access before, and deleting the user ends it | To take access away immediately, [delete the user](../users-and-permissions/managing-access.md#removing-access) and invite them again with the lower role |
| 3, as an admin | Issue a permission grant to someone who should not have one, or keep a copy of a private key that their browser created for a user or an instance. Both are part of issuing permission grants | Partially mitigated | Accepted: an admin is trusted to issue within your own company | Give the admin role only to people you trust to issue permission grants |
| 3, who may edit data flows | Control the instance, because a data flow can run commands on it | Not mitigated | Accepted, by design | Treat access to editing data flows as control of the instance. [Security](../../production/security/README.md) describes how an instance is deployed and what it can reach |
| 3, with a compromised device | Do everything the device's user could do. We cannot tell a compromised device from its real user | Not mitigated | Accepted: the device is yours to secure | Apply your own device management and endpoint security |
| 4 | Read your messages, or decrypt the private keys needed to read them, with what our database, queues or backups hold. Private keys are stored there only in encrypted form. A passphrase is stored only when it is also the password, and then as a hash. Someone with a copy could try to guess a passphrase, which a long one makes impractical | Mitigated | | Choose a long [passphrase](../authentication/passwords-and-passphrases.md) you do not use anywhere else |
| 4, when your password is also your passphrase | Decrypt your private key. Older Community accounts created with a password use it for both, and our servers receive that password when you sign in | Partially mitigated | Accepted for these older accounts: our servers store only a hash of the password, and new accounts have a separate passphrase | Use a [passphrase](../authentication/passwords-and-passphrases.md) that is separate from your password and that you have never used as one. If your account uses one password for both, see [Get Help](../../get-help.md) |
| 4 | See which user is talking to which instance, when and how much, and the message type | Not mitigated | Accepted: our servers need the sender, the instance and the message type to deliver a message, and we do not hide its size or timing | |
| 4 | Hold back, delay or drop messages | Not mitigated | Accepted: every message passes through our servers | |
| 4, together with a deleted user | Send commands with the permission grant of the deleted user. Our servers enforce the deletion, and the instance does not check it | Partially mitigated | Accepted: it takes both control of our servers and the private key of the deleted user | |
| 4 | Serve browser code that captures your private key while it is decrypted. The Management Console's code comes from our servers, so encryption inside the browser cannot prevent this. With that key, someone can read the messages sent to you, including earlier ones they recorded, and send commands as you, even where another row says Mitigated | Partially mitigated | Accepted: our change management and access controls reduce this risk but cannot remove it | Request our ISO 27001:2022 certificate and Statement of Applicability in the [Trust Center](https://trust.umh.app/) |
| 6 | Read or change a message from inside your own network, for example at a proxy that inspects TLS. The proxy sees the encrypted content, the same unencrypted fields as our servers, and the credentials of the instance: a hash derived from the `AUTH_TOKEN` at login, and a session token afterwards. These credentials do not decrypt messages. Changing the encrypted content makes the message fail to decrypt | Mitigated | | Exclude `management.umh.app` from [TLS inspection](../../production/security/umh-core/network-configuration.md#if-your-firewall-inspects-tls) where your firewall policy allows it |
| 6, controlling an instance's host | Act as that instance. Whoever has root access to the machine the instance runs on holds that instance's private key | Not mitigated | Accepted: the host is yours to secure | Harden the host and the network the instance sits in. See [Security](../../production/security/README.md) |
