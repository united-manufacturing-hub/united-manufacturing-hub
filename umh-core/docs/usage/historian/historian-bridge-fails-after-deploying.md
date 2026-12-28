# Historian Bridge Fails After Deploying

A Historian bridge stops right after it is deployed, and its logs show an error from the Historian
output.

## Cause

The error names one of these causes:

- The host is unreachable.
- The server runs PostgreSQL older than 16.
- The `timescaledb` or `ltree` extension is missing.
- The login role can connect but cannot `INSERT` into the data contract's tables.

## What to do

Fix the connection in [Set Up the Historian](setup.md) if the Historian overview page shows either of these:

- **Reachable** shows `No`.
- **Auth** shows that the server rejected the login.

Otherwise fix the cause the error names; see [Requirements](setup.md#requirements).
