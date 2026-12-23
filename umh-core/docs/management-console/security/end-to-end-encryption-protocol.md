# Message Protocol

This page describes how the messages between your browser and your instances are signed, encrypted and checked when [end-to-end encryption](end-to-end-encryption.md) is on for your company. The sender and the recipient use the private keys of their [permission grants](end-to-end-encryption-permission-grants.md).

## Encryption and signature

The sender signs each message with its own private key. Anyone with the sender's public key can check who signed the message and whether it was changed afterwards.

The signed message is then encrypted to the public key of the recipient, and only the holder of the matching private key can decrypt it. Our servers hold the public key, which can encrypt a message. Reading the message takes the private key. Before encrypting, the sender checks that the recipient's permission grant was issued under the [trust anchor](end-to-end-encryption-permission-grants.md#trust-anchor) of your company, so our servers cannot substitute a key of their own.

## Message format

The encrypted part of a message holds the content and a header that names the sender and the instance. The signature covers both, so changing either one makes the signature check fail.

Our servers can read the fields they need to deliver the message: which user and which instance it travels between, and the message type. The version of the message format is also unencrypted. These fields are not signed, so the recipient relies on the signed header to decide who sent the message.

If someone changes the message type or the version of the message format, the recipient cannot decrypt the message.

Our servers queue the messages separately by type:

| Message type | Towards the instance | From the instance |
| --- | --- | --- |
| Subscription | A request to watch the instance | The status it reports back |
| Job | A command you send it | The reply to that command |

## How an instance checks a command

Before an instance acts on an encrypted command, it makes these checks in order and refuses the command if one of them fails:

1. It can decrypt the message with its own private key.
2. The permission grant of the sender named in the header was issued under the trust anchor the instance accepted, and the signature matches the public key of that permission grant.
3. The header names this instance.
4. The content fits the message type.
5. The sender's role allows the command at the location of this instance.

Your browser checks the sender and the signature of each message from an instance in the same way.

## Cryptographic design

[Cryptography](../../reference/cryptography.md) lists the algorithms UMH approves for all its products, the standards behind them and until when each may be used. The encryption of stored private keys is described in [Keys and Secrets](end-to-end-encryption-keys.md#cryptographic-design).

| Area | What we use |
| --- | --- |
| Encryption | HPKE ([RFC 9180](https://www.rfc-editor.org/rfc/rfc9180)) in base mode, with DHKEM(X25519, HKDF-SHA256), HKDF-SHA256 and AES-256-GCM |
| Signature | Ed25519 ([RFC 8032](https://www.rfc-editor.org/rfc/rfc8032)) over the header and the compressed content |
| Order | Compress with zstd, sign, then encrypt |
| Associated data | The message type and the version of the message format |

Each user and each instance has one Ed25519 key pair for signing. The same key pair, converted to X25519, is used for encryption and for the key exchange after a [role change](end-to-end-encryption-keys.md#cryptographic-design).
