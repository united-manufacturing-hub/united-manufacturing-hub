# End-to-End Encryption

Messages between your browser and your instances are sealed so that only their recipient can open them. UMH's servers carry them and cannot read them.

Your process data is not involved. Tags, historian rows and Grafana dashboards stay in your own infrastructure and never reach UMH at all, so there is nothing of yours there to seal.

| Situation | What is promised |
| --- | --- |
| Someone on the internet, or from another company | Cannot read, change or act |
| An employee of your company | Only what their role allows, and out within about a minute |
| An admin of one of your sites | Cannot act at your other sites |
| A former admin who kept their key | Their signatures stop taking effect |
| Someone who reads UMH's stored data | No message content, no keys or tokens |
| Someone who breaks into UMH's servers | No message content, no forged messages |

## The words

- **Sealed messages**: each message is signed and sealed so only its recipient can open it.
- **Trust anchor**: your company's root certificate. A browser or an instance accepts it as the top of every certificate chain.
- **Pin**: to keep the first trust anchor that opens and refuse a different one later.

## If someone on the internet, or from another company, tries to get in

They cannot read or change your company's messages, and they cannot act in your company.

TLS protects every connection. UMH's servers accept a message only from the signed-in user it names. umh-core checks a sender's user certificate against its own trust anchor before it runs a command.

## If an employee of your company misuses their access

A user below admin can send only the commands their role allows at their own sites, and loses access within about a minute of being removed.

umh-core reads the role only from user certificates signed under the Account Owner key. It fetches the user certificate of an active user again every 45 seconds, and drops the user when UMH's servers answer that the user has none. Removal happens at UMH's sign-in.

A user who may edit data flows controls the instance fully, because a data flow can run commands. Removal in your own login system, such as Microsoft Entra, is outside this promise.

## If an admin of one of your sites tries to act at your other sites

An admin whose role covers only some sites cannot act or give out rights at your other sites, even on purpose.

The browser and umh-core read site rights only from signature-verified user certificates.

## If a former admin of your company kept their key

Their signatures stop taking effect once they are removed.

## If someone takes over your company's own computers or network

Whoever controls a signed-in device holds that user's access, and whoever controls the machine an instance runs on holds that instance. UMH cannot tell a compromised device from its real user. Securing your own machines and network is yours; see [Shared Responsibility](shared-responsibility.md).

## If someone can read UMH's stored data

They cannot read your message content. Neither they nor UMH's analytics and error tools receive login tokens, private keys, protected copies of the trust anchor, passphrases or computed passwords.

This covers UMH's database, logs, queues and backups.

UMH's servers do see who talks to whom, when, how much, and which kind of command. That is not protected, and there is no padding, so message sizes and timing are visible.

## If someone breaks into UMH's servers

They cannot read your message content, and they cannot make a browser or instance accept a command or status report in someone else's name.

umh-core opens a message, verifies the sender's signature, and checks the sender's user certificate against its pinned trust anchor before umh-core sees the message. The sender is taken from the verified certificate inside the seal, never from the outer envelope.

Availability is not promised: a server that holds messages back stops work from reaching your instances.

These promises hold while browsers and instances run the code UMH released.

## The passphrase

The key that opens your messages is unlocked by your passphrase, which never leaves your device, so UMH cannot unlock it and no one can reset it. See [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).

## Your own infrastructure

This page covers the messages between the Management Console and your instances. Securing the machines, networks and databases you run is yours, and [umh-core security](../../production/security/umh-core/deployment-security.md) covers it.

For the algorithms these messages use, see [Cryptography](../../reference/cryptography.md).
