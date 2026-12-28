# Passwords and Passphrases

The Management Console asks you for up to two secrets: a password and a passphrase. The two sound alike but do different jobs, and only the password can be reset.

In a company linked to its own organization with our identity provider, an invited colleague also enters a one-time passphrase once, during sign-up. See [Invite a Colleague](../users-and-permissions/invite-a-colleague.md).

| Secret | What it is | Can it be reset? |
| --- | --- | --- |
| **Password** | Proves who you are at sign-in. | Yes, except for Community accounts created with a password. See [The password](#the-password). |
| **Passphrase** | Unlocks your access to your instances. | No |

## The password

The password answers "are you allowed to sign in". Enterprise passwords are stored by our identity provider, and you can reset them from the sign-in form. See [Resetting a password](username-and-password.md#resetting-a-password).

Google, LinkedIn, single sign-on and email codes replace the password with another way to prove who you are. With those methods, you have no password to manage.

Community accounts created with a password use that password as their passphrase too. That password cannot be reset. See [Resetting a password](username-and-password.md#resetting-a-password).

## The passphrase

The passphrase unlocks your access to your instances. Behind that access is a permission grant, which the Management Console issues to your account. It is stored encrypted on our servers.

If you join through an invitation, the passphrase you create must be at least 12 characters. The passphrase cannot be reset.

Keep the passphrase somewhere you can find it again, such as your password manager. If you lose it, your access cannot be unlocked again, and we cannot help you recover it. An Account Owner can delete your user and invite you again, see [Joining a Company Through an Invitation Does Not Work](../users-and-permissions/joining-a-company-through-an-invitation-does-not-work.md).

## Sign-in and the passphrase

Proving who you are and unlocking your access to your instances are two separate steps.

An email code involves no password at all, and it does not replace the passphrase.

When end-to-end encryption is on for your company, your browser also uses your permission grant to sign and decrypt the messages between you and your instances. [End-to-End Encryption and Authenticity](../security/end-to-end-encryption.md) explains how.
