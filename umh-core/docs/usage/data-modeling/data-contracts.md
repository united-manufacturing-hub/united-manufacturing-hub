# Data Contracts

> This article assumes you've completed the [Getting Started guide](../../getting-started/) and understand the [data modeling concepts](README.md).

Data contracts are the enforcement mechanism that makes data models mandatory. Without a contract, models are just documentation - contracts make validation happen.

Data contracts are a [product feature](../../product-features-and-supported-paths.md).

## Overview

In the [component chain](README.md#the-component-chain), contracts sit between models and execution:

```mermaid
flowchart LR
    A["Data Types"] --> B["Data Models"] --> C["Data Contracts"] --> D["Data Flows"]
    C -.- N["Enforcement happens here"]
```

When you specify a data contract in a bridge, the UNS output plugin validates every message against the associated model.

The Management Console provides read-only access to contracts:

![Contracts List](./images/data-contracts.png)

**What you see in the UI:**
- **Name**: Contract identifier (e.g., `_cnc_v1`, `_pump_v2`)
- **Instance**: Which UMH Core instance owns the contract
- **Model**: The model and version being enforced (e.g., `cnc (v1)`)
- **Stream Processors**: Count of processors using this contract

Search the list to find a contract by name, instance or model.

### Auto-Creation via UI

Contracts cannot be created directly in the Management Console. When you create a model in the UI, it automatically generates a matching contract:

1. Create model `pump` version `v1` in UI
2. System auto-creates contract `_pump_v1`
3. Contract immediately available for use in bridges

## Configuration

Access configuration via: Instances → Select instance → `...` → Config File

Contracts are immutable once created. Deletion is done through `config.yaml`.

### Basic Structure

```yaml
dataContracts:
  - name: _pump_v1          # Contract name (used in bridges)
    model:
      name: pump            # References a data model
      version: v1           # Specific version to enforce
```

### Naming Convention

A contract is named `_<model>_v<version>`, such as `_pump_v1`, `_temperature_sensor_v2` or `_workorder_v1`. Only the built-in contracts `_raw` and `_historian` have no version. [Topic Convention](../unified-namespace/topic-convention.md#data-contract) explains where the contract sits in a topic.

## Enforcement Mechanism

### Where Validation Happens

```mermaid
flowchart LR
    A["Bridge"] --> B["UNS Output Plugin"] --> C{"Contract Check"} --> D["Kafka/Redpanda"]
    C -.- N["Validation happens here"]
```

The UNS output plugin (`output: uns: {}`) performs validation:

1. **Reads metadata**: Extracts `data_contract` from message
2. **Looks up contract**: Finds the associated model
3. **Validates structure**: Checks topic path matches model
4. **Validates payload**: Ensures data types match shapes
5. **Result**:
   - ✅ Valid → Message published to topic
   - ❌ Invalid → Whole batch rejected, flow degraded

### Validation Failures

The `uns` output publishes messages in batches. A batch closes at 100 messages or after 100 ms, whichever comes first, so it often holds the messages of several reads. If one message in a batch fails validation, the `uns` output rejects the whole batch and publishes none of its messages, the valid ones included.

The flow's **Logs** show one error line for each rejected batch. The line gives the position of the invalid message in the batch, its topic and the reason:

```text
level=error msg="Failed to send message to uns: message 3 (topic 'umh.v1.enterprise.site._pump_v1.pressure'): schema validation failed for contract '_pump' version 1 against all available schemas. Last error: …"
```

The output error count in the flow's **Metrics** goes up by one for each rejected batch, not for each message. The log line and the count both make the flow degraded, and a bridge shows `degraded_dfc`. [Data Flow Shows Degraded](../data-flows/data-flow-shows-degraded.md) explains how to find the cause and clear the state.

## Contract Types

### The Special _raw Contract

```javascript
// No explicit definition needed - always available
msg.meta.data_contract = "_raw";
```

- Accepts any structure
- No validation performed
- Use for exploration and development, and for [relational data](#time-series-and-relational-data)
- Bridge never goes degraded from data issues

### Model-Based Contracts

```yaml
dataContracts:
  - name: _pump_v1
    model:
      name: pump
      version: v1
```

- Enforces exact model structure
- Validates the [data type](data-types.md) of every field
- Rejects non-conforming messages
- Use for production systems

## Time-series and relational data

Time-series data holds one value per message, such as a temperature. Relational data holds one record with several fields per message, such as a production order. [Message Format](../unified-namespace/payload-formats.md) explains both formats.

Data contracts are supported for time-series data. Relational data models are deprecated, and the Management Console creates only time-series data models. Use the built-in `_raw` contract for relational data. It holds relational data but does not validate it.

A data contract belongs to one of three categories. [Support Status of Features](../../product-features-and-supported-paths.md) explains what we promise for each:

| Category | Contracts | Validated | Payloads |
|---|---|---|---|
| User-defined, a product feature | A contract of a data model, such as `_pump_v1` | Yes | Time-series. Existing relational data models, which are deprecated, also validate their records. |
| Built-in, a supported path | `_raw` and `_historian` | No | Any, time-series or relational. The [Historian](../historian/README.md) stores only time-series data and drops the rest. |
| Not declared, a provisional path | A contract that is not declared under `dataContracts:` in `config.yaml`, such as `_mes_order` | No | Any |

Which flows accept which category:

| Flow | User-defined | Built-in | Not declared |
|---|---|---|---|
| Read flow | Yes | Yes | Only in `config.yaml`. The Management Console does not offer it. |
| [Write flow](../data-flows/write-flow.md) | Yes | Yes | No, unless the [emergency setting](../data-flows/write-flow-topics-rejected.md#emergency-setting-bypass-write-flow-validation) is on |
| [Stand-alone flow](../data-flows/stand-alone-flow.md) | Yes | Yes | Yes. The Management Console asks for confirmation when it detects the contract name. |

### Relational data in `_raw`

The [supported path](../../product-features-and-supported-paths.md#supported-paths) for relational data is the built-in `_raw` contract. `_raw` accepts any payload and does not validate it. A read flow or a stand-alone flow publishes the records in `_raw`, for example at `umh.v1.acme.cologne.packaging._raw.mes.order`.

In a read flow, a `nodered_js` processor sets the topic and the record. This one publishes to `umh.v1.<location path>._raw.work_order.create`:

```javascript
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

Because nothing validates the data in `_raw`, every consumer checks the fields it needs. A [write flow](../data-flows/write-flow.md#relational-data) does this in **Processing**.

### Contracts that are not declared

A stand-alone flow can publish relational data with a data contract that is not declared under `dataContracts:`, such as `_mes_order`. This is a [provisional path](../../product-features-and-supported-paths.md#provisional-paths). UMH Core publishes these messages without validation.

A write flow cannot subscribe to such a contract. The Management Console does not offer it on the **UMH Topics** card, and [topic validation](../data-flows/write-flow.md#topic-validation) rejects a topic pattern that names it. Move such setups to `_raw`.

## Examples

### Simple Device Contract

```yaml
# Model definition
dataModels:
  - name: temperature-sensor
    version:
      v1:
        structure:
          celsius:
            _payloadshape: timeseries-number

# Contract (auto-created or manual)
dataContracts:
  - name: _temperature-sensor_v1
    model:
      name: temperature-sensor
      version: v1
```

Usage in a bridge:

```javascript
msg.meta.data_contract = "_temperature-sensor_v1";
msg.meta.tag_name = "celsius";
msg.payload = 23.5;
```

## Relationship to Stream Processors

[Stream processors](../data-flows/stream-processor.md) are deprecated. For new calculations, use a [stand-alone flow](../data-flows/stand-alone-flow.md) instead. In the Management Console, an existing one shows the data contract of its result. In `config.yaml`, the stream processor names the data model and its version instead, and its result is validated against the matching contract, such as `_pump_v1` for version `v1` of `pump`.
