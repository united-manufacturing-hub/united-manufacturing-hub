# Accounts and Access

This section covers signing in to the Management Console, the users of your company and what they may do, and billing.

The Management Console at [management.umh.app](https://management.umh.app) is where you create UMH Core instances, configure what they do, and decide who in your company may change it. UMH Core itself runs on your own hardware. The console is the account layer around it.

## How it works together with UMH Core

```mermaid
flowchart LR
    subgraph MC["Management Console (cloud)"]
        ACC["Account, organization, users, licence"]
        CFG["Instance configuration"]
        STAT["Status, logs, metrics, topics"]
    end
    subgraph Site["Your site"]
        CORE["UMH Core (container)"] --> UNS["Unified Namespace<br/>(your data)"]
    end
    CFG -- pull --> CORE
    CORE -- push --> STAT
```

An instance registers itself once, using a token you generate in the console. After that, configuration travels down and status travels up:

- You edit a bridge in the console, the console queues the change, and the instance picks it up on its own schedule.
- The instance reports health, logs, metrics, and the topic data behind the [Topic Browser](../usage/unified-namespace/topic-browser.md).

The instance opens outbound HTTPS to `management.umh.app`, and by default nothing listens for connections from the internet, see [Deployment Model](../production/security/umh-core/security-controls.md#deployment-model-edge-only-architecture). UMH Core itself runs without that connection. Only the Management Console needs it. An air-gapped instance is configured through `config.yaml` on the host instead.

## Signing in

1. Go to [management.umh.app](https://management.umh.app) and enter your email address.
2. Complete the sign-in method your company uses. Which one you get depends on your account and your plan, see [Sign In](authentication/README.md).
3. Create an instance, or open one that a colleague already created.

![Login Screen](./images/login-screen.png)

## What you manage here

| Area | Where |
| --- | --- |
| Instances | [Instances](../usage/instances/README.md) |
| Bridges and other flows | [Data Flows](../usage/data-flows/README.md) |
| Topics | [Unified Namespace](../usage/unified-namespace/README.md) |
| Data models | [Data Modeling](../usage/data-modeling/README.md) |
| Sign-in methods | [Sign In](authentication/README.md) |
| Roles, locations, emergency access | [Users and Permissions](users-and-permissions/README.md) |
| Plans and billing | [Billing and Plans](billing-and-plans/README.md) |
| Threat model, responsibilities, compliance | [Management Console Security](security/README.md) |

Companies, membership, licences and editions are not documented yet. For questions about them in the meantime, see [Get Help](../get-help.md).

Everything you build with the console is documented in the other sections of the User Guide, because it works the same whether you configure it in the console or by editing the instance's config file.

## Account and settings

Open the account menu at the bottom of the sidebar, then **Settings**, for three tabs:

- **Account** shows your name, email, company, and licence state.
- **Settings** holds **Advanced Mode**, which reveals options for power users, and **Early Access Features**, which switches on features that are still being finished. Early access features can change or break without notice. 
- **Permissions** (only available for Enterprise) shows your current role and what it allows, see [Users and Permissions](users-and-permissions/README.md).
