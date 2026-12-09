# Managing Access

## Managing users

With roles per location, any Admin and Account Owner is able to manage users. However, an admin can grant permissions only for locations where they are an admin themselves, which stops anyone from inviting their way to more access than they have.

With one role for the whole company, only the Account Owner can manage users, see [One role for the whole company](roles-reference.md#one-role-for-the-whole-company).

### Inviting a user

1. The admin enters the email address, the role, and the locations it applies to.
2. The console produces an invite link and, separately, an invite key that only the admin sees.
3. Our identity provider emails the invitation to the address.
4. The admin sends the invite key to the person through another channel.
5. The person opens the link, signs in, and enters the invite key.

An invite key works once.

{% hint style="info" %}
The invite key that is displayed to you in the Management Console is generated in your web browser and only accessible to you. We do not generate or store invite keys on our servers. This is by design, so that we can never gain access to your instances or Management Console account.
{% endhint %}

Both halves are needed on purpose. The link proves the person controls the email address. The key, sent another way, proves the admin meant to invite this particular person, so a forwarded invitation email is not enough to join your company.

## Removing access

| What you do | What happens |
| --- | --- |
| Remove a user | They can no longer sign in. A browser they already have open loses access at its next request to the console, because every request is checked against the account |
| Change a user's permissions | Applied while they are signed in. A user who is offline keeps their previous permissions until they sign in again. For how soon a change takes effect, see [Compliance](../security/compliance.md#authorization) |
| Remove an instance | The instance can no longer communicate with the console |
| Delete a pending invite | The invite link stops working. If the identity provider cannot revoke the invite, the console shows "The invite could not be deleted" and keeps the invite in the list. Nobody can join through that invite; delete it again to finish |

To take access away straight away, remove the user rather than lowering their role, then invite them again with the permissions you want. What they built stays: their bridges, data models and the users they invited belong to the company, not to them.

Sessions cannot be ended individually yet, so removing the user is the only way to end a session you do not control.
