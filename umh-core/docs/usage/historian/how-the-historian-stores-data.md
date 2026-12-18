# How the Historian Stores Data

This page explains how data contract versions map to tables, when the Historian parameters are
applied, and which values lose precision. When values arrive late or with gaps, see
[Values Update Irregularly or Show Gaps](../unified-namespace/values-are-not-updating-at-regular-intervals.md).

## Versions share one set of tables

Each version of a data model declares its own data contract: version 1 of `pump` declares `_pump_v1`,
version 2 declares `_pump_v2`. The Historian stores all versions in one set of tables,
`umh.value_pump` and `umh.attribute_pump`, so a tag keeps one history across versions and a Grafana
panel does not change when the data model gets a new version. The version is stored in the
`attribute_*` row of the tag, in `attribute->>'data_contract_version'`, which is written only when
the tag's metadata changes. A row in `value_*` does not hold the version.

A Historian bridge stores only the versions listed in its topic pattern, so a new version is stored
once you add it to the bridge; see
[New Data Model Version Not Stored in the Historian](historian-new-version-not-stored.md).

## Historian parameters

Four parameters decide how the Historian keeps data: **Value Chunk Interval**, **Attribute Chunk
Interval**, **Compress After** and **Retention**, in the Advanced Settings of a Historian bridge. The
two chunk intervals are set when the bridge creates its tables. **Compress After** and **Retention**
are policies on each table, which the bridge adds when it starts and the table has none; **Retention**
only while the table holds no data.

### What the parameters control

TimescaleDB stores a table in chunks, each covering one time range; the chunk interval sets its
width. TimescaleDB compresses a chunk once all its rows are older than **Compress After**, and deletes
it once all its rows are older than **Retention**.

### Never changed once set

The parameters belong to the tables, not to the bridge. If every config edit rewrote them, an
unrelated edit could change how production history is compressed or delete it. The Historian
therefore never changes a chunk interval or a policy that a table already has. The first bridge of
a data contract sets them for every later one.

If the configured value differs from the database, the bridge logs a warning and keeps the database
value. The [Monitor page](README.md#monitor-page) shows the values in use. To change a parameter
after the tables exist, change it in the database; see
[Changing compression or retention](https://docs.umh.app/benthos-umh/output/historian#changing-compression-or-retention).

### When a policy is added later

- **Compress After** is added to every table without a compression policy, also to a table that
  holds data. A compression policy removed in the database comes back when the bridge next starts.
- **Retention** is added only to a table that has no retention policy and holds no data yet, because
  on a table with data it would delete every older chunk at once. A retention policy removed from an
  empty table comes back when the bridge next starts.

To add a retention policy to a table with data, run the statement from the bridge's warning in the database.

## Precision and datatypes

### Numbers lose precision

Numbers and booleans are stored in `value_num`, a `DOUBLE PRECISION` column, which is exact enough for
sensor readings. Integer counters above 2^53 lose their lowest digits, and decimals such as `0.1` are
stored as the nearest binary fraction. Store such values in a text field of the data contract; they
are then kept as they arrived in `value_text`.

### Long text is cut

A string, or an object or array stored as JSON text, is cut to its first 8,192 characters in
`value_text`. Each cut value is counted on `historian_values_truncated`, and the bridge logs a
warning the first time it cuts one.

### A tag keeps its first datatype

The first value of a tag sets its datatype, number or text. A later value of the other datatype is
dropped and counted on `historian_rows_poisoned`, so each tag's history stays in one column.

`allow_datatype_changes` lifts this rule for a bridge. The tag then stores both datatypes, and you
read it with `coalesce(value_num::text, value_text)`. See
[Runbook: poisoned tags](https://docs.umh.app/benthos-umh/output/historian#runbook-poisoned-tags).

### A downsampled tag skips small changes

The [Downsampler](https://docs.umh.app/benthos-umh/processing/downsampler) drops values that change
less than its threshold before they reach the Unified Namespace, so the Historian stores a
downsampled tag only when its value changes. A time-series read flow adds the downsampler, as
[umh-core adds a downsampler](../data-flows/read-flow.md#umh-core-adds-a-downsampler) describes.
