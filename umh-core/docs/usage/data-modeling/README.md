# Data Modeling

A data model defines which values a type of equipment has, such as the inlet temperature and the pressure of a pump, and what each value is called. With a model, every pump publishes the same names, and a message that doesn't match is rejected instead of reaching the systems that use the data.

Data modeling is a [product feature](../../product-features-and-supported-paths.md).

## How the parts fit together

| Part | What it does | Example |
|---|---|---|
| [Data type](data-types.md) | Says which values a field accepts | `timeseries-number` |
| [Data model](data-models.md) | Arranges fields and folders into a structure | `pump`, version `v1` |
| [Data contract](data-contracts.md) | Validates messages against one version of a model | `_pump_v1` |

When you create a data model in the Management Console, umh-core also creates its data contract. You select the contract in the read flow of a [bridge](../data-flows/bridges.md), and it becomes part of the topic:

`umh.v1.enterprise.chicago.packaging.line-1.pump-01._pump_v1.motor.temperature`

The part before the contract is the location path. It says where the pump is and comes from the bridge, not from the model. The part after the contract, `motor.temperature`, comes from the model. [Topics and Messages](../unified-namespace/README.md) explains both in detail.

## What to use for which data

| Data | Where it goes | How to get it there |
|---|---|---|
| Values from a PLC you don't know yet | `_raw`, without validation | A bridge with a `tag_processor` |
| Values of a type of equipment, also called a device model | The contract of a data model, such as `_pump_v1` | A bridge with a `tag_processor` that renames the tags |
| Values calculated from several devices, such as the running hours of a line | The contract of a second data model, such as `_maintenance_v1` | A [stand-alone flow](../data-flows/stand-alone-flow.md) that subscribes to the device data |
| Records with several fields, such as work orders from an ERP | `_raw`, without validation | A bridge with a `nodered_js` processor, see [Time-series and relational data](data-contracts.md#time-series-and-relational-data) |

Data models hold time-series data. Relational data models and custom data types are deprecated: existing ones keep working, but do not create new ones.

## Start with raw data

To model a PLC you don't know, first publish its tags to `_raw` and look at them in the [Topic Browser](../unified-namespace/topic-browser.md). Then create a data model with the names you want, and select its contract in the bridge. [Step 3](../../getting-started/2-organize-data.md) and [Step 4](../../getting-started/3-validate-data.md) of Getting Started show both on an example.

## Why models are immutable

You can't change a version of a data model. To add or rename a field, create a new version. Dashboards and queries that use `_pump_v1` then keep working while you move them to `_pump_v2`. Two versions can also exist side by side for good, for example when newer pumps have more sensors.
