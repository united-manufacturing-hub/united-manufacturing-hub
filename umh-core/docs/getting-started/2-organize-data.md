# Step 3: Organize Data

> **Prerequisite:** You should have data flowing from [Step 2](1-connect-data.md). If not, go back and complete that first!

## Understanding Messages

When data flows through bridges, each message contains:
- **payload**: The actual data value
- **meta**: Information about the message (source, destination, tag names, etc.)

In the processing code, you'll work with these as `msg.payload` and `msg.meta`.

## The Challenge

Right now you have one measurement going to one place:
```text
enterprise.siteA._raw.my_data
```

But real PLCs have:
- Hundreds of data points with various address formats
- Different data types (numbers, strings, booleans)
- Multiple machines on the same line

You don't need to map each tag by hand. In this step, the address of a tag in the PLC becomes its name in UMH.

## Part 1: Connect a Real PLC (Or Simulate One)

### Create a New Bridge for a Real PLC

This step uses Siemens S7 as an example. Other protocols work the same way, with their own input settings.

1. Go to **Data Flows** → **Add Bridge** → **From Scratch** and pick the **s7comm** template (or the one for your protocol)
2. **Name:** `s7-plc`
3. **IP Address / Port:** The address of your PLC, for example `192.168.1.100` and `102`

The rack and slot of the PLC are settings of the read flow's input, shown below.

![Protocol Selection](./images/2-protocol.png)

### Configure What to Read

In the **Input** section, you'll see protocol-specific settings:

```yaml
s7comm:
    addresses:
        - DB1.DW20      # Example address
        - DB1.S30.10    # Another address
        - DB3.I270      # Third address
    tcpDevice: '{{ .IP }}'
    rack: 0
    slot: 1
```

![S7 Input Configuration](./images/2-input.png)

### Automatic Tag Mapping

In the **Processing** section, look at the **Always** code:

```javascript
// Set location from bridge config
msg.meta.location_path = "{{ .location_path }}";

// Use _raw (no validation - data passes through as-is)
msg.meta.data_contract = "_raw";

// Key concept: Protocol address becomes the tag name automatically
msg.meta.tag_name = msg.meta.s7_address;  // For OPC UA: msg.meta.opcua_tag_name

// Pass the value through
msg.payload = msg.payload;

return msg;
```

**Key line:** `msg.meta.tag_name = msg.meta.s7_address`

Each protocol provides its address in metadata:
- Siemens S7: `msg.meta.s7_address`
- OPC UA: `msg.meta.opcua_tag_name`
- Modbus: `msg.meta.modbus_address`

The addresses automatically become tags - no manual mapping needed!

### Template Variables

When you entered your PLC's IP address in the Connection settings, it automatically became available as `{{ .IP }}` in your configuration code. Template variables connect your Connection settings to the processing code:
- `{{ .IP }}` - The IP address you entered in Connection settings
- `{{ .PORT }}` - The port you entered in Connection settings
- `{{ .location_path }}` - The location from Bridge configuration

This makes configurations reusable across different sites - just change the Connection settings and the template variables update automatically.

Learn more: [Template Variables](../reference/variables.md)

Click **Save & Deploy**.

### See Your PLC Data

In **Topic Browser**, you now see one topic per address:

```text
enterprise.sksk._raw.DB1.DW20     [12345]
enterprise.sksk._raw.DB1.S30.10   ["Product ABC"]
enterprise.sksk._raw.DB3.I270     [789]
```

The bridge reads the addresses you listed in the input, and each one becomes a tag. Other protocols publish the names of their tags. Characters that a topic does not allow are replaced with `_`.

![Topic Browser DB1.DW20](./images/2-topic-browser-DB1.DW20.png)

## Part 2: Special Handling with Conditions

Some PLC tags need special treatment - scaling, unit conversion, or validation. Let's use **Conditions** to handle specific addresses differently.

### Add Your First Condition

1. Below the **Always** section, click **Add Condition**
2. **If Condition:** `msg.meta.s7_address == "DB1.DW20"` (use the appropriate metadata field for your protocol)
3. **Then Action:**

```javascript
// Scale the value and add engineering unit
msg.payload = parseFloat(msg.payload) * 1.0;
msg.meta.unit = "bar";  // This is pressure in bar
return msg;
```

### Add Another Condition for String Data

1. Click **Add Condition** again
2. **If Condition:** `msg.meta.s7_address == "DB1.S30.10"`
3. **Then Action:**

```javascript
// Clean up string data
msg.payload = msg.payload.trim();
msg.meta.unit = "Text";  // Mark as text data
return msg;
```

