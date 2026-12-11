# Roles Reference

Roles are not the same in every account. Work out which setup you have in [Users and Permissions](README.md) first, then read the matching section below. There is deliberately no combined table.

## Roles per location

Three roles apply at the locations a user or instance is assigned to.

| Role | What it allows |
| --- | --- |
| Account Owner | Everything Admin allows, at every location. The Account Owner cannot be demoted, see [Emergency Access](fallback-access.md) |
| Admin | Everything Editor allows, plus creating, updating and deleting instances, and inviting users at the locations where they are an admin. In a company with [one role for the whole company](#one-role-for-the-whole-company), only the Account Owner can invite and manage users. See [Managing users](managing-access.md#managing-users) |
| Editor | Create and modify resources, such as bridges and data models. Cannot manage users or instances. |
| Viewer | Read-only. See resources and their state, change nothing |

In addition to setting roles, user access is set on a per-location basis, at the granting person's desired location granularity. Exceptions set at a lower location override what is inherited, see [Permission inheritance](location-based-permissions.md#permission-inheritance).

These capabilities apply in the Management Console. They do not apply on an `umh-core` instance, which does not check the role behind a request, see [Where these roles apply](README.md#where-these-roles-apply). The Management Console ensures that a user is allowed to talk to an instance instead. 

## One role for the whole company

Here your role is not tied to a location. **Current Role** on the **Permissions** tab names it, and the permission matrix underneath shows which groups of actions it covers:

| Permission group | Covers |
| --- | --- |
| Get actions | Read-only operations for viewing resources and states |
| Edit actions | Operations that modify existing resources |
| Delete actions | Operations that remove resources |
| Deploy actions | Operations for deploying new resources |
| Test actions | Operations for testing configurations |
| System actions | System-level operations |
| Company actions | Company-level operations |

Expand a group in the matrix to see the individual actions in it. The matrix is generated from the role you hold, so it is the list for your own account rather than a general one. Like the roles above, it covers the console only, see [Where these roles apply](README.md#where-these-roles-apply).

In this setup, only the Account Owner can invite and manage users: invite them, see who belongs to the company, change their permissions and remove them. The Management Console refuses these actions for every other user, Admins included. See [Managing users](managing-access.md#managing-users).
