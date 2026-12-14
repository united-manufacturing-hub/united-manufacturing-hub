# Compliance

This page shows how the Management Console's access controls map to the standards a security review will ask about, which choices we made on purpose, and what is on the roadmap.

UMH is a product supplier, so the Management Console is assessed as a component under IEC 62443-4-2 (software application). IEC 62443-3-3 applies to the system you build with it, and is yours or your integrator's to assess. Component Requirements (CR) in 4-2 mirror the System Requirements (SR) in 3-3 by number, so CR 1.1 corresponds to SR 1.1.

## Threat coverage

The table below shows which section of this page holds the controls against each [actor](threat-model.md#actors) in the threat model. Where an actor has no control on this page, its row says so.

| Actor | Where its controls are |
| -- | -- |
| 1 Anyone on the internet | [Authentication](#authentication), [Sessions](#sessions), [Network and connection direction](#network-and-connection-direction) |
| 2 User of another company | [Authorization](#authorization) |
| 3 User of the same company | [Authorization](#authorization), [Audit](#audit). The Account Owner keeps full control on purpose, see [Emergency Access](../users-and-permissions/fallback-access.md) |
| 4 Someone with UMH's access | No control on this page |
| 5 UMH as a whole | The one exclusion, see [the threat model's actor list](threat-model.md#actors) |
| 6 Someone in the customer network | No control on this page. The host an instance runs on is outside what the Management Console can prevent |

The instance's own security controls are listed separately, see [umh-core Security Controls](../../production/security/umh-core/security-controls.md).

## Authentication

Relevant standards: NIST SP 800-63B, IEC 62443-4-2 CR 1.1, OWASP Authentication Cheat Sheet.

| Standard | Requirement | How it is met |
| -- | -- | -- |
| OWASP Authentication | Multi-factor, secure session management | Multi-factor as described below. Session management is ours, see [Sessions](<#sessions>) |
| NIST SP 800-63B AAL2 | Two authentication factors at every sign-in | Enterprise companies that connect their own identity provider can enforce multi-factor for the sign-ins that go through it, following that provider's policy, see [Enterprise SSO](<../authentication/enterprise-sso.md>). Community accounts use one factor by design, see [Decisions and roadmap](<#decisions-and-roadmap>) |
| NIST SP 800-63B AAL2 | Reauthentication at most every 24 hours | We chose longer sessions, see [Decisions and roadmap](<#decisions-and-roadmap>) |
| IEC 62443-4-2 CR 1.1 | Identify and authenticate human users on all interfaces | Each user has their own identity, and every request to the console carries it |
| IEC 62443-4-2 CR 1.1 RE 1 (SL2) | Unique identification and authentication | Met. Each user is a separate identity |
| IEC 62443-4-2 CR 1.1 RE 2 (SL3) | Multi-factor authentication on all interfaces | An Enterprise capability that follows your own identity provider's policy, see [Enterprise SSO](<../authentication/enterprise-sso.md>). Community accounts use one factor, see [Decisions and roadmap](<#decisions-and-roadmap>) |

## Authorization

Relevant standards: NIST SP 800-53 AC-6, OWASP Authorization Cheat Sheet.

| Standard | Requirement | How it is met |
| -- | -- | -- |
| OWASP Authorization | Least privilege | With roles per location, access is granted per location and inherits downward from there. Every request to the console is checked against the signed-in account, and a sign-in belongs to one company at a time |
| NIST SP 800-53 AC-6 | Least privilege | With roles per location, Viewer, Editor and Admin can be granted at the narrowest location that works |

For actions sent to an instance, see [Where these roles apply](<../users-and-permissions/README.md#where-these-roles-apply>).

## Sessions

Relevant standards: OWASP Session Management Cheat Sheet, NIST SP 800-63B reauthentication.

| Standard | Requirement | How it is met |
| -- | -- | -- |
| OWASP Session | Secure cookies, absolute and idle timeouts | Sessions are held in cookies JavaScript cannot read and sent only over HTTPS. Each account holds one session: signing in again ends the previous one, see [Sessions](<../authentication/sessions.md>). Session length is a deliberate choice, see [Decisions and roadmap](<#decisions-and-roadmap>) |
| NIST SP 800-63B AAL2 | Idle timeout of 1 hour or less | We chose no idle timeout, see [Decisions and roadmap](<#decisions-and-roadmap>) |

The Management Console manages the session itself, including the session rules above, independently of how you signed in. See [Sessions](<../authentication/sessions.md>).

## Audit

Relevant standards: NIST SP 800-53 AU-2 and AU-12, IEC 62443-4-2 CR 2.8, OWASP Authorization Cheat Sheet (logging).

| Standard | Requirement | How it is met |
| -- | -- | -- |
| IEC 62443-4-2 CR 2.8 | Auditable events for access control and account management | The console records sign-in, sign-up, session invalidation, invitations created, deleted and redeemed, users removed, instances registered, updated and deleted, and permission grant changes. It does not record actions sent to an instance, see [Logging and Audit Trail](<../../production/security/umh-core/security-controls.md#c2-logging-and-audit-trail>) |
| NIST SP 800-53 AU-12 | Audit record generation, readable by authorized users | With [roles per location](<../users-and-permissions/roles-reference.md#roles-per-location>), the Account Owner and Admins read the log under User Management and export it as CSV. With [one role for the whole company](<../users-and-permissions/roles-reference.md#one-role-for-the-whole-company>), only the Account Owner reads and exports it. Records are kept |

## Network and connection direction

Relevant standards: BSI IT-Grundschutz IND.3.2.A8 and BSI-CS 154, NCSC OT guidance, IEC 62443-3-3 SR 1.13 and SR 5.1, NIST SP 800-53 AC-17(10).

OT security guidance does not tell a plant to have no internet connection. It tells a plant that its control components must not be reachable from the internet, and that the connections which remain must be segmented and controlled. Disconnecting a plant entirely does not remove those obligations. It moves them: patching, monitoring and the evidence an auditor asks for still have to come from somewhere, and the operator then provides all three.

BSI's IT-Grundschutz goes further and states a preference for the direction UMH uses: external remote maintenance should be established from the inside outwards (IND.3.2.A8). The UK's National Cyber Security Centre extends it to every connection: "All connections with the OT environment should be initiated as outbound connections from within the OT environment." BSI-CS 154 gives, as an example of a connection worth permitting, a device whose only outbound connection goes to "einen Cloud-Endpunkt bzw. einen Rendezvous-Server, über den der Fernwartungszugriff vermittelt wird": a cloud endpoint or rendezvous server that brokers remote access.

The same document names the risk that comes with such a channel. Outbound connections, it says, are often permitted wholesale, and it is precisely through them that compromised systems can be remotely controlled. That is the risk this page is about, and the signature check is the answer to it.

IEC 62443-3-3 takes the same position for control systems generally. Its SR 1.13 asks for the capability to monitor and control access over untrusted networks rather than to forbid it, and SR 5.1 asks for logical segmentation; outright isolation of critical networks appears only in that requirement's third enhancement, at the highest of the four security levels.

Outside Germany the property has a name. NIST's control catalogue carries AC-17(10), "Authenticate Remote Commands", which SP 800-82 adds to the moderate and high baselines for operational technology. It asks for mechanisms that let a system "execute only authorized commands, and reject unauthorized commands", and names cryptographic mechanisms as one way to meet it. That is the property a signature check provides.

Two things this does not claim. Guidance on remote maintenance also asks that sessions be opened on demand, authorised internally and confirmed by the operator, with logs kept on the operator's side; UMH's connection is continuous and does not work that way. And the guidance is addressed to plant operators, not to vendors: meeting your obligations is your assessment to make, not ours to assert.

## Decisions and roadmap

Some requirements are met differently from the letter of the standard. Each is either a choice we made on purpose, or work that is planned. Both are listed here so a reviewer sees them in one place.

### By design

| Standard | Requirement | What we do, and why |
| -- | -- | -- |
| NIST SP 800-63B AAL2 | Two factors at every sign-in | Community accounts sign in with a one-time email code, or with a password on accounts created with one. Enforced multi-factor is an Enterprise capability, where it follows your own identity provider's policy |
| NIST SP 800-63B AAL2, OWASP Session | Reauthentication within 24 hours, idle timeout of 1 hour or less | A session lasts 14 days from when the console last issued it. In return, each account holds exactly one session: signing in elsewhere ends the previous one. Sign out when you leave your workstation. See [Sessions](<../authentication/sessions.md>) |
| NIST SP 800-53 AC-2(3) | Disable inactive accounts automatically | Last sign-in is recorded and visible to you. Whether an account is dormant is your call, not a timer's: removing people who leave is your side of the [Shared Responsibility](<shared-responsibility.md>) split |
| NIST SP 800-53 AC-3 | Authorization changes take effect at once | A role change is made centrally, in the console. The user's browser applies it at its next check for changes, or at their next sign-in if they are signed out. A deleted user loses access at their next request to the console, because every request is checked against the account |
| IEC 62443-4-2 CR 1.1 RE 2 (SL3) | Multi-factor on all interfaces | Available to Enterprise companies, see [Authentication](<#authentication>). Our target is SL2, see [Target security level](<#target-security-level>) |

### On the roadmap

| Standard | Requirement | Where it stands |
| -- | -- | -- |
| Audit | Retention you control, forwarding to a SIEM | Records are kept indefinitely today and exported as CSV. Retention settings and SIEM forwarding are planned, see [Shared Responsibility](<shared-responsibility.md>) |

## Target security level

The Management Console targets **IEC 62443-4-2 Security Level 2** as a software application component. SL2 covers intentional attacks using simple means, by attackers with generic skills, low motivation and few resources, which is the profile that fits standard manufacturing operations. The console meets CR 1.1 RE 1, the SL2 enhancement for authentication.

For critical infrastructure that has to meet SL3 or above, talk to UMH about what is possible.

## References

* [OWASP Authentication Cheat Sheet](<https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html>)
* [OWASP Authorization Cheat Sheet](<https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html>)
* [OWASP Session Management Cheat Sheet](<https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html>)
* [NIST SP 800-63B Digital Identity Guidelines, Revision 4](<https://pages.nist.gov/800-63-4/sp800-63b.html>)
* [NIST SP 800-53 Revision 5](<https://csrc.nist.gov/pubs/sp/800/53/r5/upd1/final>)
* [ISA/IEC 62443 Series of Standards](<https://www.isa.org/standards-and-publications/isa-standards/isa-iec-62443-series-of-standards>)
* [IEC 62443-4-2:2019](<https://webstore.iec.ch/en/publication/34421>)
* [BSI IT-Grundschutz-Kompendium, IND.3.2 Fernwartung im industriellen Umfeld (Edition 2023)](<https://www.bsi.bund.de/SharedDocs/Downloads/DE/BSI/Grundschutz/IT-GS-Kompendium_Einzel_PDFs_2023/08_IND_Industrielle_IT/IND_3_2_Fernwartung_im_industriellen_Umfeld_Edition_2023.pdf?__blob=publicationFile&v=3>)
* [BSI-CS 154 Gefährdung durch internetverbundene OT-Systeme](<https://www.allianz-fuer-cybersicherheit.de/SharedDocs/Downloads/Webs/ACS/DE/BSI-CS/BSI-CS_154.pdf?__blob=publicationFile>)
* [NCSC Secure connectivity principles for Operational Technology (OT)](<https://www.ncsc.gov.uk/collection/operational-technology/secure-connectivity>)
* [NIST SP 800-82 Revision 3](<https://csrc.nist.gov/pubs/sp/800/82/r3/final>)
