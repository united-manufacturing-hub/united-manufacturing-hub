# Protocol

This page describes how the protection on [End-to-End Encryption and Authenticity](end-to-end-encryption.md) works. For the algorithms themselves, see [Cryptography](../../reference/cryptography.md).

## Permission grants and the trust anchor

Your company has a trust anchor: the top-level permission grant that every other permission grant in your company is issued under. It is created in the browser of the person who registers the company, and UMH never holds the key that signs permission grants under it. The trust anchor itself is not secret. What protects you is that each browser and each instance keeps the first one it accepts and refuses a different one later.

## What a message carries

Each message has a sealed part and an unsealed part. The sealed part holds the content, and is encrypted with HPKE to the other end. The unsealed part holds only what our servers need in order to route the message: which instance it is for, which user it is from, and which of two kinds it is.

The sender signs the message with Ed25519. The signature covers the content and the message header, so neither can be altered without the signature failing. See [Cryptography](../../reference/cryptography.md) for the algorithms and their parameters.

## The two kinds of message

Every message is either a subscription or a job.

| Kind | Towards the instance | From the instance |
| --- | --- | --- |
| Subscription | A request to watch the instance | The status it reports back |
| Job | A change you send it | The reply to that change |

The kind travels unsealed, because our servers queue the two separately. It is also bound into the encryption, and the receiving end checks it against the kind named inside the signed message. A relay that relabels a message therefore cannot make it open at the other end, and a mismatch is refused rather than acted on.

## Signing and verification

An instance acts on a command only when that command carries a signature it can verify against your company's trust anchor. It takes the sender from inside the sealed part, not from the routing fields around it, so changing those fields does not change who the message is from. The signature shows the message arrived unaltered. Verifying it against the trust anchor shows who sent it, which is what authenticity means. So UMH cannot produce a command your instances will accept, and neither can anyone who takes over UMH's servers.

## TLS and end-to-end encryption

Every connection to UMH uses TLS, the encryption behind HTTPS. It protects a message while it travels, so nobody on the network in between can read it.

TLS ends where the connection ends. Your traffic reaches our servers and is decrypted there, because a server has to read a request to answer it.

End-to-end encryption is applied before that. A message is encrypted at one end, in your browser or on your instance, and decrypted only at the other. Our servers forward it still encrypted.
