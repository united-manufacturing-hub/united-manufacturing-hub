# Set Up a Read Flow

This guide sets up the [read flow](read-flow.md) of a bridge. It is Step 5 of [Create a Bridge](create-a-bridge.md), and starts on the **Read Flow** tab.

## Step 1: Configure Protocol Settings

Each protocol has its own settings. The benthos-umh docs describe every field and option of each protocol, for S7 in [Siemens S7](https://docs.umh.app/benthos-umh/input/siemens-s7). The S7 settings look like this:

![Siemens S7 Configuration](./images/bridges-read-no-dfc-data-type-selector-for-siemens.png)

## Step 2: Map Addresses

Each row in the address mapping table becomes one UNS topic. It holds the protocol address that the flow reads, and the data contract, virtual path and tag name that build the topic.

![Address Mapping Table](./images/bridges-read-address-table-model-dropdown.png)

With `_historian` or `_raw`, Virtual Path and Tag Name are free-text fields. Selecting a custom data contract merges both columns into a single dropdown listing every field the contract's [data model](../data-modeling/data-models.md) defines, so you pick a valid path instead of typing one. A value the model rejects stays in the row and is flagged red. Deploy stays blocked until you correct the value. For example, a value can be rejected after you switch contracts. Contracts whose data model references other models keep free-text input.
