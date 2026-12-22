# Message Format: Time-Series and Relational

A message has one of two formats: **Time-Series** for individual sensor readings or **Relational** for structured business data.

## Quick Reference

| Type | Structure | Use Case | Example |
|------|-----------|----------|---------|
| **Time-Series** | `{"timestamp_ms": int, "value": any}` | Sensor readings, machine states | Temperature, pressure, status |
| **Relational** | `{...any JSON object...}` | Business records, work orders | Batch data, quality reports |

## Time-Series Data

Individual sensor values with timestamps. One value per message.

**Format:**
```json
{
  "timestamp_ms": 1733904005123,
  "value": 42.5
}
```

**Requirements:**
- Must have exactly `timestamp_ms` and `value` keys
- `timestamp_ms`: Integer or float without fraction
- `value`: number, boolean, or string (see [Data Types](../data-modeling/data-types.md))
- No additional keys allowed
- Max size: 1MiB

**Examples:**
```json
// Temperature reading
{"timestamp_ms": 1733904005123, "value": 23.4}

// Machine state
{"timestamp_ms": 1733904005123, "value": "running"}

// Boolean sensor
{"timestamp_ms": 1733904005123, "value": true}
```

## Relational Data

Structured records with multiple fields, such as work orders. Publish relational data to `_raw`.

**Format:**
```json
{
  "field1": "value1",
  "field2": 123,
  "nested": {
    "field3": true
  }
}
```

**Requirements:**
- Must be a JSON object (not array or primitive)
- Can have any keys and nested structure
- Max size: 1MiB

**Examples:**
```json
// Work order
{
  "order_id": "WO-2024-001",
  "product": "Widget-A",
  "quantity": 1000,
  "timestamp_ms": 1733904005123
}

// Quality inspection
{
  "batch_id": "B-2024-12-01",
  "measurements": {
    "length_mm": 100.2,
    "width_mm": 50.1,
    "weight_g": 250.5
  },
  "passed": true,
  "inspector": "John Doe"
}
```

## The "One Tag, One Topic" Rule

Each sensor value gets its own topic, so a consumer subscribes only to the tags it needs and never has to merge values that arrive at different times.

**Instead of:**
```
Topic: umh.v1.acme.plant._raw.weather
Payload: {"temperature": 23.4, "humidity": 42.1}
```

**Use:**
```
Topic: umh.v1.acme.plant._raw.weather.temperature
Payload: {"timestamp_ms": 1733904005123, "value": 23.4}

Topic: umh.v1.acme.plant._raw.weather.humidity
Payload: {"timestamp_ms": 1733904005123, "value": 42.1}
```

## Next Steps

- [Bridges](../data-flows/bridges.md) - Read from external systems into the UNS
- [Calculate New Values with a Data Model](../data-modeling/stream-processors.md) - Aggregate time-series data into business models
- [Data Models](../data-modeling/data-models.md) - Define the structure of time-series data
