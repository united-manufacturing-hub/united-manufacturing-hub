# Data Types

The data type of a field in a [data model](data-models.md) says which values the field accepts: numbers, text, or true and false. The [data contract](data-contracts.md) of the model rejects a message with any other value.

Data types are a [product feature](../../product-features-and-supported-paths.md).

| Data type | `value` in the message | Use it for |
|---|---|---|
| `timeseries-number` | A number, decimal or whole, such as `42.5` | Temperature, pressure, speed, counts |
| `timeseries-string` | Text, such as `"running"` | Machine states, batch IDs, product codes |
| `timeseries-boolean` | `true` or `false` | Machine running, alarm active, valve open |

Every message also carries `timestamp_ms`. You don't declare it in the model. [Message Format](../unified-namespace/payload-formats.md) shows the complete message.

The Management Console also has a **Data Type** setting on a read flow, with the options **Time-Series** and **Relational**. That setting selects the message format, not one of the data types on this page.

## Set the data type of a field

In the YAML of a data model, `_payloadshape` holds the data type:

```yaml
temperature:
  _payloadshape: timeseries-number
status:
  _payloadshape: timeseries-string
```

A field has either a data type or a reference to another data model (`_refModel`), never both. A folder, which is a field with subfields, has neither. [Data Models](data-models.md#the-three-building-blocks) shows all three.

## Relational data

A message with several fields, such as a work order or a quality report, has no data type. Publish it to `_raw`, which accepts any JSON object. [Relational data in `_raw`](data-contracts.md#relational-data-in-_raw) has an example.

## Custom data types (deprecated)

{% hint style="warning" %}
Custom data types are deprecated, like relational data models. Existing ones keep working, but do not define new ones. Publish [relational data](#relational-data) to `_raw` instead.
{% endhint %}

A custom data type groups several fields into one message. The Management Console has no page for them. They are defined under `payloadShapes:` in `config.yaml`. To open the file, select your instance under **Instances**, press `...`, then **Config File**.

```yaml
payloadShapes:
  work-order:    # Name of the data type
    description: "Work order record"
    fields:
      orderId:
        _type: string
      productId:
        _type: string
      quantity:
        _type: number
      status:
        _type: string    # created/in-progress/completed
      operatorId:
        _type: string
      timestamp:
        _type: string    # ISO 8601 format
```

The `_type` of a field is `string`, `number`, `integer` or `boolean`. `integer` rejects numbers with a fraction. All fields are required, and the names of data types must be unique.

A data model refers to a custom data type by its name, like to a built-in one: `_payloadshape: work-order`.

## Error messages

| Error message | Cause | Fix |
|---|---|---|
| `referenced payload shape '<name>' does not exist` | `_payloadshape` names a data type that is neither built-in nor defined under `payloadShapes:` | Use a built-in data type |
| `unsupported UMH type: <type>` | The `_type` of a field in a custom data type is not supported | Use `string`, `number`, `integer` or `boolean` |
| `leaf nodes must contain _payloadshape, _relational, or _refModel` | A field has no data type and no subfields | Add `_payloadshape` or `_refModel`, or give the field subfields |
| `non-leaf nodes (folders) cannot have _payloadshape` | A field with subfields also has a data type | Remove `_payloadshape` from the folder |
| `field cannot have both _payloadshape and _refModel` | A field has a data type and refers to another model | Keep one |
