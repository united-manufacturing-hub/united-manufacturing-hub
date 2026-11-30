# Product Features and Supported Paths

This page explains the three levels at which UMH Core offers a capability. The level tells you whether UMH builds on the capability and whether it stays available.

| Level | What it means | Examples |
|---|---|---|
| **Product feature** | A capability the product offers and builds on. The Management Console supports it, and other features use it. | User-defined [data contracts](../usage/data-modeling/data-contracts.md), such as `_pump_v1` |
| **Supported path** | Works and stays available, but is not a product feature. Other features do not build on it, so you check more yourself, such as whether a payload has the fields you need. | The built-in data contracts `_raw` and `_historian`; [stand-alone flows](../usage/data-flows/stand-alone-flow.md) |
| **Provisional path** | Works today, but is not the intended path, and a later release may remove it. Move setups that use it to a product feature or a supported path. | A data contract that is not declared under `dataContracts:`, such as `_mes_order` |

[Data Contracts: Time-series and relational data](../usage/data-modeling/data-contracts.md#time-series-and-relational-data) shows which path to take for which data.
