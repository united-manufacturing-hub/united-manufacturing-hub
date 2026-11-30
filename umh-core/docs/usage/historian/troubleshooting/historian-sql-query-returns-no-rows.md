# Historian SQL Query Returns No Rows

A query from the **SQL query** tab in the Topic Browser returns no rows. The tab shows queries for
every time-series tag, stored or not.

## Cause

- The instance has no Historian connection.
- No Historian bridge stores the tag's data contract.
- The bridge has not written any data yet.
- The bridge does not subscribe to the tag, for example because the tag's version is not in its topic pattern.

## What to do

Check the **Historian** column on **Data Models**. Save the data model if it is not stored; see
[Use the Historian](../use-the-historian.md#step-3-save-the-data-model-to-the-historian). If the
tag's version is missing from the bridge, see
[New Data Model Version Not Stored in the Historian](historian-new-version-not-stored.md). Otherwise
check the bridge's status and logs.
