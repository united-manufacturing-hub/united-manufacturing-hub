# End-to-End Encryption and Authenticity

UMH consists of two parts.

Your data infrastructure runs where you [deploy it](../../production/deployment/README.md), in the plant or in your own cloud. Each UMH Core you run there is an instance. Your configuration and your process data, including tags, historian rows and the dashboards you build on them, are stored in your own infrastructure.

The Management Console lets you monitor, configure and update all of your UMH Core instances from your browser. It runs in our cloud, where it relays messages between your browser and your instances. When end-to-end encryption is on for your company, those messages are encrypted from end to end, for monitoring as well as for configuration. We turn it on per company. To find out whether it is on for yours, see [Get Help](../../get-help.md). Your browser signs each message and encrypts it to the instance, and our servers forward it in that encrypted form. We do see [who is talking to whom and when](#what-our-servers-see).

Both the encryption and the authenticity check use your [permission grant](../authentication/passwords-and-passphrases.md). The permission grant is stored encrypted on our servers, and your [passphrase](../authentication/passwords-and-passphrases.md) decrypts it in your browser. If your passphrase is separate from your password, only your browser sees it.

This is why the Management Console asks you for a password and a passphrase. The password proves who you are at sign-in. Google, LinkedIn, single sign-on and email codes can replace it. The passphrase decrypts your permission grant.

## Encryption and authenticity

With end-to-end encryption, only your browser and the instance can read the content of a message. Both also check who sent a message and whether it was changed on the way (authenticity). An instance does this before it acts on an encrypted command. See also the full [threat model](end-to-end-encryption-threat-model.md).

Every connection to UMH also uses TLS, the encryption behind HTTPS. TLS ends at our servers, because a server has to read a request to answer it. Your browser and your instances encrypt each message before they send it over TLS, so our servers forward it still encrypted.

When end-to-end encryption is off for your company, TLS protects messages on the way to our servers, and our servers can read them.

## Connection direction

UMH uses an outbound-only connection model: instances connect outwards to UMH, and UMH does not connect inwards. Services on an instance are not designed to listen for connections from the internet. The German BSI and the UK's NCSC both recommend this direction for industrial systems (OT), and [Compliance](compliance.md#network-and-connection-direction) lists what they ask for. [Network and Connections](../../production/security/umh-core/network-configuration.md) lists the hosts your firewall has to allow.

The connection to the Management Console is optional, see [Deployment Model](../../production/security/umh-core/security-controls.md#deployment-model-edge-only-architecture).

## What our servers see

When end-to-end encryption is on for your company, our servers see which user and which instance exchange messages and when, while the content stays encrypted.

| What our servers see | What they do not see |
| --- | --- |
| Which user is talking to which instance | The content of any message, including the commands you send and the replies to them |
| When a message was sent, and how large it was | Your decrypted permission grant, which would decrypt your messages |
| The message type: a subscription (the status of an instance) or a job (a command and its reply) | Your passphrase, when it is separate from your password |

A message stays encrypted the whole time it waits in a queue for the recipient to collect it. Outside of messages, our servers also store your user accounts with their roles and locations, and the list of your instances.

## Learn more

| Page | What it describes |
| --- | --- |
| [Permission Grants](end-to-end-encryption-permission-grants.md) | What a permission grant is, how it differs from a TLS certificate and who issues it |
| [Keys and Secrets](end-to-end-encryption-keys.md) | Where the private keys are stored, why our servers cannot decrypt them, and what to do after a loss or leak |
| [Message Protocol](end-to-end-encryption-protocol.md) | How messages are signed, encrypted and checked |
| [Threat Model: End-to-End Encryption and Authenticity](end-to-end-encryption-threat-model.md) | Who could attack these messages, what they could do and whether we stop them |
