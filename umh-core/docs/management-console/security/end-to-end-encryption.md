# End-to-End Encryption and Authenticity

UMH consists of two parts.

Your data infrastructure runs where you [deploy it](../../production/deployment/README.md), in the plant or in your own cloud. Each UMH Core you run there is an instance. Your configuration and your process data, including tags, historian rows and the dashboards you build on them, stay in your own infrastructure.

The Management Console lets you monitor, configure and update all of your UMH Core instances from your browser. It runs in our cloud, where it relays messages between your browser and your instances. Those messages are end-to-end encrypted, for monitoring as well as for configuration. Your browser signs and encrypts each message to the instance. Therefore our relay, and we at UMH, cannot read it, though we do see who is talking to whom and when, see [What our servers see](#what-our-servers-see).

Both the encryption and the authentication use your [permission grant](../authentication/passwords-and-passphrases.md). How that works is described further below. The permission grant is stored locked on our servers. Your [passphrase](../authentication/passwords-and-passphrases.md) is the only thing that unlocks it. The passphrase never leaves your browser, so we cannot unlock the permission grant, and therefore cannot sign or encrypt messages to your instances.

This is why the Management Console asks you for a password and a passphrase. The password proves who you are at sign-in. Google, LinkedIn, single sign-on and email codes can replace it. The passphrase unlocks your permission grant.

## What UMH can and cannot do

An instance acts on a change only when it can verify who sent it. UMH cannot produce a change your instances will accept. Neither can anyone who takes over our servers. How that works is described in [Protocol](end-to-end-encryption-protocol.md).

Every connection to UMH uses TLS, the encryption behind HTTPS, which protects a message while it travels. TLS ends at our servers, because a server has to read a request to answer it. End-to-end encryption is applied before that, so our servers forward your messages still encrypted.

UMH uses an outbound-only connection model: instances connect outwards to UMH, and UMH does not connect inwards. No service on an instance is designed to listen for connections from the internet. See [Network and Connections](../../production/security/umh-core/network-configuration.md).

Your instances do not wait on the Management Console to do their work. It queues configuration changes, and instances pull them on their own schedule. umh-core also runs with no connection to the Management Console at all: it starts and supervises its flows as usual, and you configure it through `config.yaml` on the host instead.

## What our servers see

Our servers route on who sent a message, which instance it is for, and what kind of message it is, so those fields travel in the clear. Sizes and timing are visible for the same reason, and nothing is padded to disguise them.

| What our servers see | What they do not see |
| --- | --- |
| Which user is talking to which instance | The content of any message, including the commands you send and the answers that come back |
| When a message was sent, and how large it was | The keys that would open any of it |
| Which kind of message it is | Your passphrase |

A message waits in a queue until the other end collects it, and it stays encrypted the whole time. So we cannot tell you which command you ran on an instance last Tuesday, or what it returned.

## What OT security guidance asks for

OT security guidance does not tell a plant to have no internet connection. It tells a plant that its control components must not be reachable from the internet, and that the connections which remain must be segmented and controlled. BSI's IT-Grundschutz goes further and states a preference for the direction UMH uses: external remote maintenance should be established from the inside outwards (IND.3.2.A8). The UK's National Cyber Security Centre states it as a rule rather than a preference: all connections with the OT environment should be initiated as outbound connections from within that environment. BSI-CS 154 gives, as an example of a connection worth permitting, a device whose only outbound connection goes to "einen Cloud-Endpunkt bzw. einen Rendezvous-Server, über den der Fernwartungszugriff vermittelt wird": a cloud endpoint or rendezvous server that brokers remote access.

The same document names the risk that comes with such a channel. Outbound connections, it says, are often permitted wholesale, and it is precisely through them that compromised systems can be remotely controlled. That is the risk this page is about, and the signature check is the answer to it.

IEC 62443-3-3 takes the same position for control systems generally. Its SR 1.13 asks for the capability to monitor and control access over untrusted networks rather than to forbid it, and SR 5.1 asks for logical segmentation; outright isolation of critical networks appears only in that requirement's third enhancement, at the highest of the four security levels.

Outside Germany the property has a name. NIST's control catalogue carries AC-17(10), "Authenticate Remote Commands", which SP 800-82 adds to the moderate and high baselines for operational technology. It asks for mechanisms that let a system "execute only authorized commands, and reject unauthorized commands", and names cryptographic mechanisms as one way to meet it. That is the property a signature check provides.

Two things this does not claim. Guidance on remote maintenance also asks that sessions be opened on demand, authorised internally and confirmed by the operator, with logs kept on the operator's side; UMH's connection is continuous and does not work that way. And the guidance is addressed to plant operators, not to vendors: meeting your obligations is your assessment to make, not ours to assert.

## Learn more

[Protocol](end-to-end-encryption-protocol.md) describes how the encryption and the signing work.

[Threat Model: End-to-End Encryption and Authenticity](end-to-end-encryption-threat-model.md) takes each kind of attacker in turn and says what they could do and whether we stop them.
