# New Data Model Version Not Stored in the Historian

A new version of a data model, such as `_pump_v3`, arrives in the Unified Namespace, but the
Historian does not store it.

## Cause

The topic pattern of the Historian bridge lists the versions that existed when the bridge was saved.
A new version does not reach a write flow on its own; see
[Topic validation](../../data-flows/write-flow.md#topic-validation).

## What to do

Hover over the **Historian** column on **Data Models** to see the stored versions. Add the new
version to the topic pattern in Code mode, for example `_pump_v[1-3]\.`.
