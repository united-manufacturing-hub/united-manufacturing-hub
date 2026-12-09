# Cryptography

Version 1.0, effective 2026-12-08.

This page lists the cryptographic algorithms UMH approves and names the standard each one rests on. The requirements bind UMH-operated systems, UMH-built software, and anything a UMH engineer configures, including on customer hardware. To ask what a particular deployment runs, see [Get Help](../get-help.md).

The Authority column names the document each requirement is drawn from. **UMH** in that column marks a requirement UMH sets on its own authority.

## Approved mechanisms

A **post-quantum** algorithm is one assumed to resist attack by a quantum computer. A **classical** algorithm is one of the elliptic-curve or RSA algorithms in wide use today. A **hybrid** mechanism combines a post-quantum algorithm with a classical one.

| Purpose | Required | Acceptable where the required one is not available | Authority |
| --- | --- | --- | --- |
| Key establishment | Hybrid ML-KEM-1024 with ECDH P-384 | Hybrid ML-KEM-768 with ECDH P-384 or X25519 | BSI TR-02102-1 §2.1 and Table 2.7 recommend the hybrid, UMH requires it; FIPS 203; CNSA 2.0 for ML-KEM-1024; X25519 and the hybrid pairing are UMH's |
| Digital signature | Hybrid ML-DSA-87 with ECDSA P-384 | Hybrid ML-DSA-87 with RSA-3072 PSS or stronger | BSI TR-02102-1 §5.3.4 and Table 5.7 recommend the hybrid, UMH requires it; FIPS 204; CNSA 2.0 for ML-DSA-87; CNSA 2.0 FAQ for the RSA-3072 floor; PSS is **UMH**'s |
| Elliptic curve, used without a hybrid | P-384 | — | NSA, CNSA 2.0 FAQ, in the interim; **UMH** |
| Symmetric encryption | AES-256-GCM | — | BSI TR-02102-1 recommends AES, and GCM as a mode with data authentication; CNSA 2.0 for AES-256 |
| Hash function | SHA-384 or SHA-512 | — | BSI TR-02102-1 Table 4.1 for SHA-384; CNSA 2.0 for both |
| Password-based key derivation | Argon2id, m = 47104 KiB (46 MiB), t = 1, p = 1, 128-bit salt, 256-bit output | — | BSI TR-02102-1 §B.1.2; RFC 9106 defines Argon2; OWASP Password Storage Cheat Sheet for the parameters, its first listed minimum configuration. p = 1 is **UMH**'s, because the browser runtime is single-threaded |

