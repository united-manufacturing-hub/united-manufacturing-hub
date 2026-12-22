# Sessions

After you sign in, the Management Console manages your session itself, whichever [authentication method](README.md) your account uses.

## Session length

A session lasts 14 days from when the Management Console last issued it.

## One session per account

Each account has one active session at a time. When you sign in from another device, the existing session is invalidated and you are signed out of the Management Console everywhere else.

This is intentional. Most work in the Management Console is a one-off change, often to a single umh-core instance. Allowing several sessions at once would let the same account push concurrent, conflicting changes to your umh-core instances.

{% hint style="warning" %}
There is no automatic sign-out after a period of inactivity. A session stays valid for its full length even while you are away. Sign out when you leave your workstation: open the account menu at the bottom of the sidebar and click **Logout**.
{% endhint %}