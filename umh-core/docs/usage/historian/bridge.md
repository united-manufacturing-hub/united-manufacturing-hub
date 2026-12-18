# Historian Bridge

A Historian bridge has only a write flow. It subscribes to one data contract in the Unified Namespace
and writes it to TimescaleDB. Its output is described in the
[Historian output reference](https://docs.umh.app/benthos-umh/output/historian).

## When the bridge is degraded

The bridge's logs name the cause: open the bridge and select **Logs**. A bridge that stops right
after deploying is covered in
[Historian Bridge Fails After Deploying](historian-bridge-fails-after-deploying.md). A bridge that is
degraded or does not deploy after an upgrade to umh-core 0.45.0 is covered in
[Historian Bridge Topics Rejected](historian-bridge-topics-rejected.md). When the bridge runs but its
data does not arrive, see [Historian Bridge Writes No Data](historian-bridge-writes-no-data.md); when
it logs dropped rows, see [Historian Rows Dropped](historian-rows-dropped.md).

## Which topics the bridge subscribes to

The bridge subscribes to one data contract at its bridge location and the levels below it, in the
versions selected when the bridge is saved. The topic table preselects the latest version. A version
added later is not included automatically. To store it, see
[New Data Model Version Not Stored in the Historian](historian-new-version-not-stored.md).
The topic pattern follows the rules in
[Topic validation](../data-flows/write-flow.md#topic-validation).

## Data models with a dash in the name

A data model with a dash in its name, such as `pump-a`, cannot be stored, because its name becomes part
of the PostgreSQL table names. Older data models can have one; new names reject dashes.

## Destination fields

The fields in **Destination** are the settings of the
[Historian output](https://docs.umh.app/benthos-umh/output/historian#configuration), which lists
their defaults and accepted values. Two fields are read-only: **Historian Connection** comes from the
instance's [connection](setup.md), and **Data Contract** follows the topic pattern.

### Settings applied once

**Compress After**, **Retention** and the two chunk intervals are read-only after the first
deployment. Before it, Advanced Settings shows **Table settings apply once**; afterwards it shows
**Table settings are fixed**. The chunk intervals take effect when the bridge creates its tables.
**Compress After** and **Retention** take effect on a table that has no such policy yet, and
**Retention** only while the table holds no data. See
[Historian parameters](how-the-historian-stores-data.md#historian-parameters).

## What the bridge writes

The bridge stores only time-series payloads, `{"value": …, "timestamp_ms": …}`. A payload with other
fields, such as a relational record, is dropped and counted on `messages_dropped`. A `value` that is
an object or an array is stored as JSON text.

For the data contract `pump`, the bridge writes two tables in the `umh` schema:

| Table | Contents |
|---|---|
| `umh.value_pump` | One row per tag and timestamp. Numbers and booleans in `value_num`, strings and JSON in `value_text`. |
| `umh.attribute_pump` | The message metadata as JSON, written when a tag's metadata changes and after the bridge reconnects to the database. |

All versions of the data contract write to these two tables. See [Query the Historian: Database Schema](database-schema.md).

