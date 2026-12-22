# Invite a Colleague

This page shows how an Account Owner invites a colleague to the Management Console and how the colleague joins the company.

These steps apply to a company linked to its own organization with our identity provider, see [Which company you sign in to](../authentication/README.md#which-company-you-sign-in-to). In a company that is not linked, no invitation email is sent: the console shows an invite link, which you send to your colleague, see [Inviting a user](managing-access.md#inviting-a-user).

Inviting colleagues requires the Enterprise plan. See [Plan Comparison](../billing-and-plans/plan-comparison.md).

## For the Account Owner: inviting a colleague

1. Open User Management and select **Invite user**. Fill out the form and click **Add user**.

   ![Invite user dialog with the form filled in](../../generated/invite-colleague-invite-form.png)

2. The dialog shows the one-time passphrase. It is displayed only **once**, so copy it before you close the dialog.

   ![Invite created dialog showing the one-time passphrase](../../generated/invite-colleague-one-time-passphrase.png)

3. Share the one-time passphrase with your colleague. Your colleague receives the invitation email automatically and follows the [steps below](#for-the-invited-colleague-signing-up).

## For the invited colleague: signing up

Create your account through the invitation link in the email. Signing up directly on [management.umh.app](https://management.umh.app) creates a separate company instead of joining your colleague's company.

1. Open the email titled "You've been invited to join \<your company>'s UMH Management Console account" and select **Accept Invitation**.
2. On the account creation page, set your **Password**. If your company signs in with single sign-on, sign in with your company account instead.
3. Enter the one-time passphrase from your Account Owner in **One-Time Passphrase**, and create your own passphrase in **Create Passphrase** and **Confirm Passphrase**. Your own passphrase replaces the one-time passphrase.
   * **Passphrase or password?** The passphrase unlocks your data, and the password signs you in. They are two separate secrets. See [Passwords and Passphrases](../authentication/passwords-and-passphrases.md).

   ![Complete Your Sign Up page with the one-time passphrase and the new passphrase filled in](../../generated/invite-colleague-complete-sign-up.png)

4. If the Management Console asks you to choose an account, select your company. This choice can appear at every sign-in.
5. Enter your passphrase and click **Unlock Data**.

   ![Unlock Your Data page](../../generated/invite-colleague-unlock.png)

If a step does not work, see [Joining a Company Through an Invitation Does Not Work](joining-a-company-through-an-invitation-does-not-work.md).
