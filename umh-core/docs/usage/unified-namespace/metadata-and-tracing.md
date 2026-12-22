# Message Metadata

The metadata of a message says where the message came from. To see it, select a topic in the [Topic Browser](topic-browser.md#details) and open the **Details** tab.

A bridge adds these fields, among others:

| Field | What it holds | Example |
|---|---|---|
| `bridged_by` | The bridge that published the message | `protocol-converter_pump-bridge` |
| `location_path` | The location path of the topic | `enterprise.chicago.packaging.line-1.pump-01` |
| `data_contract` | The data contract of the topic | `_pump_v1` |
| `umh_topic` | The full topic | `umh.v1.enterprise.chicago.packaging.line-1.pump-01._pump_v1.inlet_temperature` |

The input of the bridge adds its own fields. An S7 bridge adds `s7_address`, the address of the tag in the PLC, such as `DB1.DW20`. The [benthos-umh docs](https://docs.umh.app/benthos-umh/input) list the fields of each protocol.
