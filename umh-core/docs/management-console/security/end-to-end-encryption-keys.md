# Keys and Secrets

The private keys of [permission grants](end-to-end-encryption-permission-grants.md) are created in the browsers of your users and encrypted there before they are sent to our servers. What our servers store is not enough to decrypt them, so you do not have to supply or manage keys of your own. This page applies when [end-to-end encryption](end-to-end-encryption.md) is on for your company.

## Where private keys are stored

A permission grant has a signed part and a private key. The signed part holds the roles and locations of a user, or identifies an instance. It is not secret, and our servers can read it. Where other pages say that your permission grant is stored encrypted, they mean its private key.

**Users.** Your private key is stored on our servers, encrypted with a key derived from your passphrase. Your browser decrypts it when you enter the passphrase. When an admin invites you or changes your role, the admin's browser creates your new private key. Until your browser encrypts it again under your own passphrase, it is encrypted with a key derived from the one-time passphrase of the invitation or, after a role change, with a key that only you and the admin can derive.

**Instances.** The browser of the admin who adds an instance creates its private key and encrypts it with a key derived from the `AUTH_TOKEN`. Our servers store it in that form, and the instance decrypts it when it logs in.

Our servers also store a copy of the [trust anchor](end-to-end-encryption-permission-grants.md#trust-anchor) for each user and each instance, encrypted with a key derived from the same passphrase or `AUTH_TOKEN`. The trust anchor is not secret. The encryption protects it from being replaced: our servers do not have the key, and a browser or an instance refuses a copy that was made or changed without it.

## Why our servers cannot decrypt the private keys

Our servers store the encrypted private keys. They do not store the keys these are encrypted with, which are derived from secrets that are created in a browser:

| Secret | What our servers receive |
| --- | --- |
| Passphrase | They receive the passphrase or a hash of it only when it is also your password |
| One-time passphrase of an invitation | They do not receive it or a hash of it. The admin passes it on to the user |
| `AUTH_TOKEN` of an instance | The hash of its hash, when the instance is registered and when it logs in |

The `AUTH_TOKEN` consists of 32 random bytes, and the encryption key is derived from its hash. To get from the hash of that hash to the encryption key, someone would have to reverse the hash function or guess the 256-bit random value.

A passphrase is chosen by a person, so it can be easier to guess than a random value. The [threat model](end-to-end-encryption-threat-model.md#what-happens-when-an-actor-misbehaves) covers someone who tries this with a copy of our database.

After a role change, the encryption key is at first derived from the private keys of the admin and the user. Our servers store both only in encrypted form.

## Loss and leaks

| What happened | What to do |
| --- | --- |
| A user lost their passphrase | [Delete the user](../users-and-permissions/managing-access.md#removing-access) and invite them again. The passphrase and the private key cannot be recovered |
| A passphrase or a user's private key may have leaked | Delete the user and invite them again. They get a new private key, which protects their messages from then on |
| An `AUTH_TOKEN` may have leaked | [Replace it](../../production/security/umh-core/hardening.md#token-rotation). The instance gets a new private key |

This does not work for the Account Owner, whose account cannot be recovered, see [Emergency Access](../users-and-permissions/fallback-access.md).

## Cryptographic design

[Cryptography](../../reference/cryptography.md) lists the algorithms UMH approves for all its products, the standards behind them and until when each may be used.

A private key is encrypted in these steps:

1. Argon2id turns the passphrase, or the hex-encoded SHA3-256 hash of the `AUTH_TOKEN`, into a first key. The salt is computed from the user's email address or the instance's UUID.
2. Argon2id runs again on that key with a random 16-byte salt.
3. AES-256-GCM encrypts the private key with the result and a random 12-byte nonce.

Each Argon2id run uses 46 MiB of memory, 1 pass and 1 thread, and returns 32 bytes. The copies of the trust anchor are encrypted in the same steps. A user's copy and the private key of the trust anchor each go through one more run of Argon2id.

After a role change, the new private key is first encrypted with AES-256-GCM under a key that Argon2id (64 MiB of memory, 1 pass, 4 threads) derives from an X25519 key exchange between the admin's and the user's keys.

To register an instance and to log it in, our servers receive the SHA3-256 hash of the hex-encoded SHA3-256 hash of the `AUTH_TOKEN`.
