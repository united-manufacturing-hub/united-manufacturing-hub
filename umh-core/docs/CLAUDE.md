# Documentation Guidelines

These docs are a GitBook space, published at docs.umh.app. Follow GitBook's editing reference for syntax, blocks, `SUMMARY.md` and `.gitbook.yaml`: <https://gitbook.com/docs/skill/write-docs.md>

Write and review pages with the `writing-standards:umh-documentation` skill. It holds the page shapes, readers, linking and evidence rules. This file holds only what is specific to these docs. For usage pages, the shape in [Usage pages](#usage-pages) replaces the skill's feature shape.

## Page types

Each page has one [Diátaxis](https://diataxis.fr/) type: tutorial, how-to, reference or explanation. Getting Started, above both guides, holds the tutorials. The User Guide holds usage pages, how-to guides and troubleshooting. The Deployment Guide holds how-to guides, explanation and the Reference section. A usage page is the one deliberate mix: the explanation and the reference of one component or part, so a reader looks up a part on one page. [Child pages](#child-pages) lists what goes below it.

## Readers

Unless a page says otherwise, its primary reader follows from its guide ([Who we build for](https://engineering.umh.app/product/who-we-build-for.md)). In the User Guide it is the person who works with instances, data and accounts in the Management Console. In the Deployment Guide it is the person who plans, installs, secures, monitors or assesses UMH Core. For Bridges it is the OT team. For Metrics and for the steps on the Docker host it is IT. Those pages open with what they explain and what access the steps need, for example "This page explains how to collect UMH Core metrics with Prometheus. The steps need access to port 8080 on the Docker host."

## Which guide

The menu has two guides, each a page group in `SUMMARY.md`:

- **User Guide** (group slug `usage`): for people who use UMH through the Management Console. They connect external systems, model and browse data, query the Historian and manage accounts.
- **Deployment Guide** (group slug `production`): for IT, security, monitoring and architecture teams. They plan, install, connect, monitor, secure and assess UMH Core.

The first rule that fits places a page:

1. The product as a whole, or a tutorial: above both guides.
2. Using the product: a Management Console screen, card or setting, its data, steps done in the Management Console, or the steps to use a protocol: User Guide.
3. Everything else: Deployment Guide.

Judge a page by what its reader does and where most of its steps run.

- **Troubleshooting**: a symptom in the Management Console or its data goes in the User Guide, below that screen. A cause in the host, the container or the network goes in the Deployment Guide. When a title names both, the cause decides. When the title names only a symptom, the page goes in the User Guide even when the fix runs on the host, such as Container Shows Degraded. A moment such as "after deploying" is not a cause.
- **Security and accounts**: using or configuring sign-in, users, permissions and credentials goes in the User Guide, also when the reader is a security reviewer. How the product is protected goes in the Deployment Guide, the Management Console included.
- **Look-ups**: a look-up about Management Console data, a field you fill in there or a status a card shows, such as Template Variables or CPU Health, sits next to its screen in the User Guide. A look-up about the installation sits in Reference.
- **Protocols**: the User Guide shows how to use a protocol in the Management Console: create a bridge, pick the protocol, fill in the connection, with one example. It links to the [benthos-umh docs](https://docs.umh.app/benthos-umh) for every field and option and for how the protocol works. Each protocol's reference and explanation live only there.

Each section of the User Guide is an item of the Management Console's menu, in its order: Instances, Data Flows, Data Modeling (data models and contracts), Topic Browser. Accounts and Access comes last and is the only section without a menu item. A page sits where its reader uses it in the Management Console: the Historian below Plugins, because an instance gets it as a plugin, and Topics and Messages below Data Modeling. A new plugin goes below Plugins, and a new menu item gets its own section.

A page sits in one guide, and the other guide links to it.

A page's URL follows `SUMMARY.md`: the group slug, the slugs of its parent pages, then its file name (a `README.md` takes its folder's name). Moving a page to the other guide or under another parent changes its URL. Leave the file where it is, move its line in `SUMMARY.md`, and add a redirect from the old URL to the file in `.gitbook.yaml`. Check the old URL against docs.umh.app.

## Where readers get help

The [Get Help](get-help.md) page is the only page that names where readers turn for help: technical support (Enterprise support and the community on Discord), security reports, and commercial requests. Do not restate these routes or their addresses on another page; link to Get Help. A page's own instructions stay on it: what to collect before asking, any safety warning, and the commercial contact of a licensing or billing step, such as the contact form on the billing page.

## Usage pages

The usage pages mirror the instance details page in the Management Console. That page shows one card per component: Agent, Container, Communicator, Data Flows, Redpanda and Topic Browser. Each card has its own usage page. The Data Flows card leads to the Data Flows section, with one page each for Bridges, Stand-alone Flows and Stream Processors. A usage page whose reader works in the Management Console sits in the User Guide. A usage page about the host, the network or monitoring, such as Metrics, sits in the Deployment Guide, and the User Guide links to it.

Subpages follow the component's internal structure in umh-core, the FSMv1 or FSMv2 state machines that run it. The Management Console follows the same structure. For example, a bridge consists of a connection, a read flow and a write flow, and the UI shows each of them. Name a subpage the way the UI names that part. Explain a part that has no subpage through what it does for the user and the metrics it produces.

A component page, such as Bridges, and a part page, such as Read Flow or Write Flow, hold no steps. Some older pages, such as `usage/data-flows/stand-alone-flow.md`, still do. Move their steps when you rework the page, and do not copy their shape. `usage/instances/container/README.md` shows the shape. Leave out any section that doesn't apply, and keep this order:

1. What the component or part is, in the primary reader's words, with no internals.
2. What the Management Console shows: the card and its fields.
3. `## <Name> states`: every state or status the badge can show, one table row each, with what it means. One sentence on what a status means is fine. The steps to fix it go to a troubleshooting page (see [Child pages](#child-pages)).
4. `## <Name> thresholds`: the values at which a state changes, with the value it degrades at and the value it recovers at. Leave the section out when the component has no thresholds. A reference child page that covers one health check in detail, such as CPU Health, links here for the values.
5. The rules of the component or part: what it accepts, what it rejects and how it behaves. Details for IT or support go last in this section.
6. `## Reference`, the last section of the page, with these subsections. Only a short list of next steps may follow it.
   - `### Configuration`: the `config.yaml` keys and environment variables. For each, give the default and whether a change needs a restart or a new container (`docker restart` keeps the old environment).
   - `### Metrics`: every series the component or part reports, in a table with its name, type and what it reports, then one or two alert queries and a link to where the series are defined in code. Take the list from the code and check it against the `/metrics` output of a running instance. Link to the "Read the metrics" section of `usage/instances/agent/metrics.md` with a path relative to the current page. The Metrics page sits in the Deployment Guide, so this link crosses guides. Explain the frameworks, the standard series every framework component reports, the `exported_instance` rename, Benthos and the `-1` sub-state once, on the agent Metrics page, and link there.

Define a concept by its purpose, such as "a stream processor reads from the UNS and publishes to the UNS". State a current limit once, on the page of the component that has it, and link there from other pages. Do not mention planned features.

Do not describe known defects on any page. Add the docs update to the ticket that fixes them.

Document what the reader cannot work out alone. State a general rule with the reason behind it instead of listing every case, and leave out what follows from it.

### Child pages

- Steps live in a guide, a child of the part the steps change. A guide that changes several parts, such as creating a bridge, is a child of the component. When most of the steps run on the host, the network or the monitoring system, the guide sits in the Deployment Guide, such as Enable CPU Pressure Stats, and the User Guide page links to it.
- A troubleshooting page is a child of the page whose screen shows the symptom. When its title names a cause in the host, the container or the network, such as Instance Stays Offline Behind a Corporate Firewall, it sits in the Deployment Guide, below the page that covers the cause, and the page with the symptom links to it.
- A reference child page holds the detail of one part of the page above it that is too long for that page, such as CPU Health below Container. Detail that serves planning or the whole installation, such as Historian Sizing, sits in the Deployment Guide instead. It follows the same rules as a usage page: no steps and no reasoning about why the design is the way it is.
- The title tells the kind of page, because the sidebar's group headings name the two guides, not kinds of page: a noun is something to understand or look up ("Write Flow", "CPU Health"), an imperative is something to do ("Set Up a Write Flow"), a symptom is something that went wrong ("Bridges Do Not Start").
- Order the children: the guide that creates the whole component, then each part or reference page followed by its guide, then other guides, then further explanations, then troubleshooting.

## Images

Add an image as a Markdown image, `![alt text](path)`, not as an HTML `<figure>`. The alt text says what the screenshot shows. GitBook shows a Markdown image at the full width of the page, so a screenshot of a small UI element includes enough of the screen around it to read well at that width.

## Config snippets

`config.yaml` is parsed strictly: one unknown key rejects the whole file. A few keys are silently ignored in the wrong place instead, such as `debug_level` inside `protocolConverterServiceConfig`. Check every snippet against the structs in `umh-core/pkg/config` on `staging`.

## Terms

Use one word per concept on every page. Literal UI labels, error messages, YAML keys and code identifiers stay as they are, even when they use a word the table replaces. Quote them as labels or code, and use the table's term in the prose around them.

### Bridges and flows

<!-- vale off -->

| Concept | Use | Instead of |
|---|---|---|
| What a bridge talks to | **external system**; **device** only when it is hardware, such as a PLC or a sensor | connection, destination, target, data source, endpoint |
| The reachability check | **connection** for what the Management Console shows; **connection probe** for what umh-core does (a probe that checks whether the external system is reachable, and its states) | connection check, health check, liveness check, network probe, nmap; never the external system itself |
| Direction | a flow is named after what it does **at the external system**: a read flow reads from it, a write flow writes to it | brings, sends, pushes, pulls, ingests, forwards |
| Picking UNS topics | the write flow **subscribes to** topics | receives |
| A regular expression over topics | **topic pattern**; a **topic** is one concrete UNS topic | "a topic is a regular expression" |
| Location | **bridge location** = instance location plus the bridge's levels | agent location; mixing Level and Location |

<!-- vale on -->

### Data modeling

<!-- vale off -->

| Concept | Use | Instead of |
|---|---|---|
| Which values a field of a data model accepts, such as `timeseries-number` | **data type** | payload shape; `config.yaml` and error messages still say it, so quote those as code |
| How a message is built: time-series or relational | **message format** | payload format, payload shape |

<!-- vale on -->

### Product features and paths

<!-- vale off -->

| Concept | Use | Instead of |
|---|---|---|
| The one way UMH Core intends for a job, which we keep building on | **product feature** | — |
| A product feature we are still finishing | **early access feature** | preview, beta |
| A way to do a job that no product feature covers, or that we keep after a feature took over, and that we committed to keep | **supported path** | workaround |
| A way that works today and that we have not committed to keep | **provisional path** | workaround, temporary solution |

<!-- vale on -->

[Support Status of Features](product-features-and-supported-paths.md) defines these terms for readers, and is the only page that does. Describe a provisional path on another page only with a good reason: readers need it for a job that no product feature or supported path does yet, such as relational data while data contracts for it are not finished. Call it a provisional path there, link the term to the page, and say what to move to if a supported path exists. "Fallback" has no rule, because it is correct in Emergency Access and in "the FSMv1 fallback is gone". Do not use it to name a path.

Every page that names a component or a part of one states its status, because a reader cannot tell an unlabelled page from one nobody has got to yet. A guide or a troubleshooting page below it has the component's status and does not state it. The one page without a status is `usage/instances/plugins.md`: whether the plugin mechanism itself is early access is a product decision nobody has made, so leave it unlabelled until someone does.

- A product feature gets one plain sentence after the opening prose, such as "Bridges are a [product feature](../../product-features-and-supported-paths.md)." It gets no hint block, because a product feature needs no warning.
- A supported path or an early access feature gets a `{% hint style="info" %}` block with a bold lead, because each one changes what a reader should build on. Follow the shape `usage/instances/container/memory-health.md` already uses. A supported path the Management Console shows also says that it appears only when **Advanced mode** is on.
- An early access notice says how to switch the feature on: the switch under **Settings**, **Early Access Features** for the Management Console, the field in the config file or the environment variable for UMH Core.

An early access notice is the exception to the rule for child pages: it repeats on every page of the feature, guides and troubleshooting pages included, because a reader who arrives from search never passes the parent page.

### Checks

<!-- vale off -->

| Concept | Use | Instead of |
|---|---|---|
| An action an authenticated user carries out although the system's check on it failed. The check keeps running, and the system keeps reporting that the state is wrong | **forced action** | escape hatch |
| A setting that turns a check off, so data keeps flowing while the problem is fixed. Whatever it guards shows as degraded while it is in place | **emergency setting** | escape hatch |

<!-- vale on -->

**Save Anyway** in the Management Console is a forced action, not an emergency setting. The page that documents a check documents its emergency setting.

The words in the table that are wrong in every context, and the direction words, are also [Vale](https://vale.sh) rules in `.vale/styles/UMH/`. Change the table and the rules together. To check your pages, run `make docs-lint` from `umh-core`. It runs Vale in Docker. CI adds the same warnings to a pull request, on the lines it adds. Vale flags the direction words, such as sends or receives, only right after a bridge or a flow. Words that are right in some contexts, such as device, endpoint or connection, have no rule. Check them in review.

- The read flow publishes what it reads to the UNS, and the write flow writes to the external system what it subscribed to. "Reads from the PLC" and "writes to the MES" need no direction words.
- **Instance location** is `agent.location` in `config.yaml`, or the `LOCATION_<n>` environment variables. The bridge's levels are `protocolConverterServiceConfig.location`, set in the **Level _n_** fields of the bridge. They extend the instance location and do not overwrite its levels. A **location path** is the dotted form of a location, such as `acme.cologne.packaging`, and the value of `{{ .location_path }}`.
- **Destination** and **Output** are two words on purpose. Destination is the visual layer: the **Destination** card of a write flow and the `destination:` key. Input, processing and output are the Redpanda Connect layer, which a user edits in code mode and in Benthos YAML. Do not use one for the other.
- "Connection" also keeps its network meaning, for example a TCP connection, a database connection or the connection to the Management Console. Only the thing at the other end of it is the external system.
- "Device model" is a data modeling term and stays.

### Access

- **Permission grant**: what the Management Console issues so that a user or an instance can access instances. Never call it a certificate. "Certificate" means TLS only. The one exception is [Permission Grants](management-console/security/end-to-end-encryption-permission-grants.md), which translates our terms into X.509 terms for cryptographers and compares a permission grant with a TLS certificate. Describe what the user sees on screen: "permission grant" or "unlocks access to your X".