This table governs outside the TLS handshake. The codepoints below govern inside it. The acceptable column applies where the far side cannot support the required mechanism, and carries no end date of its own. A claim that a required mechanism is unavailable carries the record required by [Fallback where no hybrid is available](#fallback-where-no-hybrid-is-available).

UMH does not claim CNSA 2.0 compliance for these hybrids. Each CNSA 2.0 citation covers only a parameter set.

## Transport (TLS)

| TLS element | Required | Not approved after | Authority |
| --- | --- | --- | --- |
| Protocol version | **TLS 1.3** where both ends run software UMH builds or selects, and nothing in between terminates the connection. At least TLS 1.2 everywhere else. No version below TLS 1.2 is approved. | TLS 1.2: end of 2031 | BSI TR-02102-2 (2026-01) Table 2 and §3.2; RFC 9151 §5; the two-tier split is **UMH**'s |
| Key establishment | A hybrid ML-KEM group, offered first and alone where UMH chooses both ends: `SecP384r1MLKEM1024`, or `SecP256r1MLKEM768` or `X25519MLKEM768` where the other side offers no stronger one. TLS 1.3 only | — | RFC 10024 defines the groups; **UMH** requires them, as TR-02102-2 Table 10 recommends none |
| Cipher suite | At TLS 1.3, `TLS_AES_256_GCM_SHA384` and `TLS_AES_128_GCM_SHA256` and no other, the 256 suite offered first. At TLS 1.2, ECDHE key agreement with AES-GCM, and no static RSA key transport | — | BSI TR-02102-2 Table 13; RFC 9151 §7 for offering the 256 suite first. Two items are **UMH**'s: the exclusion of BSI's third suite, `TLS_AES_128_CCM_SHA256`, and the TLS 1.2 requirement |
| Signature algorithm | As in [Approved mechanisms](#approved-mechanisms), bound to the certificate rather than to a codepoint. The hybrid is a concatenation of both signatures and is valid only where both verify. Key material for each is generated for that purpose alone | — | BSI TR-02102-1 §5.3.4 and Table 5.7 |

A TLS 1.2 connection carries no hybrid group and falls under the fallback below. The requirements apply to each segment UMH controls. An inspecting firewall or proxy terminates the connection and opens its own.

## Transitional mechanisms, until 2027-03-15

Used alone, the mechanisms below are acceptable until 2027-03-15 and not approved after it. Where the fallback section below also applies, it governs. A hybrid group is not among them, so `X25519MLKEM768` and `SecP256r1MLKEM768` are unaffected. The date is **UMH**'s, taken from Chrome's deadline for distrusting certificate authority keys that use ECDSA P-256, which Chrome may move earlier.

| Mechanism used alone | Authority for retiring it |
| --- | --- |
| ECDH or ECDSA with NIST P-256 | NSA advisory PP-26-4956, which lists as not approved any elliptic curve other than P-384 and P-521 |
| X25519 or Ed25519 | The same, and BSI TR-02102-1 lists neither curve |
| RSA below 3072 bits | CNSA 2.0 FAQ (PP-26-3194), which gives RSA-3072 as the minimum modulus in the interim |

The cited authorities give later dates. UMH adopts them for the classical half of any hybrid, and for the fallback. BSI gives the end of 2031 for key agreement and 2035 for signatures, and the end of 2030 where protection requirements are very high.

An exception with no fixed end date is recorded against the cryptography risks in UMH's risk register, with an approver and a closing condition.

## Fallback where no hybrid is available

Where neither side offers any hybrid, UMH uses classical ECDH or ECDSA with P-384, or RSA-3072 PSS or stronger. P-384 and RSA-3072 used alone are approved in this fallback case only. The same risk register records the configurations attempted and the failure observed in each, and is available on request.

## Sources

| Document | Edition |
| --- | --- |
| BSI TR-02102-1, Cryptographic Mechanisms: Recommendations and Key Lengths | version 2026-01, 23 January 2026 |
| BSI TR-02102-2, Part 2: Use of Transport Layer Security (TLS) | version 2026-01, 27 January 2026 |
| NIST FIPS 203, Module-Lattice-Based Key-Encapsulation Mechanism Standard | 13 August 2024 |
| NIST FIPS 204, Module-Lattice-Based Digital Signature Standard | 13 August 2024 |
| NSA, Commercial National Security Algorithm Suite 2.0 | PP-22-1338, September 2022 |
| NSA, CNSA 2.0 FAQ | PP-26-3194, version 2.2, October 2026 |
| NSA, Immediate Actions to Push Toward Post-Quantum | PP-26-4956, December 2026 |
| RFC 10024, hybrid key agreement mechanisms for TLS 1.3 | Standards Track, August 2026 |
| RFC 9151, CNSA 1.0 profile for TLS and DTLS 1.2 and 1.3 | Informational, April 2022 |
| RFC 9106, Argon2 Memory-Hard Function for Password Hashing and Proof-of-Work Applications | Informational, IRTF stream, September 2021 |
| OWASP, Password Storage Cheat Sheet | read 2026-12-09 |
| Chrome Security Team, ["Keeping HTTPS Connections Safe in Chrome"](https://blog.google/security/keeping-https-connections-safe-in-chrome/) | 3 December 2026 |
| Chrome Root Program, "Chrome will soon block certificate chains that include P-256 CA keys", CCADB public list | 4 December 2026 |

## Changes to this page

Changes require approval by the CTO. The page is kept in version control, and UMH makes its change history available on request.
