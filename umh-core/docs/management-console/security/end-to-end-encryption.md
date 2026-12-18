# End-to-End Encryption and Authenticity

UMH consists of two parts.

Your data infrastructure runs where you [deploy it](../../production/deployment/README.md), in the plant or in your own cloud. Each UMH Core you run there is an instance. Your configuration and your process data, including tags, historian rows and the dashboards you build on them, stay in your own infrastructure.

The Management Console lets you monitor, configure and update all of your UMH Core instances from your browser. It runs in our cloud, where it relays messages between your browser and your instances. When end-to-end encryption is on for your company, those messages are encrypted from end to end, for monitoring as well as for configuration. We turn it on per company. To find out whether it is on for yours, see [Get Help](../../get-help.md). Your browser signs each message and encrypts it to the instance, and our relay forwards it in that encrypted form. We do see who is talking to whom and when, see [What our servers see](#what-our-servers-see).

Both the encryption and the authentication use your [permission grant](../authentication/passwords-and-passphrases.md). The permission grant is stored encrypted on our servers, and your [passphrase](../authentication/passwords-and-passphrases.md) decrypts it in your browser. If your passphrase is separate from your password, only your browser sees it.

This is why the Management Console asks you for a password and a passphrase. The password proves who you are at sign-in. Google, LinkedIn, single sign-on and email codes can replace it. The passphrase decrypts your permission grant.

## What UMH can and cannot do

An instance acts on an encrypted change only after it has verified who sent it. How that works is described in [Protocol](end-to-end-encryption-protocol.md).

Every connection to UMH uses TLS, the encryption behind HTTPS, which protects a message while it travels. TLS ends at our servers, because a server has to read a request to answer it. End-to-end encryption is applied before that, so our servers forward your messages still encrypted.

UMH uses an outbound-only connection model: instances connect outwards to UMH, and UMH does not connect inwards. No service on an instance is designed to listen for connections from the internet. This is the direction OT security guidance asks for, see [Compliance](compliance.md#network-and-connection-direction). See also [Network and Connections](../../production/security/umh-core/network-configuration.md).

Your instances do not wait on the Management Console to do their work. It queues configuration changes, and instances pull them on their own schedule. umh-core also runs with no connection to the Management Console at all: it starts and supervises its flows as usual, and you configure it through `config.yaml` on the host instead.

## What our servers see

Our servers route on who sent a message, which instance it is for, and what kind of message it is, so those fields travel in the clear. Sizes and timing are visible for the same reason, and nothing is padded to disguise them.

| What our servers see | What they do not see |
| --- | --- |
| Which user is talking to which instance | The content of any message, including the commands you send and the answers that come back |
| When a message was sent, and how large it was | The decrypted keys that would open any of it |
| Which kind of message it is | Your passphrase, when it is separate from your password |

The table holds as long as your browser runs the Console code we intend to serve. Row 4 of the [threat model](end-to-end-encryption-threat-model.md) covers code served from a compromised server.

A message waits in a queue until the other end collects it, and it stays encrypted the whole time. So we cannot tell you which command you ran on an instance last Tuesday, or what it returned.

## Learn more

[Protocol](end-to-end-encryption-protocol.md) describes how the encryption and the signing work.

[Threat Model: End-to-End Encryption and Authenticity](end-to-end-encryption-threat-model.md) takes each kind of attacker in turn and says what they could do and whether we stop them.
