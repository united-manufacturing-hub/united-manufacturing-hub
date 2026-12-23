# Email Code

An email code lets you sign in without a password. You enter your email address. Our identity provider emails you a code. You type that code into the sign-in screen.

## Who this applies to

The email code is the default for Community accounts.

Enterprise accounts use a different method. They sign in through the [default connection](README.md#which-company-you-sign-in-to) their company picked. Without the [single sign-on add-on](enterprise-sso.md), that connection is username and password.

Some older Community accounts still use a username and password. When you enter such an email address, the console sends you to that older login instead. See [Username and Password](username-and-password.md).

## Signing in

1. Open the Management Console and enter your email address.
2. Choose to receive a code by email. Our identity provider sends an email containing your verification code.
3. Enter the code in the sign-in screen that is still open in your browser. If you cannot read that inbox, use another sign-in method.
4. Enter your passphrase. Signing in proves who you are; the passphrase unlocks your access to your instances, and the email code does not replace it. See [Sign-in and the passphrase](passwords-and-passphrases.md#sign-in-and-the-passphrase).

The first time you sign in with an email address that has no account yet, the console asks you to complete your profile before it asks for a passphrase.

Signing in on another device signs you out everywhere else, see [Sessions](sessions.md). If you receive a code you did not request, see [Get Help](../../get-help.md).
