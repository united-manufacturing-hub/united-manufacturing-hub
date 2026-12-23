# Communicator

The communicator connects your instance to the Management Console. It sends the instance's status and receives the changes you make in the Management Console.

The communicator is a [product feature](../../../product-features-and-supported-paths.md).

## The Communicator card

The Communicator card on the instance details page shows the health of the connection, how full the outbound queue is, and how many Management Console sessions watch the instance. Like every card, it shows the status that the instance sent last, also after the instance stops sending. After 15 seconds without a message, the Management Console shows a red alert, "Instance Offline", above the tabs. The card does not show why the connection failed. The [metrics](#metrics) show the cause. If the network may block the connection, see [Instance Stays Offline Behind a Corporate Firewall](instance-offline-behind-corporate-firewall.md).

| Field | Shows |
|---|---|
| Status badge | The health of the connection. See [Communicator states](#communicator-states). |
| Usage | How full the outbound queue was over the last 30 seconds, as the 95th percentile. The outbound queue holds the messages that wait to be sent to the Management Console. |
| Peak Usage | The highest fill level of the outbound queue in the last 30 seconds. |
| Active Viewers | The number of Management Console sessions that receive updates from this instance. A session stays counted for a few minutes after you close it. |

The Usage and Peak Usage rows appear while the badge is Active or Degraded. Each viewer adds a copy of every status message to the queue, so many open tabs can fill it.

The Management Console's header has its own connection status, an early access feature described under [Instances: The connection status in the header](../README.md#the-connection-status-in-the-header). It shows the browser's connection, not the instance's, which the Communicator reports.

## Communicator states

| Badge | Reason | What it means |
|---|---|---|
| Active | `Outbound queue …% full …, peak …% …` | The connection works and the queue has room. |
| Degraded | `Messages are held because the last login could not be verified.` | umh-core holds every message to and from the Management Console, because it could not verify the last login. While this lasts, the badge shows this reason instead of any other. |
| Degraded | `Outbound queue … Status updates and action replies may be lost` | The queue is close to full. See [Communicator thresholds](#communicator-thresholds). |
| Degraded | `Authentication with the Management Console failed` | The login failed in a way that another attempt cannot fix. See [Communicator Shows Degraded](communicator-shows-degraded.md). |
| Degraded | `Connection to the Management Console is degraded: <n> consecutive <type> errors` | Requests failed since the last successful login. `<n>` counts the failed logins, sends and fetches since that login. `<type>` names the last error. [Error counters](#error-counters) lists the counter for each type. |
| Degraded | `Communicator status is stale` | umh-core has not updated the communicator status for more than 10 seconds. |
| Neutral | `Connecting to the Management Console` | The communicator is starting. |
| Neutral | `Measuring outbound queue usage` | The connection works, and umh-core is still collecting samples of the queue. |
| Neutral | `Communicator not running` | The communicator is stopped or stopping. |
| Neutral | `Communicator status unknown` | umh-core could not read the communicator status. |

[Communicator Shows Degraded](communicator-shows-degraded.md) lists what to do for each degraded reason.

## Communicator thresholds

| Figure | Degrades | Recovers |
|---|---|---|
| Usage of the outbound queue | 50% | 30% |
| Peak Usage of the outbound queue | 90% | 70% |
| Age of the communicator status | 10 seconds | 10 seconds, once umh-core updates the status again |

Each queue figure that rose above its mark must fall below its own lower mark before the badge clears. The Management Console shows the "Instance Offline" alert after 15 seconds without a message from the instance.

## Reference

### Configuration

The communicator logs in with an `AUTH_TOKEN`, not with a user account. You create an instance with **Add instance** on the **Instances** page, as [Step 1: Install UMH Core](../../../getting-started/README.md) shows. The token is then generated in your browser and shown once. Copy it and pass it to the container as the `AUTH_TOKEN` environment variable on the first start. The token proves the instance's identity: the Management Console accepts the instance's status and hands it the configuration meant for it. Keep the token somewhere you can find it again, such as your password manager. For storage and rotation on the instance, see [The AUTH_TOKEN](../../../production/security/umh-core/hardening.md#the-auth_token).

| Environment variable | `config.yaml` key | Default | Sets |
|---|---|---|---|
| `AUTH_TOKEN` | `agent.communicator.authToken` | none | The token the communicator logs in with. |
| `API_URL` | `agent.communicator.apiUrl` | none | The address of the Management Console. The install commands set it to `https://management.umh.app/api`. |

umh-core reads both variables once at startup and stores them in `config.yaml`. A variable that is set overrides the key. Without both values, the instance runs without a connection to the Management Console. To change either, remove the container and start it again with the same `docker run` command and the new value. `docker restart` keeps the old environment.

### Metrics

The communicator reports these series on port 8080. All are FSMv2 component series, so each carries the label `hierarchy_path`, which names the part of the communicator that reports it: `(pull)` fetches messages from the Management Console, `(push)` sends them, `(transport)` logs in, and `(communicator)` is the part above them. [Read the metrics](../agent/metrics.md#read-the-metrics) explains how to reach the endpoint, and [FSMv2 metrics](../agent/metrics.md#fsmv2-metrics) explains the `hierarchy_path` label and the standard series every FSMv2 component reports. A counter appears only after its first count.

#### Messages

| Name | Type | Reports |
|---|---|---|
| `umh_fsmv2_worker_pull_ops` | counter | Attempts to fetch messages from the Management Console. |
| `umh_fsmv2_worker_pull_success` | counter | Fetches that succeeded. |
| `umh_fsmv2_worker_pull_failures` | counter | Fetches that failed. The error counters below count the cause. |
| `umh_fsmv2_worker_messages_pulled` | counter | Messages fetched. |
| `umh_fsmv2_worker_bytes_pulled` | counter | Bytes fetched. |
| `umh_fsmv2_worker_last_pull_latency_ms` | gauge | How long the most recent fetch took, in milliseconds, also when it failed. |
| `umh_fsmv2_worker_push_ops` | counter | Attempts to send messages to the Management Console. |
| `umh_fsmv2_worker_push_success` | counter | Sends that succeeded. |
| `umh_fsmv2_worker_push_failures` | counter | Sends that failed. The error counters below count the cause. |
| `umh_fsmv2_worker_messages_pushed` | counter | Messages sent. |
| `umh_fsmv2_worker_bytes_pushed` | counter | Bytes sent. |
| `umh_fsmv2_worker_last_push_latency_ms` | gauge | How long the most recent send took, in milliseconds, also when it failed. |
| `umh_fsmv2_worker_pending_messages` | gauge | Messages that wait to be sent or delivered again after a failure. |
| `umh_fsmv2_worker_pending_messages_delivered` | counter | Waiting messages that were delivered later. |
| `umh_fsmv2_worker_partial_deliveries` | counter | Deliveries in which only some of the fetched messages fit into the queue inside umh-core. |
| `umh_fsmv2_worker_messages_dropped` | counter | Messages that umh-core gave up on and will not send or deliver. |
| `umh_fsmv2_worker_backpressure_active` | gauge | 1 while fetching is paused because umh-core cannot take more messages, 0 otherwise. |
| `umh_fsmv2_worker_backpressure_entry_total` | counter | How often fetching was paused. |
| `umh_fsmv2_worker_backpressure_skips` | counter | Fetches skipped while fetching was paused. |
| `umh_fsmv2_worker_consecutive_errors` | gauge | Failed requests since the last successful one. It is the `<n>` of the `Connection to the Management Console is degraded` reason. |

#### Error counters

Each failed request to the Management Console counts once, under its cause. [Communicator Shows Degraded: Error counters](communicator-shows-degraded.md#error-counters) says what to do for each.

| Name | Type | Error type | Counts |
|---|---|---|---|
| `umh_fsmv2_worker_network_errors_total` | counter | `network`, `unknown`, `channel_full` | Requests without an answer that umh-core can classify, such as a refused connection, a timeout or a rejected certificate. It also counts answers with a status no other counter takes, such as 400 or a proxy's 407 Proxy Authentication Required. |
| `umh_fsmv2_worker_proxy_block_errors_total` | counter | The start of the counter name | Error answers that look like the block page of a proxy. |
| `umh_fsmv2_worker_auth_failures_total` | counter | `invalid_token` | Answers with status 401 or 403. A firewall, a proxy or Cloudflare that answers 403 also counts here, unless umh-core recognizes the answer as a proxy block page. |
| `umh_fsmv2_worker_instance_deleted_total` | counter | The start of the counter name | Answers with status 404. A wrong `API_URL` or a 404 from a proxy also counts here. |
| `umh_fsmv2_worker_server_errors_total` | counter | `server_error` | Answers with a status of 500 or higher. |
| `umh_fsmv2_worker_backend_rate_limit_errors_total` | counter | The start of the counter name | Requests the Management Console rejected with status 429, because the instance sent too many in a short time. |
| `umh_fsmv2_worker_cloudflare_errors_total` | counter | `cloudflare_challenge` | Answers with status 429 that carry a Cloudflare challenge page. |

#### Alert queries

A counter series appears with its first count, so it starts at 1, and `increase()` does not count that first step. To alert on failed requests of one cause, add a second part that matches a series that was not there 5 minutes ago. This example covers `umh_fsmv2_worker_network_errors_total`, and the same form works for every counter on this page:

```promql
sum without (hierarchy_path) (increase(umh_fsmv2_worker_network_errors_total[5m])) > 0
or
sum without (hierarchy_path) (umh_fsmv2_worker_network_errors_total unless umh_fsmv2_worker_network_errors_total offset 5m) > 0
```

The `offset 5m` part also fires without a new error after a failed scrape, a short scrape outage, or the first scrape of an instance whose counters are already above zero.

The names are defined in [`fsmv2/deps/metrics.go`](https://github.com/united-manufacturing-hub/united-manufacturing-hub/blob/staging/umh-core/fsmv2/deps/metrics.go).
