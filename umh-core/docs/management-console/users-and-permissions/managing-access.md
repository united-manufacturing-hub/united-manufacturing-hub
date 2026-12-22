# Managing Access

## Managing users

With roles per location, any Admin and Account Owner is able to manage users. However, an admin can grant permissions only for locations where they are an admin themselves, which stops anyone from inviting their way to more access than they have.

With one role for the whole company, only the Account Owner can manage users, see [One role for the whole company](roles-reference.md#one-role-for-the-whole-company).

### Inviting a user

1. The admin enters the email address, the role, and the locations it applies to.
2. The console produces an invite link and, separately, a one-time passphrase that only the admin sees.
3. Our identity provider emails the invitation to the address.
4. The admin sends the one-time passphrase to the person through another channel.
5. The person opens the link, signs in, and enters the one-time passphrase.

A one-time passphrase works once.

[Invite a Colleague](invite-a-colleague.md) shows these steps with screenshots and lists fixes for common problems.

{% hint style="info" %}
The one-time passphrase that is displayed to you in the Management Console is generated in your web browser and only accessible to you. We do not generate or store one-time passphrases on our servers. This is by design, so that we can never gain access to your instances or Management Console account.
{% /endhint %}

Both halves are needed on purpose. The link proves the person controls the email address. The one-time passphrase, sent another way, proves the admin meant to invite this particular person, so a forwarded invitation email is not enough to join your company.

An invitation is valid for 7 days. If the person has not accepted it by then, the invite link no longer works, and you need to invite them again to give them access.

## Removing access

| What you do | What happens |
| --- | --- |
| Remove a user | Their session ends immediately and they can no longer sign in |
| Change a user's permissions | Applied while they are signed in, within a few seconds. A user who is offline keeps their previous permissions until they sign in again |
| Remove an instance | The instance can no longer communicate with the console |
| Delete a pending invite | The invite link stops working. If the identity provider cannot revoke the invite, the console shows "The invite could not be deleted" and keeps the invite in the list. Nobody can join through that invite; delete it again to finish |

To take access away straight away, remove the user rather than lowering their role, then invite them again with the permissions you want. What they built stays: their bridges, data models and the users they invited belong to the company, not to them.

Sessions cannot be ended individually yet, so removing the user is the only way to end a session you do not control.
