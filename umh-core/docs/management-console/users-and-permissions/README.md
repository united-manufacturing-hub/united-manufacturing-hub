# Users and Permissions

What you may do inside a company depends on the role you hold and where in the company you hold it. Users and instances both have roles.

## How to determine your permission setup

{% hint style="warning" %}
User and Permission Management is part of the **Enterprise Plan**. If you're using the Community Plan, your account can only have one user, which is automatically the [Account Owner](roles-reference.md).
{% endhint %}

The Management Console has two permission setups, and which one you have depends on your company. Open the account menu, click **Settings**, select the **Permissions** tab, and compare what you see:

- **One role for the whole company.** **Current Role** names a single role, for example `Account Owner`, and a matrix below it ticks off the permission groups that role covers.
- **Roles per location.** Your roles are listed against locations, so you can hold one role at one part of the company and a different role at another.

Role capabilities for both setups are in the [Roles Reference](roles-reference.md). Locations, roles and how permissions inherit are covered in [Location-Based Permissions](location-based-permissions.md), and inviting, changing and removing people in [Managing Access](managing-access.md).

UMH moves a company from one setup to the other. To ask for that, see [Get Help](../../get-help.md).

### Where these roles apply

Your role governs what you can do in the Management Console itself, such as deleting instances. The Management Console does not check your role before it passes an action on to an instance.

`umh-core` connects to the Management Console through its `AUTH_TOKEN`, and can also run locally. For how instances connect and authenticate, see [Access Control and Authentication](../../production/security/umh-core/security-controls.md#c3-access-control-and-authentication).
