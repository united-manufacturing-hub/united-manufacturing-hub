# Managing Access

## Managing users

With roles per location, Admins and the Account Owner can manage users.

With one role for the whole company, only the Account Owner can manage users, see [One role for the whole company](roles-reference.md#one-role-for-the-whole-company).

### Inviting a user

Inviting a user needs an active license.

1. The admin opens **User Management** in the account menu at the bottom of the sidebar, clicks **Invite user**, and enters the email address, the role, and the locations it applies to. The form accepts the locations where the admin is an admin themselves, and shows "You cannot grant access to this location." for any other.
2. The console creates the invitation. What happens next depends on whether the company is linked to its own organization with our identity provider, see [Which company you sign in to](../authentication/README.md#which-company-you-sign-in-to).
   - In a linked company, our identity provider emails the sign-in instructions to the address. The console shows a one-time passphrase. The admin sends it to the person through another channel, and the person enters it during sign-up. It is not the person's own [passphrase](../authentication/passwords-and-passphrases.md#the-passphrase), which they create in the same step.
   - In a company that is not linked, the console shows an invite link. The admin sends it to the person, who opens it to finish their sign-up.

For a linked company, [Invite a Colleague](invite-a-colleague.md) shows these steps with screenshots and lists fixes for common problems.

An invitation is valid for 7 days. If the person has not accepted it by then, the invite link no longer works, and you need to invite them again to give them access.

## Removing access

| What you do | What happens |
| --- | --- |
| Delete a user | They can no longer sign in. A browser they already have open loses access at its next request to the console, because every request is checked against the account |
| Change a user's permissions | Applied when their browser next checks for changes, while they are signed in. A user who is signed out gets the change at their next sign-in |
| Delete an instance | The instance can no longer communicate with the console |
| Delete a pending invite | The invitation stops working. If the identity provider cannot revoke the invite, the console shows "The invite could not be deleted" and keeps the invite in the list. Nobody can join through that invite; delete it again to finish |

To take access away straight away, delete the user rather than lowering their role, then invite them again with the permissions you want. What they built stays: their bridges, data models and the users they invited belong to the company, not to them.

Deleting the user is the only way to end another user's session.
