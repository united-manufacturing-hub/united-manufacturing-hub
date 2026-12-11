# Instances

An instance is a running UMH Core container: a single Docker container that hosts your Unified Namespace, your bridges and your flows. Each instance has a location path like `enterprise.site.area.line`, which decides where its data appears in the Unified Namespace. The Instance UUID identifies the instance.

Instances are a [product feature](../../product-features-and-supported-paths.md).

## The instance list

**Instances** lists every instance you can access, one row each:

![The instance list with one UMH Core instance](./images/instance-list.png)

The Management Console receives data only from the instances in the **instance filter**. Open it with the **Filter instances** button in the header. The button shows the name of the selected instance, or how many instances are selected. Select instances one by one, or select all. The **All** menu next to the search field is a different control: it only hides rows of the list.

| Column | Shows |
|---|---|
| Status | **Active**, **Neutral**, **Degraded** or **Offline**. Hover over it to see why an instance is not active. An instance outside the instance filter shows **Not in the filter** and no other values. |
| Instance name | The name of the instance. Click it to open the instance details page. For an instance in the instance filter, this works only while it is online. For an instance outside it, a dialog offers **Filter only this instance** or **Add to the current filter**. |
| Type | **Core** for UMH Core, **Classic** for UMH Classic. `n/a` while the instance is offline. |
| Version | The UMH Core version, or for UMH Classic the version of the companion. A marker shows when a newer version is available, or that the version is no longer supported and needs an upgrade. |
| Data flows | The number of bridges, stand-alone flows and stream processors. It links to the Data Flows list, filtered to this instance. |
| Topics | The number of topics in the instance's Unified Namespace. It links to the Topic Browser, or to the Tag Browser for UMH Classic. |
| Read throughput (msg/sec) | The messages per second of all data flows on the instance, input and output added together, as a one-minute average. |

The row menu has these entries:

- **Instance details**, disabled while an instance in the instance filter is offline.
- **Config file**, only for a UMH Core instance that is online and whose UMH Core version supports it.
- **Upgrade**, only for a UMH Classic instance whose companion is not up to date.
- **Audit logs**, only for a UMH Classic instance with companion 0.6.19 or later, and only with an active license and audit logs enabled for your organization.
- **Delete**.

![The row menu of an online UMH Core instance](./images/instance-list-row-menu.png)

## The instance details page

The instance details page has two tabs. **Core** shows one card per component of UMH Core. **Plugins** shows the plugins added to the instance. See [Plugins](plugins.md).

![The Core tab of the instance details page](./images/instance-details-core-tab.png)

Each card has a status badge: **Active**, **Neutral**, **Degraded**, or **Stopped** for a component that is meant to be stopped. When the instance sent a reason, an info button next to the badge shows it. The cards show the status that the instance sent last. After 15 seconds without a message from the instance, the Management Console shows a red alert, "Instance Offline", above the tabs, and the cards keep showing the last status.

Each card is explained on the page of its component:

| Card | Page |
|---|---|
| Agent | [Agent](agent/README.md#the-agent-card) |
| Container | [Container](container/README.md#the-container-card) |
| Communicator | [Communicator](communicator/README.md#the-communicator-card) |
| Data Flows | [Data Flows](../data-flows/README.md#the-data-flows-card) |
| Redpanda | [Redpanda](../unified-namespace/redpanda.md#redpanda-card) |
| Topic Browser | [Topic Browser](../unified-namespace/topic-browser.md#the-topic-browser-card) |

**View Instance Config** opens the instance's `config.yaml`. It appears when the instance's UMH Core version supports it. See [Edit the Config File](edit-the-config-file.md).

## The connection status in the header

{% hint style="info" %}
**Early access.** The connection status in the header is off by default. Switch it on under **Settings**, **Early Access Features**, with **Header Connection Status**. The setting is stored per browser.
{% endhint %}

With the feature on, the header of every page shows how fast your browser reaches the Management Console: three bars and the latest latency, between the instance filter and the search.

![The top right of the header, with the connection status between the instance filter and the search](../../generated/instances-header-connection-status.png)

The bars and the number measure the requests your browser sends to the Management Console, not the connection from your instances. Three green bars mean the measurements of the last minute are within their thresholds. The connection is degraded when the average (avg) or the 95th percentile (p95) rises above 200 ms, or the latest above 300 ms. One metric above its threshold turns two bars red; two or three leave one red bar. The same single red bar also shows when no fresh measurement has arrived for more than 35 seconds. Until the first measurement arrives, the three bars are already green and the number shows `—`. The number is the average latency of the last second. When the Management Console cannot be reached, no bar is active and a slash crosses the indicator.

Select the indicator to open the details, headed "Connection of your browser to the Management Console": the average (avg), the 95th percentile (p95) and the maximum (max) over the last minute, and the latest latency, the average over the last second. Avg, p95 and latest each carry a ▲ when they are above their threshold; the maximum is diagnostic only and never marked. The p95 shows `—` until 20 measurements are in. Select the indicator again, or press Escape, or select anywhere outside, to close the details.

![The header of the Management Console, with the details of the connection status open below the indicator](../../generated/instances-header-connection-status-details.png)

The indicator measures the connection from your browser to the Management Console. The instances in the list connect the other way around, from the instance to the Management Console, and the Communicator watches that leg: see [Communicator](communicator/README.md). A green header with a number while an instance shows **Offline** means the browser reaches the Management Console and the instance does not; before the first measurement, the bars are green without one.

## Reference

### Configuration

`AUTH_TOKEN` and `API_URL`, which connect the instance to the Management Console, are explained in [Communicator: Configuration](communicator/README.md#configuration). Every other setting is a key in `config.yaml` or an environment variable of the container. See the [Configuration Reference](../../reference/configuration-reference.md) and [Environment Variables](../../reference/environment-variables.md).

### Metrics

Every instance serves Prometheus metrics on port 8080. [Read the metrics](agent/metrics.md#read-the-metrics) explains how to reach them, and each component page explains its own metrics.
