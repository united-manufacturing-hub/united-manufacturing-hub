# Historian Rows Dropped

The bridge logs dropped rows, and `historian_rows_poisoned` or `messages_dropped` rises.

## Cause

The output drops rows it can never write and writes the rest of the batch:

- A tag whose datatype changes between number and text; see
  [Precision and datatypes](how-the-historian-stores-data.md#precision-and-datatypes).
- Two different values of one tag at the same millisecond.
- A message without `timestamp_ms` or with another payload shape, counted on `messages_dropped`.

Connection loss, a missing table privilege and a full disk do not drop single rows. The output
refuses the whole batch and logs a missing privilege or a full disk as an error. A refused batch
arrives again only if the bridge restarts before it writes a later batch; see
[Write Flow](../data-flows/write-flow.md#what-happens-when-a-write-fails).

A drop logged as an error marks the bridge as degraded for 10 minutes after the log line, even when
the rest of the batch is stored.

## What to do

- For a datatype change or two values at the same millisecond, follow
  [Runbook: poisoned tags](https://docs.umh.app/benthos-umh/output/historian#runbook-poisoned-tags).
- For a message counted on `messages_dropped`, the error log names the reason, an example topic and
  the fix. When the reason is the payload shape, fix the message where it is produced: the payload
  must be exactly `{"value": …, "timestamp_ms": …}`, and the
  [tag processor](https://docs.umh.app/benthos-umh/processing/tag-processor) sets `timestamp_ms`.
