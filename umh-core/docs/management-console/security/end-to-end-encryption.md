# End-to-End Encryption and Authenticity

In most cloud software the backend holds your data. The server stores it, reads it to answer requests, and sends your browser a view of it. The Management Console does not work that way, and almost everything else on this page follows from that.

Your instances run on your own hardware. They hold your configuration and your process data. The Console relays messages between your browser and those instances: it routes them, it does not read them, and it cannot write one your instances will act on.

## What UMH can and cannot do to your instances

An instance acts on a command only when that command carries a signature it can verify against your company's trust anchor. That second property is authenticity: your instance can tell who a message came from, not just that it arrived unaltered. The trust anchor is created in the browser of the person who registers the company, and UMH never holds the key that signs permission grants under it. So UMH cannot produce a command your instances will accept, and neither can anyone who takes over UMH's servers. What an attacker who took over our servers could still do, through the browser code we serve you, is set out in the [threat model](end-to-end-encryption-threat-model.md).

UMH uses an outbound-only connection model: instances connect outwards to UMH, and UMH does not connect inwards. No service on an instance is designed to listen for connections from the internet. See [Network and Connections](../../production/security/umh-core/network-configuration.md).

Your instances do not wait on the Console to do their work. It queues configuration changes, and instances pull them on their own schedule. umh-core also runs with no connection to the Console at all: it starts and supervises its flows as usual, and you configure it through `config.yaml` on the host instead.

## What OT security guidance asks for

OT security guidance does not tell a plant to have no internet connection. It tells a plant that its control components must not be reachable from the internet, and that the connections which remain must be segmented and controlled. BSI's IT-Grundschutz goes further and states a preference for the direction UMH uses: external remote maintenance should be established from the inside outwards (IND.3.2.A8). The UK’s National Cyber Security Centre states it as a rule rather than a preference: all connections with the OT environment should be initiated as outbound connections from within that environment. BSI-CS 154 gives, as an example of a connection worth permitting, a device whose only outbound connection goes to "einen Cloud-Endpunkt bzw. einen Rendezvous-Server, über den der Fernwartungszugriff vermittelt wird": a cloud endpoint or rendezvous server that brokers remote access.

The same document names the risk that comes with such a channel. Outbound connections, it says, are often permitted wholesale, and it is precisely through them that compromised systems can be remotely controlled.

That is the risk this page is about, and the signature check above is the answer to it. An outbound connection to a broker is only as safe as the broker's inability to use it, and holding the far end of ours does not let anyone drive your instances.

IEC 62443-3-3 takes the same position for control systems generally. Its SR 1.13 asks for the capability to monitor and control access over untrusted networks rather than to forbid it, and SR 5.1 asks for logical segmentation; outright isolation of critical networks appears only in that requirement's third enhancement, at the highest of the four security levels.

Outside Germany the property has a name. NIST's control catalogue carries AC-17(10), "Authenticate Remote Commands", which SP 800-82 adds to the moderate and high baselines for operational technology. It asks for mechanisms that let a system "execute only authorized commands, and reject unauthorized commands", and names cryptographic mechanisms as one way to meet it. That is the property a signature check provides.

Two things this does not claim. Guidance on remote maintenance also asks that sessions be opened on demand, authorised internally and confirmed by the operator, with logs kept on the operator's side; UMH's connection is continuous and does not work that way. And the guidance is addressed to plant operators, not to vendors: meeting your obligations is your assessment to make, not ours to assert.

## What TLS does, and where it stops

Every connection to UMH uses TLS, the encryption behind HTTPS. It protects a message while it travels, so nobody on the network in between can read it.

TLS ends where the connection ends. Your traffic reaches our servers and is decrypted there, because a server has to read a request to answer it. Anything protected only by TLS can be read at the servers it arrives at, including ours.

End-to-end encryption is applied before that. A message is encrypted at one end, in your browser or on your instance, and decrypted only at the other. Our servers forward it still encrypted. The keys that would open it are generated on your devices and never sent to us.

For the algorithms both layers use, see [Cryptography](../../reference/cryptography.md).

## What our servers see

Our servers see which user is talking to which instance, when, and how much. They need that to deliver anything at all: a message is routed on who sent it, which instance it is for, and what kind of message it is, so those fields travel in the clear. Sizes and timing are visible for the same reason, and nothing is padded to disguise them.

| What our servers see | What they do not see |
| --- | --- |
| Which user is talking to which instance | The content of any message |
| When a message was sent, and how large it was | The commands you send, or the answers that come back |
| Which kind of message it is | The keys that would open any of it |

A message waits in a queue until the other end collects it, and it stays encrypted the whole time it waits. We cannot tell you which command you ran on an instance last Tuesday, or what it returned, because we never held it in a form we could read.

## Which traffic this covers

This page is about the management traffic between your browser and your instances: configuration, commands, and the status your instances report back.

It is not about your process data. Tags, historian rows and the dashboards you build on them stay in your own infrastructure and never reach UMH at all. How that data is segmented inside your plant is yours to design, and encryption here does not change it.

## Your passphrase

The key that opens your messages is locked with your passphrase, and your passphrase never leaves your device. That is what keeps us out.

It also means we cannot reset it. A passphrase we could reset would be a passphrase we could use. See [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).

## Who it protects you against

[Threat Model: End-to-End Encryption](end-to-end-encryption-threat-model.md) takes each kind of attacker in turn and says what they could do and whether we stop them.
