# Historian SQL Query Returns No Rows

A query from the **SQL query** tab in the Topic Browser returns no rows, or fails with an error
such as `relation "umh.value_pump" does not exist`. The tab shows queries for every time-series tag,
stored or not.

## Cause

- The instance has no Historian connection.
- No Historian bridge stores the tag's data contract. A bridge creates the tables when it starts, so
  until then the query fails because its table does not exist.
- The bridge has not written any data yet.
- The bridge does not subscribe to the tag, for example because the tag's version is not in its topic pattern.
- No value falls in the query's time window. The Grafana query takes the dashboard's time range. The
  TimescaleDB query covers a fixed window ending now, about 60 intervals long (1 hour for raw rows);
  see
  [Queries in the SQL query tab](database-schema.md#queries-in-the-sql-query-tab).

## What to do

Check the **Historian** column on **Data Models**. Save the data model if it is not stored; see
[Use the Historian](use-the-historian.md#step-3-save-the-data-model-to-the-historian). If the
tag's version is missing from the bridge, see
[New Data Model Version Not Stored in the Historian](historian-new-version-not-stored.md). If the
tag's last value is older than the window, widen the dashboard's time range in Grafana, or the window
in the TimescaleDB query. Otherwise check the bridge's status and logs.
