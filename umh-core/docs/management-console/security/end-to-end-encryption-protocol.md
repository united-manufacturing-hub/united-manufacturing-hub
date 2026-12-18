# Protocol

This page describes how the protection on [End-to-End Encryption and Authenticity](end-to-end-encryption.md) works. The algorithms are listed in [Cryptography](../../reference/cryptography.md).

## Permission grants and the trust anchor

Your company has a trust anchor: the top-level permission grant that every other permission grant in your company is issued under. It is created in the browser of the person who registers the company. The key that signs permission grants under it is stored encrypted on our servers and decrypted in the browser. The trust anchor itself is not secret. What protects you is that each browser and each instance checks every permission grant against the trust anchor it accepted, and refuses a grant issued under a different one.

## What a message carries

Each message has an encrypted part and an unencrypted part. The encrypted part holds the content and a header that names the sender, encrypted with HPKE to the other end. The unencrypted part holds what our servers need in order to route the message: which user and which instance it travels between, and which of two kinds it is. Next to those, it carries only the version of the message format and a trace ID.

The sender signs the content and that header with Ed25519 before encrypting them, so neither can be altered without the signature failing. The unencrypted part is unsigned.

## The two kinds of message

Every message is either a subscription or a job.

| Kind | Towards the instance | From the instance |
| --- | --- | --- |
| Subscription | A request to watch the instance | The status it reports back |
| Job | A change you send it | The reply to that change |

The kind travels in the unencrypted part, because our servers queue the two separately. It is also bound into the encryption, so a message whose kind was relabeled fails to open at either end. The instance also compares it with the kind named inside the signed message and refuses a mismatch.

## Signing and verification

An instance checks the signature on every encrypted command against the trust anchor it accepted before it acts on the command. It takes the sender from the header in the encrypted part, not from the unencrypted routing fields, so changing those fields does not change who the message is from. The signature shows the message arrived unaltered. Verifying it against the trust anchor shows who sent it, which is what authenticity means.
