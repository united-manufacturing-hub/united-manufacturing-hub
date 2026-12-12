# Cryptography

For security teams assessing UMH, this page lists the cryptographic algorithms UMH approves and the standard each one rests on. The requirements bind the algorithms UMH sets: in the systems UMH operates, the software UMH builds, and what a UMH engineer installs, including on customer hardware. A customer's own systems, the certificates its IT issues, and the operation of its deployment, such as renewal and rotation, belong to the customer. To ask what a particular deployment runs, see [Get Help](../get-help.md).

UMH **sets both ends** of a connection when it chooses the software at each end and nothing in between terminates the connection, as an inspecting firewall or proxy does.

The Authority column names the document each requirement is drawn from, and **UMH** marks a requirement none of them makes. UMH claims conformance with none of these documents. A citation supports only the row that makes it.

## Approved mechanisms

| Purpose | Required | Acceptable where the required one is not implemented | Authority |
| --- | --- | --- | --- |
| Key establishment | Hybrid ML-KEM-1024 with ECDH P-384 | Hybrid ML-KEM-768 with ECDH P-384 or X25519 | BSI TR-02102-1 §2.1 and Table 2.7; FIPS 203; CNSA 2.0 for ML-KEM-1024; **UMH** for requiring a hybrid now, for the pairings and for X25519 |
| Digital signature | Hybrid ML-DSA-87 with ECDSA P-384 | Hybrid ML-DSA-87 with RSA-3072 PSS or stronger | BSI TR-02102-1 §5.3.4 and Table 5.7, and Table 5.4 for PSS; FIPS 204; RFC 10073 for the composite; CNSA 2.0 for ML-DSA-87; CNSA 2.0 FAQ for RSA-3072; **UMH** for requiring a hybrid now |
| Symmetric encryption | AES-256-GCM | AES-256-XTS, for disk encryption only | BSI TR-02102-1 Tables 3.1 and 3.2, and §1.6 for XTS; CNSA 2.0 for AES-256 |
| Hash function | SHA-2 or SHA-3 with at least 384-bit output where collision resistance matters, otherwise at least 256-bit | SHA-256 | BSI TR-02102-1 §4 for 384-bit, and Table 4.1; CNSA 2.0 for 384-bit |
| Password-based key derivation | Argon2id, at least m = 47104 KiB (46 MiB) and t = 1, 256-bit output | — | BSI TR-02102-1 §B.1.2; OWASP Password Storage Cheat Sheet for m and t; RFC 9106 §4 for the output |
| Random number generation | A cryptographically secure generator, with at least 128 bits of entropy in any value that must not be guessed | — | OWASP ASVS 5.0 requirement 11.5.1 |

Inside a TLS connection, the table below governs instead.

## Transport (TLS)

| TLS element | Required | Authority |
| --- | --- | --- |
| Protocol version | TLS 1.3 where UMH sets both ends. Elsewhere TLS 1.2 or later, and TLS 1.2 only until the end of 2031 | BSI TR-02102-2 (2026-01) Table 2 and §3.2; RFC 9151 §5; **UMH** for requiring TLS 1.3 |
| Key establishment | A hybrid group, offered first: `SecP384r1MLKEM1024`, `SecP256r1MLKEM768` or `X25519MLKEM768`. Where UMH sets both ends and each implements `SecP384r1MLKEM1024`, no other group | RFC 10024; the note under BSI TR-02102-2 Table 10 for `SecP256r1MLKEM768` and `SecP384r1MLKEM1024`; **UMH** for `X25519MLKEM768` and for requiring a hybrid now |
| Cipher suite | At TLS 1.3, a suite from BSI TR-02102-2 Table 13 or `TLS_CHACHA20_POLY1305_SHA256`, with `psk_dhe_ke` for any pre-shared key and no 0-RTT data. At TLS 1.2, ECDHE key agreement | BSI TR-02102-2 Table 13, and §3.4.1 and Table 9 for the handshake modes; **UMH** for ChaCha20-Poly1305, as Go's TLS 1.3 suites are not configurable, and for ECDHE at TLS 1.2 |
| Signature algorithm | For UMH's own certificates, a classical signature from [Classical algorithms used alone](#classical-algorithms-used-alone), as TLS registers no hybrid signature | IANA TLS SignatureScheme registry |

## Classical algorithms used alone

Where UMH sets both ends, they use a classical algorithm alone only in a TLS signature, or where UMH's risk register records what was tried and why no hybrid is shared. The dates below bind the long-term keys UMH generates and the connections where UMH sets both ends.

