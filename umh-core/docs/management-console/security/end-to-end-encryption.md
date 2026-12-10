# End-to-End Encryption

Messages between your browser and your instances are encrypted so that only the two ends can read them. UMH's servers pass them along and cannot read them, because the keys that would open them never reach UMH.

Your process data is not involved. Tags, historian rows and Grafana dashboards stay in your own infrastructure and never reach UMH at all.

## What TLS does, and what it does not

Every connection to UMH uses TLS, the encryption behind HTTPS. It protects a message while it travels, so nobody on the network between you and us can read it.

TLS ends where the connection ends. Your traffic reaches our servers and is decrypted there, because a server has to read a request to answer it. Anything protected only by TLS can be read at the servers it arrives at, including ours.

End-to-end encryption is a second lock. It is closed at one end, in your browser or on your instance, and opened only at the other. Our servers handle the message while it is still locked. The two layers do different jobs: TLS protects a message while it moves, end-to-end encryption protects it at the stops along the way.

For the algorithms both layers use, see [Cryptography](../../reference/cryptography.md). For the connections an instance makes, and what a corporate proxy that inspects TLS changes, see [Network and Connections](../../production/security/umh-core/network-configuration.md).

## What UMH's servers see

Our servers see which user is talking to which instance, when, and how much. They need that to deliver anything at all: a message is routed on who sent it, which instance it is for, and what kind of message it is, so those fields travel in the clear. Sizes and timing are visible for the same reason, and nothing is padded to disguise them.

| What our servers see | What they do not see |
| --- | --- |
| Which user is talking to which instance | The content of any message |
| When a message was sent, and how large it was | The commands you send, or the answers that come back |
| Which kind of message it is | The keys that would open any of it |

We cannot, for example, tell you which command you ran on an instance last Tuesday, or what it returned.

## Your passphrase

The key that opens your messages is locked with your passphrase, and your passphrase never leaves your device. That is what keeps us out.

It also means we cannot reset it. A passphrase we could reset would be a passphrase we could use, and so could anyone who reached our servers. If you lose it, no one can unlock your access again, including us. See [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).

## What this does not protect

Whoever controls a signed-in device holds that user's access, and whoever controls the machine an instance runs on holds that instance. We cannot tell a compromised device from its real user. Your own machines and networks are yours to secure, see [Shared Responsibility](shared-responsibility.md) and [Security](../../production/security/README.md).

Availability is not part of this. A server that holds messages back stops your work from reaching your instances, and encryption does not change that.

These protections hold while browsers and instances run the code UMH released.

## Who it protects you against

[Threat Model: End-to-End Encryption](end-to-end-encryption-threat-model.md) takes each kind of attacker in turn and says what they could do and whether we stop them.
