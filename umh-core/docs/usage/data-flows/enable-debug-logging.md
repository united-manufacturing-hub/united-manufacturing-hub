# Enable debug logging

This guide turns on debug logging for one bridge, so its log shows more detail while you look for a connection or data problem. The bridge editor in the Management Console has no setting for it, so you change the bridge in `config.yaml`, as [Edit the config file](../instances/edit-the-config-file.md) describes.

{% hint style="warning" %}
Saving a change to `debug_level` restarts the bridge's read flow and write flow. The bridge stops reading from and writing to the external system until both flows run again.
{% endhint %}

## Step 1: Set `debug_level` on the bridge

The bridge's YAML is under `protocolConverter:` in `config.yaml`. Set `debug_level: true` on the bridge itself, next to `name`. Inside `protocolConverterServiceConfig` the key has no effect.

```yaml
protocolConverter:
  - name: my-plc-bridge
    debug_level: true  # Detailed logging while troubleshooting (default: false)
    # ... the rest of the bridge, as in the full example on Bridges
```

With debug logging on, the bridge's read flow and write flow log at the DEBUG level instead of INFO. For OPC UA, umh-core also sets the `OPC_DEBUG` environment variable to `debug`, so the OPC UA client adds its own debug output.

## Step 2: Read the debug logs

Open the bridge and select **Logs**.

## Step 3: Turn debug logging off

Set `debug_level` back to `false` when you are done. Debug logging writes much more log data, and umh-core analyses every log line, so it costs CPU.

[Bridges: Configuration](bridges.md#configuration) describes `debug_level` and the other keys of a bridge.
