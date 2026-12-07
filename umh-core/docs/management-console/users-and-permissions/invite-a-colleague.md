# Invite a Colleague

This page shows how an Account Owner invites a colleague to the Management Console and how the colleague joins the company.

## For the Account Owner: inviting a colleague

![Account Owner: invite a colleague in three steps](../images/invite-colleague-account-owner-steps.png)

1. Open User Management and select **Invite user**. Fill out the form and click **Add user**.
2. The dialog shows the one-time passphrase. It is displayed only **once**, so copy it before you close the dialog.
3. Share the one-time passphrase with your colleague. For additional security, use a channel other than email, such as your company chat or a text message. Your colleague receives the invitation email automatically and follows the [steps below](#for-the-invited-colleague-signing-up).

## For the invited colleague: signing up

Create your account through the invitation link in the email. Signing up directly on [management.umh.app](https://management.umh.app) creates a separate company instead of joining your colleague's company.

![Invited colleague: sign up in six steps](../images/invite-colleague-invitee-steps.png)

1. Open the email titled "You've been invited to join \<your company>'s UMH Management Console account" and select **Accept Invitation**.
2. On the account creation page, set your **Password**.
3. Enter the one-time passphrase from your Account Owner in **One-Time Passphrase**, and create your own passphrase in **Create Passphrase** and **Confirm Passphrase**. Your own passphrase replaces the one-time passphrase.
   * **Passphrase or password?** The passphrase unlocks your data, and the password signs you in. They are two separate secrets. See [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).
4. If the Management Console asks you to choose an account, select your company. This choice can appear at every sign-in.
5. Enter your passphrase and click **Unlock Data**.

## Troubleshooting

Signing up involves three secrets:

| Secret | Who creates it | When you need it |
| --- | --- | --- |
| [One-time passphrase](managing-access.md#inviting-a-user) | The Account Owner, when sending the invitation | Once, during sign-up |
| [Password](../authentication/passwords-and-passphrases.md#the-password) | The invited colleague, on the invitation page | At every sign-in |
| [Passphrase](../authentication/passwords-and-passphrases.md#the-passphrase) | The invited colleague, during sign-up | At every sign-in, to unlock your data |

| Problem | Solution |
| --- | --- |
| A page asks for a **Company** name | This page belongs to a sign-up without an invitation. Select **Cancel and sign out**, then open the invitation link from the email. On the invitation page, select **Log in** and sign in with the password you already set. |
| "Something went wrong, please try again later" on the password page | An account with this email address already exists. Select **Log in** below the **Continue** button and sign in with your existing password. |
| "Sign-in failed" with "invitation not found or already used" | The invitation was replaced by a newer one, deleted, or is older than 7 days. Use the newest invitation email, or ask your Account Owner for a new invitation. |
| The invitation link opens a different account | Another account is signed in to this browser. Open the invitation link in a private browser window. |
| You received several invitation emails | Use the newest email and the newest one-time passphrase. |
| You forgot your passphrase | The Account Owner removes your user and sends a new invitation. On the invitation page, select **Log in**. Everything you created stays with the company. |

### Sending a new invitation

An invitation is valid for 7 days. To send a new one, delete the old invitation in the **Invites** tab, then create a new invitation.