![Processing Conditions](./images/2-processing.png)

### What Conditions Do

- **Always section:** Runs for EVERY tag (sets basics)
- **Conditions:** Run ONLY for specific tags (special handling)

You can handle hundreds of tags with just a few conditions for the special cases.

### View the Enhanced Data

In **Topic Browser**, click on `DB1.DW20`. Notice:
- The value might be scaled
- **Metadata** now shows `unit: "bar"`
- Special handling applied ONLY to this tag

![Metadata View](./images/2-topic-browser-metadata-raw.png)

## Part 3: Organize with Virtual Folders

Right now all tags are at the root level. Let's organize them into logical folders using virtual paths.

### Add Organization with Conditions

1. **Add Condition** for production data
2. **If Condition:** `msg.meta.s7_address.startsWith("DB1")`
3. **Then Action:**

```javascript
// Group all DB1 data under "production" folder
msg.meta.virtual_path = "production";  // Creates organizational folder
return msg;
```

4. **Add Condition** for quality data
5. **If Condition:** `msg.meta.s7_address.startsWith("DB3")`
6. **Then Action:**

```javascript
// Group all DB3 data under "quality" folder
msg.meta.virtual_path = "quality";  // Creates organizational folder
return msg;
```

### The Result: Organized Folders

In **Topic Browser**, your data is now organized:

```text
enterprise.sksk._raw.production.DB1.DW20     [12345]
enterprise.sksk._raw.production.DB1.S30.10   ["Product ABC"]
enterprise.sksk._raw.quality.DB3.I270        [789]
```

- All DB1 tags → production folder
- All DB3 tags → quality folder
- Automatically organized by data block

You organize entire data blocks with one condition, not individual tags.

## Part 4: Route to Different Machines

What if different data blocks belong to different machines? Let's route them!

### Dynamic Location Routing

Add conditions to route data blocks to different machines:

1. **Add Condition** for Machine 1
2. **If Condition:** `msg.meta.s7_address.startsWith("DB1")`
3. **Then Action:**

```javascript
// DB1 belongs to machine-1
msg.meta.location_path = "{{ .location_path }}.machine-1";
msg.meta.virtual_path = "sensors";
return msg;
```

4. **Add Condition** for Machine 2
5. **If Condition:** `msg.meta.s7_address.startsWith("DB3")`
6. **Then Action:**

```javascript
// DB3 belongs to machine-2
msg.meta.location_path = "{{ .location_path }}.machine-2";
msg.meta.virtual_path = "quality";
return msg;
```

### Result

**ONE bridge now routes to MULTIPLE machines:**

```text
enterprise.sksk.machine-1._raw.sensors.DB1.DW20     [12345]
enterprise.sksk.machine-1._raw.sensors.DB1.S30.10   ["Product ABC"]
enterprise.sksk.machine-2._raw.quality.DB3.I270     [789]
```

## Understanding the Complete Picture

You now control every part of the topic:

`umh.v1.enterprise.sksk.machine-1._raw.sensors.DB1.DW20`

```mermaid
flowchart LR
    subgraph Fixed["fixed"]
        A["umh.v1"]
    end
    subgraph Location["location_path"]
        B["enterprise.sksk.machine-1"]
    end
    subgraph Virtual["virtual_path"]
        D["sensors.DB1"]
    end
    subgraph Tag["tag_name"]
        E["DW20"]
    end
    A --> B --> C["_raw"] --> D --> E
```

- **location_path**: WHERE the device is (can be dynamic)
- **virtual_path**: HOW you organize (folders for grouping)
- **tag_name**: WHAT you're reading (automatic from S7 address!)

[Topic Convention](../usage/unified-namespace/topic-convention.md) explains every part of a topic.

## Concepts Learned

Building on previous guides, you now understand:

- **Template variables** - Dynamic configuration using `{{ .IP }}`, `{{ .PORT }}`, `{{ .location_path }}`
- **Message structure** - msg.meta (metadata) and msg.payload (actual value)
- **Conditions** - If-then rules in Tag Processor for special handling
- **virtual_path** - Additional folder organization within topics
- **Dynamic routing** - One bridge serving multiple locations
- **Automatic tag mapping** - Protocol addresses become tag names automatically
- **Metadata** - Additional context in msg.meta (units, sources, custom fields)

## What's Next?

You can now:
- Connect entire PLCs with one bridge
- Organize hundreds of tags with a few conditions
- Route to different locations dynamically

Nothing checks the data yet. If DB1.DW20 sends text instead of a number, it still reaches every system that uses it. [Step 4: Validate Data](3-validate-data.md) adds that check.
