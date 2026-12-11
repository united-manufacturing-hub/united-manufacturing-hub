# Threat Model: End-to-End Encryption and Authenticity

This page names who could attack the messages between your browser and your instances, what each of them could do, and whether we protect against it. It covers only those messages.

[Threat Model](threat-model.md) covers the Management Console as a whole, and sets out the method and the actors that both pages use. [End-to-End Encryption](end-to-end-encryption.md) explains what the protection is.

## Actors

The rows below name actors by number. The six standard actors, and the convention for variants such as "3, with a compromised device", are defined in [Threat Model](threat-model.md#actors).

## What we assume

- Every connection uses TLS, and TLS ends at our servers. End-to-end encryption exists because of that, not in spite of it.
- Your company has a trust anchor: the top-level permission grant that every other permission grant in your company is issued under. It is created in the browser of whoever registers the company. The trust anchor itself is not secret. What protects you is that each browser and each instance keeps the first one it accepts and refuses a different one later.
- Your passphrase never leaves your device, and no one can reset it, see [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).
- Browsers and instances run the code UMH released. The rows below say what protects that and where it stops.
- You secure your own devices, hosts and networks, see [Shared Responsibility](shared-responsibility.md).

## What happens when an actor misbehaves

| Actor | What can they do, on purpose or by mistake? | Status | Decision | What you do |
| --- | --- | --- | --- | --- |
| 1 | Read or change a message in flight. Content is encrypted at one end and opened only at the other, and the receiving end checks a signature over every message before acting on it | Mitigated | | — |
| 2 | Read or act on your company's messages. A message is accepted only when it verifies under the receiving end's own pinned trust anchor, so one issued under another company's anchor is refused | Mitigated | | — |
| 3 | Send commands beyond their role. Both ends read the role from the signed permission grant rather than from the request, so editing a request grants nothing | Mitigated | | Review roles and location access periodically, and remove people who leave your company |
| 3, as an admin | Issue a permission grant to someone in your company. Admins issue grants, which is how anyone gets access at all | Partially mitigated | Accepted: an admin is trusted to issue within your own company | Give the admin role only to people who should hold it |
| 3, who may edit data flows | Run commands on the instance, because a data flow can run commands. Whoever may edit data flows controls that instance | Not mitigated | Accepted, by design | Treat permission to edit data flows as control of the instance. [Security](../../production/security/README.md) describes how umh-core is deployed and what it can reach |
| 3, with a compromised device | Do everything that user could do. We cannot tell a compromised device from its real user | Not mitigated | Accepted: the device is yours to secure | Apply your own device management and endpoint security |
| 4 | Read the content of your messages. Content is encrypted to keys that never reach us, and the passphrase that unlocks them never leaves your device | Mitigated | | Choose a passphrase you do not use anywhere else, and keep it where you can find it again, see [Passwords and Passphrases](../authentication/passwords-and-passphrases.md) |
| 4 | Forge a command or a status report in someone else's name. Each end checks the signature and the signed permission grant against the trust anchor it pinned, and takes the sender from inside the encrypted message rather than from the outer envelope | Mitigated | | — |
| 4 | Read login tokens, private keys or passphrases out of our database, logs, queues or backups. None of them are stored there, and none reach our analytics or error reporting | Mitigated | | — |
| 4 | See which user is talking to which instance, when, how much, and which kind of message it is | Not mitigated | Accepted: our servers route on those fields, so they cannot be encrypted | — |
| 4 | Hold messages back, delay them or drop them | Not mitigated | Accepted: our servers are on the delivery path, and encryption does not change that | — |
| 4 | Serve browser code that captures your key while it is unlocked. The Console's frontend comes from our servers, so it runs in your browser with your key already in memory. No cryptography inside a web page prevents this, and it bounds every other row on this page | Partially mitigated | Accepted: changes reach production through the change management and access controls of our ISO 27001:2022 certified information security management system, which reduce this and cannot remove it | Read [Compliance](compliance.md) for those controls. Our certificate and Statement of Applicability are on trust.umh.app, on request |
| 4 | Use such code to act beyond what the signed-in user may do, or to change what an instance accepts. Code in a browser acts as that user, within their own permission grant, and only while they are signed in. An instance keeps the trust anchor it pinned, so a grant issued under a different one is refused | Mitigated | | Give the admin role only to people who should hold it |
| 6 | Read or change a message from inside your own network, including at an inspecting proxy. The message is encrypted end to end, so a device in the middle sees only the encrypted form | Mitigated | | — |
| 6, controlling an instance's host | Act as that instance. Whoever has root on the machine running umh-core holds that instance's keys | Not mitigated | Accepted: the host is yours to secure | Harden the host and the network the instance sits in, see [Security](../../production/security/README.md) |
