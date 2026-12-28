# Step 4: Validate Data

> **Prerequisite:** You should have multiple tags flowing from [Step 3](2-organize-data.md). If not, complete that first!

## The Problem

Right now, ALL your data goes into `_raw` - no validation:
- DB1.DW20 could suddenly send "hello" instead of a number
- A typo in a tag name creates a second topic for the same value

A data model prevents both. It defines the names and the data type of each value, and its data contract rejects everything else. It does not check units or value ranges.

## Part 1: Create Your First Data Model

Let's create a model for a CNC machine's vibration data.

### Add a Data Model

1. Go to **Data Models** → **Add Data Model**
2. **Instance:** Select your instance
3. **Name:** `cnc`
4. **Description:** "CNC machine vibration monitoring"

### Define the Structure

In the **Data Model Structure** section, add this YAML:

```yaml
vibration:
  x-axis:
    _payloadshape: timeseries-number
  y-axis:
    _payloadshape: timeseries-number
```

**What this means:**
- Your CNC model has a `vibration` folder
- Inside are two measurements: `x-axis` and `y-axis`
- Both must be numbers (enforced automatically!)

![Data Model Creation](./images/3-models-cnc.png)

Click **Save & Deploy**.

![Data Model List](./images/3-models.png)

💡 **Behind the scenes:** The system automatically creates a data contract called `_cnc_v1`. This contract will enforce your model's structure. [Learn more about data contracts →](../usage/data-modeling/data-contracts.md)

## Part 2: Use Your Model in a Bridge

### Find Your Contract Name

1. Go to **Contracts** tab
2. Find `_cnc_v1` - this was auto-generated from your model
3. Note the structure it expects

![Contract View](./images/3-contracts.png)

### Update Your Bridge

Go back to your S7 bridge from Step 3. In the **Always** section, change:

```javascript
// OLD: Everything goes to _raw
msg.meta.data_contract = "_raw";
```

To:

```javascript
// NEW: Everything goes to our validated model
msg.meta.data_contract = "_cnc_v1";
```

![Incorrect Processing Setup](./images/3-bridge-cnc-wrong.png)

Click **Save & Deploy**.

## Part 3: Experience Validation (It Will Fail!)

![Deployment Failed](./images/3-bridge-cnc-deploy-failed.png)

**Your deployment fails!** Look at the error:

```text
schema validation failed for message with topic 'umh.v1.enterprise.sksk._cnc_v1.DB1.DW20':
Valid virtual_paths are: [vibration.x-axis, vibration.y-axis].
Your virtual_path is: DB1.DW20
Fix: Update the bridge to set meta.virtual_path to 'vibration' and meta.tag_name to 'x-axis' or 'y-axis'
```

The data contract accepts only the structure of the model. Your S7 address `DB1.DW20` doesn't match the expected paths `vibration.x-axis` or `vibration.y-axis`.

The bridge must become healthy before the deployment times out. Rejected messages keep it degraded, so umh-core restores the previous configuration.

## Part 4: Fix with Smart Routing

Instead of forcing ALL data into the model, let's be selective. Change your **Always** section back:

```javascript
// Most data stays unvalidated
msg.meta.data_contract = "_raw";
msg.meta.tag_name = msg.meta.s7_address;
return msg;
```

Now update your condition for DB1.DW20:

```javascript
// Special handling for DB1.DW20: Route to validated model
msg.payload = parseFloat(msg.payload) * 1.0;
msg.meta.data_contract = "_cnc_v1";  // Use validated model
msg.meta.virtual_path = "vibration";  // Required: matches model structure
msg.meta.tag_name = "x-axis";         // Required: matches model field
msg.meta.unit = "raw";
return msg;
```

![Correct Processing Setup](./images/3-bridge-cnc-processing-correct.png)

**What this does:**
- DB1.DW20 → Validated as `vibration.x-axis` in CNC model
- All other tags → Continue to `_raw` (no validation)

Click **Save & Deploy**. Now it succeeds!

## Part 5: Success! View Your Validated Data

![Topic Browser with Validated Data](./images/3-topic-browser-correct.png)

In **Topic Browser**, you now see:
```text
enterprise.sksk._cnc_v1.vibration.x-axis    [12345]  ✓ Validated
enterprise.sksk._raw.DB1.S30.10             ["text"]  (Unvalidated)
enterprise.sksk._raw.DB3.I270               [789]     (Unvalidated)
```

**How validation works:**
- The data contract `_cnc_v1` accepts only numbers for `x-axis`
- If someone sends text, it's rejected at the bridge
- Other data flows normally through `_raw`

## Concepts Learned

Building on previous guides, you now understand:

- **Data Models** - Reusable templates defining data structure
- **Data Types** - Which values a field accepts (timeseries-number, etc.)
- **Schema Validation** - Automatic enforcement at the bridge
- **Auto-generated Contracts** - Models create contracts like `_cnc_v1`
- **Validation Errors** - A deployment fails while the bridge publishes data that doesn't match
- **Selective Validation** - Route specific data to validated models

## What's Next?

- [Deployment Guide](../production/about.md) - Sizing, security, monitoring
- [Data Modeling](../usage/data-modeling/README.md) - Which data to model, and versions of a model
- [Stand-alone Flows](../usage/data-flows/stand-alone-flow.md) - Calculate values from several devices

