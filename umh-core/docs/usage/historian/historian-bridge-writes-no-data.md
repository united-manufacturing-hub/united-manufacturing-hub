# Historian Bridge Writes No Data

A Historian bridge runs, but its data does not arrive in the database, and its logs show an error
that starts with "TimescaleDB historian:". The error says how many messages carry another data
contract and names those data contracts.

## Cause

The topic pattern names another data contract than `data_contract_name`. This happens only after
editing the bridge in `config.yaml` or saving it with an older Management Console. The output refuses
these messages and does not write them to the database.

## What to do

Pick the data contract in the topic table and save. Until then, the bridge stores nothing from a
batch that contains a refused message, not even the messages of its own data contract. Saving
restarts the bridge. The refused messages then arrive again, and the bridge stores those of its own
data contract, unless it wrote a later batch in between. Then the refused messages are lost, as
described in
[Write Flow](../data-flows/write-flow.md#what-happens-when-a-write-fails).
