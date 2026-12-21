# Payload Shapes

> This article assumes you've completed the [Getting Started guide](../../getting-started/) and understand the [data modeling concepts](README.md).

Payload shapes define the value type of a data model field. The three built-in shapes cover time-series data. Custom shapes are deprecated; publish relational data to `_raw` instead.

Payload shapes are a [product feature](../../product-features-and-supported-paths.md).

## Overview

In the [component chain](README.md#the-component-chain), payload shapes provide the foundation:

```
Payload Shapes → Data Models → Data Contracts → Data Flows
       ↑
  Value types defined here
```

## Built-in Shapes

UMH provides three built-in shapes that handle 90% of industrial data:

### timeseries-number

For numeric sensor data and measurements.

**Structure:**
```json
{
  "timestamp_ms": 1733904005123,
  "value": 42.5
}
```

**Use cases:** Temperature, pressure, speed, counts, any numeric measurement

### timeseries-string

For text-based status and identifiers.

**Structure:**
```json
{
  "timestamp_ms": 1733904005123,
  "value": "running"
}
```

**Use cases:** Machine states, batch IDs, product codes, operator names

### timeseries-boolean

For on/off process values.

**Structure:**
```json
{
  "timestamp_ms": 1733904005123,
  "value": true
}
```

**Use cases:** Machine running, alarm active, valve open/closed, any true/false state

## Relational Data

Relational data, such as a work order or a quality report, has several fields in one message. Publish it to `_raw`, which accepts any JSON object:

```javascript
// In a nodered_js processor
msg.meta.location_path = "{{ .location_path }}";
msg.meta.data_contract = "_raw";
msg.meta.virtual_path = "work_order";
msg.meta.tag_name = "create";

msg.payload = {
  orderId: "WO-" + Date.now(),
  productId: msg.product,
  quantity: msg.qty,
  status: "created"
};

return msg;
```

If the location path is `enterprise.site`, this creates a message at `umh.v1.enterprise.site._raw.work_order.create`. [Payload Formats](../unified-namespace/payload-formats.md) describes both formats. [Relational data in `_raw`](data-contracts.md#relational-data-in-_raw) explains how consumers handle unvalidated data in `_raw`.

## Custom Shapes (deprecated)

{% hint style="warning" %}
Custom payload shapes are deprecated, like relational data models. Existing ones keep working, but do not define new ones. Publish relational data to `_raw` instead, as shown in [Relational Data](#relational-data).
{% endhint %}

A custom shape groups several typed fields into one payload. Payload shapes have no UI component. They are viewed, created and edited in `config.yaml` only, under the `payloadShapes:` section. To open it, select your instance under **Instances**, press `...`, then **Config File**.

### Defining Custom Shapes

```yaml
payloadShapes:
  work-order:    # Shape name (referenced in models)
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

**Key points:**
- Field types are `string`, `number`, `boolean` (see [Data Model Type Definitions](../../reference/data-model-type-definitions.md))
- All fields are required
- Shape names must be unique

### Using Custom Shapes in Models

A data model references a custom shape like a built-in one:

```yaml
dataModels:
  - name: work-order
    version:
      v1:
        structure:
          create:
            _payloadshape: work-order    # Custom shape for new orders
          update:
            _payloadshape: work-order    # Same shape for updates
          delete:
            _payloadshape: work-order    # Or simplified delete shape
```

This creates topics like:
- `enterprise.site._work_order_v1.create` - New work orders
- `enterprise.site._work_order_v1.update` - Update existing orders
- `enterprise.site._work_order_v1.delete` - Delete orders

## Relationship to Other Components

Payload shapes are referenced by [data models](data-models.md), which are then enforced by [data contracts](data-contracts.md).

## Next Steps

- **Define structure**: [Data Models](data-models.md) - Create hierarchies using shapes
- **Enforce validation**: [Data Contracts](data-contracts.md) - Make shapes mandatory
- **Build pipelines**: [Data Flows](../data-flows/) - Process data with bridges
