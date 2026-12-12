# Sessions

Regardless of which [authentication method](README.md) your account uses, session timeouts apply the same way.

## Session durations

Your session is managed by the Management Console itself, independently of the identity provider.

| Session rule | Value |
| --- | --- |
| Session length | 14 days |
| Ends on | A new sign-in on any device, or removal from the company |

## One session per account

Each account has one active session at a time. When you sign in from another device, the existing session is invalidated and you are signed out of the Management Console everywhere else.

This is intentional. Most work in the Management Console is a one-off change, often to a single umh-core instance. Allowing several sessions at once would let the same account push concurrent, conflicting changes to your umh-core instances.


{% hint style="warning" %}
There is no automatic sign-out after a period of inactivity. A session stays valid for its full length even while you are away. Sign out when you leave your workstation.
{% endhint %}