The Management Console's certificates, and the end-to-end encryption that uses their keys, keep their classical algorithms until they are replaced. UMH's risk register records this.

| Algorithm used alone | Until | Authority |
| --- | --- | --- |
| ECDH or ECDSA P-384; RSA-3072 or stronger, with OAEP for key establishment and PSS for signatures | Key establishment: the end of 2031, or of 2030 where protection requirements are very high. Signatures: the end of 2035 | BSI TR-02102-1 §2.1 for the dates, and Tables 2.4 and 5.4 for OAEP and PSS; RFC 9151 and the CNSA 2.0 FAQ for P-384 and RSA-3072 |
| ECDH or ECDSA P-256; X25519 or Ed25519; RSA-2048 | 2027-03-15 | NSA advisory PP-26-4956, which lists as not approved any elliptic curve other than P-384 and P-521; BSI TR-02102-2 §3.6.2, which omits Curve25519; CNSA 2.0 FAQ, which gives RSA-3072 as the minimum modulus; **UMH** for the date, from Chrome's plan to block certificate chains with a P-256 CA key, which Chrome may move earlier |

## Sources

| Document | Edition |
| --- | --- |
| [BSI TR-02102-1, Cryptographic Mechanisms: Recommendations and Key Lengths](https://www.bsi.bund.de/SharedDocs/Downloads/EN/BSI/Publications/TechGuidelines/TG02102/BSI-TR-02102-1.pdf?__blob=publicationFile) | version 2026-01, 23 January 2026 |
| [BSI TR-02102-2, Part 2: Use of Transport Layer Security (TLS)](https://www.bsi.bund.de/SharedDocs/Downloads/EN/BSI/Publications/TechGuidelines/TG02102/BSI-TR-02102-2.pdf?__blob=publicationFile) | version 2026-01, 27 January 2026 |
| [NIST FIPS 203, Module-Lattice-Based Key-Encapsulation Mechanism Standard](https://csrc.nist.gov/pubs/fips/203/final) | 13 August 2024 |
| [NIST FIPS 204, Module-Lattice-Based Digital Signature Standard](https://csrc.nist.gov/pubs/fips/204/final) | 13 August 2024 |
| NSA, Commercial National Security Algorithm Suite 2.0 | PP-22-1338, September 2022 |
| NSA, CNSA 2.0 FAQ | PP-26-3194, version 2.2, October 2026 |
| NSA, Immediate Actions to Push Toward Post-Quantum | PP-26-4956, December 2026 |
| [RFC 10024, hybrid key agreement mechanisms for TLS 1.3](https://www.rfc-editor.org/rfc/rfc10024) | Standards Track, August 2026 |
| [RFC 10073, composite ML-DSA for X.509](https://www.rfc-editor.org/rfc/rfc10073) | Standards Track, November 2026 |
| [RFC 9151, CNSA 1.0 profile for TLS and DTLS 1.2 and 1.3](https://www.rfc-editor.org/rfc/rfc9151) | Informational, April 2022 |
| [RFC 9106, Argon2 Memory-Hard Function for Password Hashing and Proof-of-Work Applications](https://www.rfc-editor.org/rfc/rfc9106) | Informational, IRTF stream, September 2021 |
| [OWASP, Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html) | read 2026-12-09 |
| [OWASP, Application Security Verification Standard (ASVS), V11 Cryptography](https://github.com/OWASP/ASVS/blob/v5.0.0_release/5.0/en/0x20-V11-Cryptography.md) | version 5.0.0, 30 May 2025 |
| [IANA, TLS SignatureScheme registry](https://www.iana.org/assignments/tls-parameters/tls-parameters.xhtml#tls-signaturescheme) | read 2026-12-11 |
| [Chrome Security Team, "Keeping HTTPS Connections Safe in Chrome"](https://blog.google/security/keeping-https-connections-safe-in-chrome/) | 3 December 2026 |
| [Chrome Root Program, "Chrome will soon block certificate chains that include P-256 CA keys", CCADB public list](https://groups.google.com/a/ccadb.org/g/public/c/E4M_IG6VT_o) | 4 December 2026 |

## Changes to this page

Each change is a pull request that the CTO writes or approves, and that someone other than its author approves. The [change history](https://github.com/united-manufacturing-hub/united-manufacturing-hub/commits/staging/umh-core/docs/reference/cryptography.md) is public.
