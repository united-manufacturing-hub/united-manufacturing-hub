# Historian

The Historian is a plugin that saves the data of the Unified Namespace to a database, so you can
look at past values. The database is TimescaleDB, a PostgreSQL database for time series. You can
query the stored values with SQL and chart them in Grafana.

Each instance has one Historian, connected to one database. You choose which data models to keep.
Each data model you save gets its own Historian bridge.

To set it up, follow [Use the Historian](use-the-historian.md).

## In the Management Console

### Plugins tab

Once a connection is configured, the **Plugins** tab shows the Historian card with the connection
settings, the latency and the connection health. [Plugins](../instances/plugins.md) explains the tab.

- **Add plugin** → **Historian** opens the connection form. **Save & Deploy** stores it in the
  `historian:` section of `config.yaml`; see [Setup](setup.md#connection-form).
- **Open plugin** opens the overview page.
- The card's menu has **Monitor**, **Edit**, **Schema** and **Delete**. **Delete** removes the
  connection; see [Setup](setup.md#editing-and-removing).

### Overview page

The **Database connection** card shows the connection settings and three fields, updated every second:

| Field | Meaning | What to do |
|---|---|---|
| **Reachable** | `Yes` when the database answered, also when it rejects the login. `No` on a network fault or timeout. | On `No`, check the host and port, and that the database runs and is reachable from the umh-core container. |
| **Auth** | Whether the server accepted the user, password and database name. `Unknown` when the database did not answer. | When the login is rejected, click **Edit Config** and correct the user, password or database. |
| **Latency** | Round-trip time of the check query. | |

The **Database status** card shows what the database holds:

| Field | Meaning |
|---|---|
| **Database disk used** | Disk used by the whole database. The tooltip shows the part used by the Historian. |
| **PostgreSQL version**, **TimescaleDB version** | The versions the database runs. |
| **Historian tables** | Number of tables the Historian created: the `value_` and `attribute_` tables of each data contract, and the `tag`, `topic` and `location` tables. |
| **Historian history covered** | Time between the oldest and the newest stored value. |
| **Historian growth** | Disk the Historian uses per day, from its disk use and the history covered. |
| **Historian failing jobs** | Background jobs whose last run failed. The tooltip shows the total number of jobs. |

If the disk fills faster than planned, see [Historian Sizing](sizing.md). **Monitor database** opens
the Monitor page. **Database schema** opens the [Database Schema page](database-schema.md#database-schema-page).

### Monitor page

The Monitor page reads its figures when it opens and when you refresh it. The **Historian
Hypertables** table has one row per table:

| Column | Meaning |
|---|---|
| **Table** | The table name. |
| **Size**, **Rows** | Disk use and number of rows. |
| **Compression**, **Before compression**, **After compression** | How much compression saves. |
| **Chunks**, **Compressed chunks** | Number of chunks, and how many of them are compressed. |
| **Earliest timestamp**, **Latest timestamp**, **History covered** | The oldest and the newest stored value, and the time between them. |
| **Chunk interval**, **Compress after**, **Retention** | The [Historian parameters](how-the-historian-stores-data.md#historian-parameters), as the database holds them. |

The **Background Jobs** table lists TimescaleDB's compression and retention jobs, with their
**Status**, **Job type**, **Table**, **Runs** (how often the job runs), **Last success** and
**Next run**. A failing job leaves data uncompressed or undeleted. Its error is in the TimescaleDB
logs.

### Historian column on Data Models

The **Data Models** page has a **Historian** column:

| The column shows | Meaning | What to do |
|---|---|---|
| **add** | The data model is not stored, and it can be. | Click it to open a new Historian bridge for the data model, as in [Use the Historian](use-the-historian.md#step-3-save-the-data-model-to-the-historian). |
| The bridge's health | A Historian bridge stores the data model. The tooltip names the bridge and the versions it stores. | Click it to open the bridge. When it is degraded, see [When the bridge is degraded](bridge.md#when-the-bridge-is-degraded). When a version is missing from the tooltip, see [New Data Model Version Not Stored in the Historian](historian-new-version-not-stored.md). |
| A dash (—) | The data model cannot be stored. Hover over it to see why, for example that the instance is offline or that the name contains a dash. | Fix the cause the tooltip names. |

### SQL query tab in the Topic Browser

For every time-series tag, the **SQL query** tab gives a query for Grafana and one for TimescaleDB.
The queries return rows once the Historian stores the tag's data contract; see
[Database schema](database-schema.md#queries-in-the-sql-query-tab).

## Metrics

While `config.yaml` has a `historian:` section, umh-core checks the connection every second. The
check runs on FSMv2 and reports the standard [FSMv2 series](../instances/agent/metrics.md#fsmv2-metrics),
with a `hierarchy_path` ending in `timescale-001(historian-timescale)`. Its state is `running` while
the check succeeds and `degraded` while it fails. See
[Read the metrics](../instances/agent/metrics.md#read-the-metrics).

This alert fires when the connection has been down for more than a minute:

```promql
umh_fsmv2_state_duration_seconds{hierarchy_path=~".*\\(historian-timescale\\)", state="degraded"} > 60
```

A rising `umh_fsmv2_state_transitions_total` for this path means the connection keeps dropping. Both
series are defined in
[`fsmv2/supervisor/metrics/metrics.go`](https://github.com/united-manufacturing-hub/united-manufacturing-hub/blob/staging/umh-core/fsmv2/supervisor/metrics/metrics.go).
Historian bridges report like any other bridge; see [Bridges: Metrics](../data-flows/bridges.md#metrics).

### Historian output counters

Each bridge's Historian output counts its writes, for example `historian_value_rows_written`,
`historian_rows_poisoned` and `messages_dropped`. These counters stay in the bridge's Benthos process
and do not appear on port 8080 or in the Management Console. The output reference lists them under
[Metrics](https://docs.umh.app/benthos-umh/output/historian#metrics).

## Details for IT

umh-core checks the Historian connection with one `SELECT 1` over a pooled connection. The check shows that the database answers
and the login works, not that a bridge writes; bridge health is in the **Data Flows** list.
Connections are reopened every five minutes, so a password changed on the server shows as an
authentication failure within five minutes.

A bridge whose write flow has the destination protocol `historian` is a Historian bridge. umh-core
points its connection probe at the host and port of the Historian connection, so an unreachable
database degrades every Historian bridge on the instance.

Bridge templates read the connection through the reserved variable `{{ .historian.timescale.* }}`
with the keys `host`, `port`, `database`, `username`, `password`, `sslmode`, `sslrootcert`, `sslcert`
and `sslkey`. See [Variables](../../reference/variables.md).
