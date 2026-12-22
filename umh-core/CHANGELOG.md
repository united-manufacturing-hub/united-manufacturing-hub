# Changelog

## [0.45.15]

### Improvements

- Siemens S7 input (s7comm) reads addresses as TIA Portal shows them, such as `DB5.DBD4`, `MW12` or `I0.1`, in capitals or lowercase, and reads LReal, WString, S5Time, Date, TOD, LTOD, DT, LDT and DTL with a `:type=` option, for example `DB5.DBB12:type=LReal`. Dates and times arrive as ISO 8601 text, S5Time as milliseconds. Addresses in the old format, such as `DB1.DW20`, still work; at startup the log names, for each of them, the new-format address to use instead, where one exists. An old address that reads the same bytes as a new-format one is not read, and the log says so; addresses that read some of the same memory are named in a warning at startup. Counters keep the old format only (`C5` is refused); timers can also use the new format (`T3`). An old-format counter or timer address, such as `C.W5` or `T.W3`, reads the wrong counter or timer unless you set the Early access flag `compatibility.correct_counter_timer_reads`. Each message also carries the new metadata field `s7_unified_address` with the address as configured.
- Updated the bundled Redpanda Connect components from v4.120.0 to v4.123.0. See the [Redpanda Connect v4.121.0](https://github.com/redpanda-data/connect/releases/tag/v4.121.0), [v4.122.0](https://github.com/redpanda-data/connect/releases/tag/v4.122.0) and [v4.123.0](https://github.com/redpanda-data/connect/releases/tag/v4.123.0) release notes for the full list
- Updated the bundled Redpanda Connect core (redpanda-data/benthos) from v4.85.0 to v4.86.0. See the [Benthos v4.86.0 changelog](https://github.com/redpanda-data/benthos/blob/v4.86.0/CHANGELOG.md) for the full list
- Kafka input (kafka_franz) and Redpanda input (redpanda) can now start a partition with no committed offset from a chosen time. Set `start_offset: timestamp` and the new `start_timestamp` to an RFC 3339 time, such as `2026-01-01T00:00:00+01:00`, and the partition starts from its first record at or after that time, or from its end when no record is that new. Before, `start_offset` offered only `earliest`, `latest` and `committed`
- SFTP output (sftp) whose `codec` is `all-bytes` (the default) can now write each message through a temporary file: with `atomic_writes: true`, the output writes a hidden temporary file in the target directory and renames it to the target path, so a reader of the target path never sees an empty or partial file. A reader whose glob pattern also matches dot-prefixed names, such as `/upload/*`, can still see the temporary file itself. Before, a reader watching the target path could see a file before its data was written
- SFTP output (sftp) whose `codec` is `all-bytes` (the default) now closes the target file after each message, and a message written to a path that already has a file replaces that file. Before, every message was appended to the target file, so all messages of a batch ended up in one file. To keep messages accumulating in one file, set `codec` to `append`, which writes each message to the end of the file
- Siemens S7 input (s7comm) now stops at startup when an address declares a string longer than 254 characters, such as `DB1.S0.300`; a Siemens string holds at most 254 characters. The startup log names each such address. Shorten its declared string length to at most 254 characters

### Fixes

- OPC UA output (opcua): the read-back, which reads each node again after writing it, acknowledged every message without writing anything to the machine when `handshake.maxWriteAttempts` was 0. That config now refuses to start and names the field; set it to 1 or more. The output also refuses to start with `handshake.readbackTimeoutMs` below 1 or above 3600000 while `handshake.enabled` is true, and with `handshake.timeBetweenRetriesMs` below 0 or above 3600000 while `handshake.maxWriteAttempts` is above 1
- The Hardware ID on the Container card shows N/A when umh-core cannot create the ID, instead of hwid-12345, a value that every instance with the same failure shared
- Schema Registry decode processor (schema_registry_decode) now decodes the Debezium Year (io.debezium.time.Year) and MicroTimestamp (io.debezium.time.MicroTimestamp) field types correctly. Before, a Year decoded to January 1 of 1970 plus its value, so a year of 2024 came out as 1 January 3994, and a MicroTimestamp before 1677 or after 2262 overflowed and decoded to a wrong time
- A processor that reshapes a batch of messages (a `mapping` that deletes messages, `split`, `group_by`, `group_by_value`, `select_parts`) now remembers which source message each returned message came from. Before, a returned message was treated as whichever message sat at its position in the batch, so a later failure was attributed to the wrong source message: that message was delivered again, and the message that had failed was acknowledged without being written
- try_catch processor (try_catch) no longer runs its `catch` processors on messages that did not fail when a processor within it expands one message into several. Before, those messages were also handled as if they had failed
- When an output rejects only some messages of a batch, only those messages are now treated as failed. Before, every message that shared a batch with them was treated as failed and delivered again
- An input with a `batching` policy no longer acknowledges a message that a processor expanded into several when any part but the first is rejected. Before, the input treated the whole original message as delivered and the rejected part was lost
- A value substituted for `${NAME}` in a config no longer ends the line it is on when it holds a carriage return (U+000D), next line (U+0085), line separator (U+2028) or paragraph separator (U+2029). Before, the rest of such a value was read as config. These characters are now escaped the same way a line feed already was, and a carriage return at the end of a value is removed
- Memory cache (memory) no longer rejects adding a key whose time to live has expired. Before, a `dedupe` processor that saw the same key again and again treated every message with that key as a duplicate and dropped it forever
- The output_sent metric now counts all the messages that the archive processor (archive) combined into one. Before, the count was lost inside the processor, so an archived batch counted as a single sent message
- A value substituted for `${NAME}` in a config that is not valid UTF-8 is now an error. Before, the value was read anyway. Make the value valid UTF-8

### Security updates

Update to reduce your attack surface.

- In the bridge (benthos-umh), github.com/coder/websocket, now v1.8.16 — reachable only through the Nanomsg input and output (nanomsg) with a `ws://` or `wss://` URL: a peer could make the bridge reserve far more memory than its WebSocket handshake carries, until it runs out of memory ([CWE-405](https://cwe.mitre.org/data/definitions/405.html), [GHSA-33vc-2298-wqj8](https://github.com/coder/websocket/security/advisories/GHSA-33vc-2298-wqj8)). Affects benthos-umh 0.17.0 through 0.22.0 — every umh-core from 0.45.5 through 0.45.14 bundles such a version. Update now.

### Early access

Early access features are off by default, aren't available to everyone yet, and can still change or break.

- OPC UA output (opcua): the programmable handshake confirms that the machine acted on a value, not only that the OPC UA server accepted it. You write the handshake your PLC expects, such as raising a request flag and waiting for the machine to confirm, as a short JavaScript script, and the output runs it for every message. A message counts as delivered only when your script reports success. Switch it on by setting `handshake.script`. Without a script, the output checks each write with the read-back as before. See the [OPC UA output docs](https://docs.umh.app/benthos-umh/output/opc-ua-output)
- Siemens S7 input (s7comm) with `compatibility.correct_counter_timer_reads: true` reads the counter or timer an address names. Without it, addresses such as `C.W5` and `T.W3` read counter 40 and timer 24, as before, and the input logs a warning that names each affected address at startup. Off unless you set it. The flag covers `W` and `I` only: an address such as `C.DW5` still reads counter 40, and the input names it in a warning. Switching it on changes the value of every `W` or `I` counter or timer address with a number other than 0. Read [Counters and timers in the old format](https://docs.umh.app/benthos-umh/input/siemens-s7#counters-and-timers-in-the-old-format) in the Siemens S7 input documentation first

## [0.45.14]

### Fixes

- The Management Console no longer flags valid switch, group_by, workflow and reject_errored configurations as invalid: the schemas this release ships describe a list of cases as a list, a workflow's ordered branch tiers as the list of lists they are, and a reject_errored output's child output as an allowed configuration. The ads input is listed as a UMH plugin in the exported schemas again, after the generated plugin registry had missed it.

### Security updates

Update to reduce your attack surface.

- github.com/coder/websocket, now v1.8.16 — reachable only through the Topic Browser GraphQL API, which is Early access and off by default. With it switched on, anyone who can reach its port could exhaust umh-core's memory with crafted WebSocket handshakes ([GHSA-33vc-2298-wqj8](https://github.com/coder/websocket/security/advisories/GHSA-33vc-2298-wqj8)).

### Early access

Early access features are off by default, aren't available to everyone yet, and can still change or break.

- UNS input (uns) with `compatibility.reliable_delivery: true` keeps every message in flight until your pipeline acknowledges it, and redelivers a rejected message until it is accepted instead of losing it. Two cases still lose readings: a processor that merges the batch in front of an output that rejects per message, and a record whose `kafka_key` header is empty or does not match your patterns. Off unless you set it. Enabling it changes the metrics the input emits, refuses some values the default engine accepts and drops keyless records, so read "What changes when you enable it" in the UNS input documentation first
- OPC UA input (opcua) and UNS input (uns): an unknown key in `compatibility`, such as a misspelled flag, logs a warning that names it and the keys the plugin recognizes. On the OPC UA input this replaces an info line

## [0.45.13]

### New Features

- Memory health on an instance's page now names why memory is degraded and what to do. To go back to the previous memory reading, recreate the container with `-e USE_FSMV2_MEMORY_MONITOR=false`
  ![Container card showing Memory degraded: Memory running near its limit, with the reason, what to do and the Technical Details](./changelog-images/2026-12-16-memory-health-cause.png)

### Improvements

- Lower CPU overhead per running flow. In a 10-flow test, monitoring overhead per flow dropped about 70%. The `component="benthos_monitor"` series stop appearing, so alerts on them no longer fire; see [Metrics](https://docs.umh.app/usage/instances/agent/metrics#fsmv1-metrics) to move alerts. To keep the previous monitoring, recreate the container with `USE_FSMV2_BENTHOS_METRICS=false`, because `docker restart` keeps the old environment.

### Fixes

- Bridges and stand-alone flows: when a flow was degraded by an error in its logs, the status `found error (clears in …)` could count down to 0s while the flow stayed degraded. The countdown now ends when the flow recovers
- When umh-core stopped checking the Historian's database connection, the Historian card on the Plugins tab turned degraded but still showed "Reachable: Yes", "Auth: Valid" and the latency of the last check. umh-core now leaves out these three values once the check result is older than 4.4 seconds, and leaves out the latency of a check that failed. With a Management Console release that includes the matching fix, the card shows "—" for each value it does not receive and still shows the database host and port
- Bridges with a write flow no longer run messages through JavaScript when the processing code is empty or only `return msg;`. This saves CPU per message.
- Output and processor errors no longer keep a flow degraded until its Benthos process restarts. Each stops counting 10 minutes after it happened, so the flow recovers without a restart 10 minutes after the last error, once its other checks pass. The `component="benthos_monitor"` series stop appearing, so alerts on them no longer fire; see [Metrics](https://docs.umh.app/usage/instances/agent/metrics#fsmv1-metrics) to move alerts. To keep the previous behaviour, recreate the container with `USE_FSMV2_BENTHOS_METRICS=false`, because `docker restart` keeps the old environment. See [Data Flow Shows Degraded](https://docs.umh.app/usage/data-flows/data-flow-shows-degraded).
- Bridges: improved the connection error shown when a device resets the connection

### Security updates

Update to reduce your attack surface.

- golang.org/x/net, now v0.65.0 in the umh-core binary ([CVE-2026-97044](https://go.dev/issue/82374), [CVE-2026-97047](https://go.dev/issue/82948)). A scan of the binary found no path into the flawed functions, so they were not reachable.

## [0.45.12]

### Fixes

- OPC UA input (opcua) and OPC UA output (opcua): `autoReconnect: false` was ignored — a bridge reconnected whatever the config said. The setting now takes effect. A bridge that sets it stops reconnecting: on an output, one network interruption then stops every later write to the machine until the bridge is restarted; on an input, subscription data stops arriving and a subscribe-timeout warning repeats every 3 seconds. An input still reconnects when a pull-mode read fails and through the `useHeartbeat` watchdog. To keep the behaviour you have now, remove `autoReconnect: false` from the bridge's config, or set it to `true`.
- OPC UA input (opcua) and OPC UA output (opcua): a bridge that kept failing to connect to a server that accepted the connection but did not answer used up one more CPU core with every attempt, until the bridge was restarted. Failed attempts now cost nothing once they end.
- OPC UA input (opcua) in subscribe mode: one bad answer from the server could stop data on every subscription until the bridge reconnected; against a server that answers every request at once, the bridge sent requests as fast as it could and kept a CPU core busy; after a reconnect a value could arrive twice; and after a reconnect, a server that stopped answering without closing the connection left the bridge waiting indefinitely, with no error and no reconnect. All four are fixed.
- OPC UA input (opcua) and OPC UA output (opcua): when the server refused the bridge's periodic security-token renewal, answered it for another secure channel, or never answered it, nothing happened until the old token expired and every request failed. The bridge now reconnects at once, or reports the connection as lost at once when autoReconnect is off.
- OPC UA input (opcua) and OPC UA output (opcua): when a server refused a connection or faulted the channel, the bridge saw EOF instead of the server's reason, so the logs could not say why a connection failed. The error log now shows the status the server sent, for example Bad_SecurityChecksFailed, and the reads and writes in flight fail with the status the server's error carries.
- OPC UA input (opcua): a node whose value carried one of the OPC UA built-in type ids 26 through 31, which the standard reserves but requires decoders to accept, failed the whole read with an invalid-type-id error instead of delivering the value. Such a value now arrives as a byte string.
- OPC UA input (opcua) and OPC UA output (opcua): closing the connection to a server that had stopped reading took up to the request timeout, 10 s by default, before the bridge gave up, delaying every reconnect and shutdown. The connection's reader now stops at once.

### Security updates

Update to reduce your attack surface.

- github.com/dlclark/regexp2, removed and replaced by github.com/dlclark/regexp2/v2 v2.11.0 — reachable only through the Text chunker processor (`text_chunker`) ([CVE-2026-77299](https://www.cve.org/CVERecord?id=CVE-2026-77299), [GHSA-wq9v-j77v-qr26](https://github.com/dlclark/regexp2/security/advisories/GHSA-wq9v-j77v-qr26)).
- The Go toolchain behind the bridge (benthos-umh), now 1.27.5, fixes six advisories in the standard library: four in the HTTP components (http_client, http, http_server) and the HTTPS proxy they can use (proxy_url) ([CVE-2026-97044](https://go.dev/issue/82374), [CVE-2026-97048](https://go.dev/issue/83243), [CVE-2026-97049](https://go.dev/issue/83244), [CVE-2026-97053](https://go.dev/issue/83349)), one in the JSON parsing a flow does ([CVE-2026-97050](https://go.dev/issue/83251)), and one in net/http's ReverseProxy, which no component in the bridge runs ([CVE-2026-97047](https://go.dev/issue/82948)).
- In the bridge (benthos-umh), golang.org/x/net, now v0.65.0, fixes the two of those advisories that also live in that module. Its copy reaches the bridge through the Snowflake output (snowflake_put) and Snowflake SQL connections, the GCP and Azure components, and OpenTelemetry's gRPC tracer ([CVE-2026-97044](https://go.dev/issue/82374), [CVE-2026-97047](https://go.dev/issue/82948)).
- k8s.io/client-go, now v0.37.4 — not reachable through benthos-umh: the Pulsar input and output (pulsar) use it only for AthenZ authentication, and the flaws are in parts the bridge does not contain ([CVE-2026-126533](https://www.cve.org/CVERecord?id=CVE-2026-126533), [CVE-2026-124275](https://www.cve.org/CVERecord?id=CVE-2026-124275)).
- github.com/gopcua/opcua, now v0.9.5 — reachable through the OPC UA input (opcua) and OPC UA output (opcua): a malicious OPC UA server, or anyone who can answer in its place, could strip the signature and encryption from a bridge's SignAndEncrypt connection, or take the connection over with a certificate of its own ([CWE-295](https://cwe.mitre.org/data/definitions/295.html), [CWE-757](https://cwe.mitre.org/data/definitions/757.html), [GHSA-4p79-qhmm-w2hf](https://github.com/gopcua/opcua/security/advisories/GHSA-4p79-qhmm-w2hf)), and crash the bridge when an input stops or starts a subscription ([GHSA-j7fm-9qq8-2q35](https://github.com/gopcua/opcua/security/advisories/GHSA-j7fm-9qq8-2q35)). Affects benthos-umh 0.21.0 and earlier — every released umh-core to date (through 0.45.11) bundles such a version. Update now. A bridge that pins the server with serverCertificateFingerprint now refuses a server whose certificate has changed; a bridge without the setting still connects. Update the setting after a planned certificate change on the server.
- github.com/tmc/langchaingo, now v0.1.17 — not reachable through benthos-umh: the Text chunker processor (`text_chunker`) uses only its text splitter, and the flaws are in parts the bridge does not contain ([GHSA-5q23-4rx8-fmjf](https://github.com/tmc/langchaingo/security/advisories/GHSA-5q23-4rx8-fmjf), [GHSA-h8gp-27cm-286g](https://github.com/tmc/langchaingo/security/advisories/GHSA-h8gp-27cm-286g), [GHSA-m7p2-3526-4m7j](https://github.com/tmc/langchaingo/security/advisories/GHSA-m7p2-3526-4m7j), [GHSA-hw6m-pf8v-r48h](https://github.com/tmc/langchaingo/security/advisories/GHSA-hw6m-pf8v-r48h), [GHSA-jfmf-g297-mmh9](https://github.com/tmc/langchaingo/security/advisories/GHSA-jfmf-g297-mmh9)).
- Text chunker processor (`text_chunker`) with `token_encoding` set no longer downloads its vocabulary from openaipublic.blob.core.windows.net when it starts, so it now starts on a device without internet access, where it used to fail. The built-in encodings are part of the bridge (benthos-umh), and the tokenizer behind this processor makes no outbound request. A firewall rule that allowed that host only for this processor can be removed.

## [0.45.11]

### Improvements

- EtherNet/IP input (ethernetip) with messagingMode unset now reads a controller that refuses to open a CIP connection: after the second connect attempt in a row that the controller refuses, it switches to unconnected messaging and logs the switch with the controller's reason. Until the switch, every connect asks for a CIP connection. After it, every connect reads without one and sends no Forward Open, so a controller that refused because it was momentarily out of connection slots stays on unconnected messaging until the bridge is restarted. It does not switch when the controller rejects the route path, whose error names the configured path, or the standard connection size, whose error names the controller's maximum when it reports one. Extended status 0x0318 (link address to self invalid) now counts as a route-path refusal too. It does not switch either while a configured tag may need more than the 498 bytes of data an unconnected reply carries; that error names the tags and what to change. Set messagingMode: connected to keep the previous behaviour, which never switches.
- EtherNet/IP input (ethernetip): a `struct` tag too large for one reply of the CIP connection is no longer published. Before, it was published cut off, holding only the bytes of the first reply, with nothing in the log. The input now skips the tag and warns `Skipping <tag>: partial transfer read of <tag>: structured tag types are not yet supported in fragmented reads`. On a CIP connection, a bridge whose only configured tags are such tags reconnects on every poll until the tags are changed. If you see this warning after the upgrade, read the struct's members as separate tags.
- EtherNet/IP input (ethernetip): a tag read the controller refuses with additional status words, such as a tag the connection may not reach, now fails with an error naming the controller's general status, e.g. `read of <tag> returned status Connection failure - A connection related service failed along the connection path.`, instead of an `unknown type` error. A refusal the controller sends without additional status words, such as the read of a misspelled tag, still reports a reply-parsing error; that is ENG-8653.

### Fixes

- A bridge that waits because CPU or memory is degraded no longer shows the whole health report as its reason. It shows a short reason that names every cause and what to do. When umh-core has no CPU or memory reading, the reason still shows the health message.
- When umh-core stopped checking the Historian's database connection, the Historian card on the Plugins tab kept showing the last result for 10 seconds. It now shows degraded after 4.4 seconds, the same limit the CPU card uses, with "historian monitor observation is stale (older than 4.4s)"
- The CPU card no longer briefly shows "CPU worker observation is stale" instead of the CPU figures after a single slow check. CPU readings and bridge connection probe results now count as outdated after 4.4 seconds instead of 3
- EtherNet/IP input (ethernetip): a refused connection showed only the general status, for example "Connection failure", so its cause could not be diagnosed. The error now also shows the controller's additional status codes, for example general status 0x01 with additional status 0x031C, and for a routing error the remaining path size.
- EtherNet/IP input (ethernetip): one failed attempt to open the CIP connection, such as a network blip while the bridge and the PLC started together, left the input on the small 511-byte connection instead of 4000 bytes until the bridge restarted, so a tag that needs more than 511 bytes took several requests per poll or did not fit at all. The input now drops to 511 bytes only when the controller refuses the large connection size or does not support it. A controller that refuses the large request for another reason, but would have accepted the standard one, no longer connects in connected mode; set `messagingMode: unconnected` for such a controller. That mode reads at most 498 bytes of data per tag: a fixed-size tag that needs more is refused by name when the input starts, and a user-defined type, an Add-On Instruction or a string, whose size only the controller knows, is logged by name on every read it does not fit.
- EtherNet/IP input (ethernetip): a controller that refused every connection was asked again about once a second, for hours. The input now waits longer after each refusal, up to one minute. When the controller rejects the connection path (general status 0x01 with extended status 0x0311, 0x0312 or 0x0315), its error asks you to check `path` and the chassis slot instead of suggesting unconnected messaging.
- EtherNet/IP input (ethernetip): a tag configured as `string` that the controller holds as another type, such as a user-defined type, could make the input reserve several gigabytes of memory for one read, or crash the bridge when configured as `arrayofstring`. Such a read now fails with `problem reading tag <tag>: string length <n> exceeds the <m> bytes available`.
- EtherNet/IP input (ethernetip): every read of a number or boolean array too large for one reply of the CIP connection failed. Such an array is now read in full, in several requests. An array of strings that large still fails, now with an error that says so.
- EtherNet/IP input (ethernetip): a `bool` tag that addresses a bit of a SINT, such as `MySint.3`, failed on every read with `value was a SINT, but bit 3 was requested`, and now reads the bit.
- EtherNet/IP input (ethernetip): a `bool` tag that addresses a bit past the end of its tag, such as `MyInt.20`, was published as `false` on every read. Such a read now fails with `bit 20 is out of range for 0xC3 - INT`. A bridge whose only configured tags are such tags reconnects on every poll until the tags are changed.
- For users testing the FSMv2 memory monitor (`USE_FSMV2_MEMORY_MONITOR=true`) or Benthos metrics (`USE_FSMV2_BENTHOS_METRICS=true`), the Memory card and data flows no longer briefly show stale or degraded after a single slow check
- Updated dependencies with known vulnerabilities:
  - Goja (github.com/dop251/goja), the JavaScript engine, now v0.0.0-20261122185237-35fdc4b88e39 — not reachable in earlier releases: the flaw needs a script to detach an ArrayBuffer, which their Goja version cannot do. A script in the Node-RED JavaScript Processor (nodered_js), the Tag Processor (tag_processor), the Stream Processor (stream_processor) or the JavaScript processor (javascript) therefore cannot trigger it ([GHSA-943p-h5rg-xv8p](https://github.com/dop251/goja/security/advisories/GHSA-943p-h5rg-xv8p))
  - github.com/dvsekhvalnov/jose2go, now v1.13.0 — reachable only in the macOS and Windows binaries, through the Snowflake driver's credential cache: the Snowflake output (snowflake_put) and Snowflake connections (`driver: snowflake`) in the SQL inputs, outputs and processors (sql_select, sql_insert, sql_raw, and the deprecated sql) and the SQL cache (sql) ([GHSA-q88m-9w28-3cc4](https://github.com/dvsekhvalnov/jose2go/security/advisories/GHSA-q88m-9w28-3cc4), [GHSA-43qx-4w4f-26x2](https://github.com/dvsekhvalnov/jose2go/security/advisories/GHSA-43qx-4w4f-26x2), [GHSA-84m4-fx54-2xwf](https://github.com/dvsekhvalnov/jose2go/security/advisories/GHSA-84m4-fx54-2xwf)). The Linux binaries and the Docker image do not contain it

  Update to reduce your attack surface.
- The application component now reports degraded when one of its monitors or other components has stopped reporting for about 4.4 seconds instead of 10, so alerts on its `degraded` state fire sooner
- EtherNet/IP input (ethernetip): an array tag configured with a negative length crashed the input on its first poll, and the restart crashed the same way. `benthos lint` and the input at startup now refuse such a tag, with an error that names it.

## [0.45.10]

### Improvements

- Historian reachability, query latency, disk usage, stored data span and failed jobs are now available as `umh_fsmv2_worker_historian_*` Prometheus metrics on port 8080.
- EtherNet/IP input (ethernetip) reads and logs the device information (vendor, device type, product code, serial and name) once, on its first successful connection, not on every reconnect. If the PLC drops the connection while the input reads the device information, that connection attempt fails, and the next attempt connects without reading it. A failed connection attempt logs one error line instead of two.
- EtherNet/IP input (ethernetip) can read tags without opening a CIP connection: set messagingMode: unconnected for controllers that refuse every Forward Open. It reads about 500 bytes of data per tag, and a tag of a fixed-size type that needs more is refused at startup.
- EtherNet/IP input (ethernetip): a path with an odd number of bytes, such as `1,0,1`, is now refused by `benthos lint` and at startup, so an input with such a path no longer starts after the upgrade. Check the path for a missing slot number first: the usual path is a port followed by a slot, such as `1,0`. If the odd path worked with your device, set `allowOddLengthPath: true`; the input then sends it as before and warns at startup. `benthos lint` also refuses a path with an element that is not a number from 0 to 255, which the input refuses at startup as well.
- Updated the bundled Redpanda Connect components from v4.118.0 to v4.120.0. See the [Redpanda Connect v4.119.0](https://github.com/redpanda-data/connect/releases/tag/v4.119.0) and [v4.120.0](https://github.com/redpanda-data/connect/releases/tag/v4.120.0) release notes for the full list
- Aerospike output (aerospike) is now available. It writes, replaces and deletes Aerospike records, with batching, TTL, generation checks and several authentication methods
- Bloblang method prune_empty removes null values, empty arrays and empty objects from a document, and is much faster than a recursive map that does the same
- Kafka inputs (kafka, kafka_franz) and Redpanda input (redpanda) now log a warning, at most every 10 seconds, when the output rejects their records, and count the rejected records per topic and partition in the kafka_nacks or redpanda_nacks metric. Before, a partition that kept replaying a rejected batch, or rejected records that `auto_replay_nacks: false` dropped, left no sign in the logs
- Azure Queue Storage input (azure_queue_storage) no longer deletes a message that the pipeline rejects. The queue now delivers it again right away, or after dequeue_visibility_timeout if the new reset_visibility field is false. Before, a rejected message was deleted from the queue and lost
- AWS DynamoDB CDC input (aws_dynamodb_cdc) with snapshot deduplication no longer skips change events for writes made just after the snapshot started when the host clock runs up to one minute ahead of AWS. Writes made in the minute before the snapshot start can now appear twice. If the host clock is further ahead, the input now logs a warning
- Redpanda output (redpanda) now writes up to max_in_flight batches at the same time. Before, it wrote one batch at a time, whatever max_in_flight was set to
- EtherNet/IP input (ethernetip) counts in a new `messages_dropped` metric each read that fails without losing the transport, and each value an interrupted poll had already read when a lost connection or a shutdown discarded it. Every drop carries a `reason` label, `skipped_read` for a read the poll skipped and `poll_interrupted` for a value an interrupted poll discarded, so a poll whose tags all fail no longer looks like a healthy stream that received nothing. A restart therefore adds one drop per tag the poll it interrupted had read, and the label keeps that routine event apart from a controller refusing reads.
- S7 input (s7comm): an address the PLC refuses, for example in a data block that does not exist or has optimized block access, no longer reads as 0. The input now sends no value for any of its addresses until you correct or remove the refused address. The log names the address and the PLC's reason.
- SFTP input (`sftp`): a path without wildcards is now used exactly as written in `paths`. Before, it was normalized, so `./in/a.csv` became `in/a.csv` and `/in//a.csv` became `/in/a.csv`. Such a path now appears as written in the `sftp_path` metadata, and with `watcher` enabled it is a new cache key, so a file already consumed is consumed once more. To keep the existing cache entries, write the path in its normalized form, e.g. `in/a.csv`. Paths that are already normalized and paths with wildcards do not change.

### Fixes

- When umh-core removed an FSMv2 component at runtime, the component's own `umh_fsmv2_worker_*` metrics stayed on the Prometheus endpoint with their last value until umh-core restarted, so an alert that was firing at that moment never resolved. umh-core now deletes them together with the component
- EtherNet/IP input (ethernetip) closes the TCP connection of every connection attempt that the PLC refuses, for example with CIP status 0x01 (connection failure). Before, each refused attempt left one more session open on the PLC. In our tests each stayed open for up to two minutes, and one input held about 120 sessions on the PLC. These sessions could use up the PLC's connection slots and lock out other clients, such as HMIs or SCADA systems.
- EtherNet/IP input (ethernetip) waits one `pollRate` before it reconnects if it lost the connection before it delivered the values of a poll. Before, a PLC that closed the connection on every read got a new session many times per second, whatever the `pollRate`. If the input has delivered at least one poll on the connection, it reconnects without that wait, as before.
- EtherNet/IP input (ethernetip): an empty path (`path: ''`) was refused at startup, so a device that needs no routing, such as a Micro820, could not be configured. A path written with spaces, such as `1, 0`, was refused too. Both are now accepted, and when an element of the path is not a number from 0 to 255, the startup error names it.
- EtherNet/IP input (ethernetip) now sends a random, non-zero originator serial number, drawn once per input, instead of 0. A controller that rejects a zero originator serial number may have refused every connection from the input, and two inputs connecting to the same controller at the same moment no longer send identical connection identifiers.
- Updated dependencies with known vulnerabilities:
  - Kafka client franz-go, now v1.22.4, and its kmsg package, now v1.15.3 — reachable only through the UNS input and output (uns), the Kafka components kafka_franz and ockam_kafka, the Redpanda input, output, cache and tracer (redpanda), and redpanda_migrator (GHSA-35vj-w9rx-j33h)
  - MySQL driver go-sql-driver/mysql, now v1.10.2 — reachable only through MySQL connections (`driver: mysql`) in the SQL inputs, outputs and processors (sql_select, sql_insert, sql_raw, and the deprecated sql), the SQL cache (sql), and the Apache Doris output (doris_stream_load) with `query_port` set (GHSA-4v5x-9mc8-gr98, GHSA-9qjq-77h9-895w)
  - OpenTelemetry OTLP trace and metrics exporters (gRPC and HTTP), now v1.48.0 — reachable only through the OpenTelemetry Collector tracer and metrics exporter (open_telemetry_collector) (GHSA-fjhj-hvgg-j937, GHSA-49pp-h3pg-v763, GHSA-g3pw-h497-xqr9)
  - SHA-1 library sha1cd, now v0.8.0 — reachable only through the Git input (git) (GHSA-6qfv-cf29-c7pg)
  - SFTP library pkg/sftp, now v1.13.13. The flaw (GHSA-2cq8-f6vp-3rjq) is in its SFTP server. The SFTP input and output (sftp) use only its client, so it was not reachable.

  Update to reduce your attack surface.
- AWS DynamoDB output (aws_dynamodb) now writes the rest of a batch when some of its messages cannot be turned into an item, for example because a string_columns interpolation or a json_map_columns path fails. Before, one such message stopped the whole batch from being written
- AWS Kinesis input (aws_kinesis) now reads every shard of a stream that has more than 1000 shards, closed shards included, when it balances shards itself (streams listed without shard IDs). Before, it only found the first 1000 shards and never read the others
- Credentials in connection strings, URLs and configuration are now hidden in the error messages and logs of the bundled connectors. Before, some connectors wrote them there in plain text
- InfluxDB metrics exporter (metrics.influxdb) now applies its timeout field to writes as well as pings. Before, a write to an unresponsive InfluxDB server could hang without end
- Kafka output (kafka_franz) and Redpanda output (redpanda) now send a key that resolves to an empty string or to `null`, for example `${! @kafka_key }` for a record that had no key, as a null key. Before, such records got an empty key or the literal key `null`, and the default murmur2_hash partitioner sent all of them to the same partition
- Sparkplug B output (sparkplug_b) with qos 0 no longer stops sending when the connection to the MQTT broker drops while it publishes. Before, a publish could wait forever, and the output stopped sending any data
- S7 input (s7comm) no longer leaves its previous PLC connection open when it reconnects after a lost connection, or when the addresses do not fit the PDU size the PLC negotiated. On a PLC that allows only one connection, the leftover connection could block the reconnect until the connection timeout ran out, or for as long as the bridge ran with timeout: 0.
- S7 input (s7comm): a string address such as DB1.S0.10 now returns the whole text, up to 10 characters. Before, it returned at most 8, two fewer than the declared length, so a longer text lost its last characters. If you added 2 to the length in an address to work around this, remove it: the PLC refuses such a string at the end of a data block, and the input stops.
- S7 input (s7comm): when an address is listed more than once, the error now names it as you wrote it, so you can see which entry to remove.

## [0.45.9]

### Improvements

- OPC UA input and output: the bridge now refuses an OPC UA server whose connection handshake offers buffer sizes below the 8192-byte minimum the OPC UA specification sets, and values nested deeper than 100 levels or arrays with more than 32 dimensions. A server that sends such values, which the specification allows, can no longer be read; real data rarely comes close. If a connection fails with "uacp: server receive buffer … is below the … byte minimum", or a read returns Bad_EncodingLimitsExceeded after updating, please report the server and its firmware
- OPC UA input: tags whose browse name also appears earlier in their browse path now publish under the topic their browse path says when the compatibility flag correct_tag_path is on. Before, element 1 of array arr in data block DB1 published to DB.arr.1.1 instead of DB1.arr.1, and a tag inside a folder of the same name did not publish at all. The flag is off by default; switching it on moves the affected tags to a new topic and leaves their history behind on the old one

### Fixes

- OPC UA input and output: fixed vulnerabilities that let the OPC UA server a bridge connects to, or anyone who can answer in its place, crash the bridge with one malformed answer, or make it reserve up to 4 GB of memory for every chunk it reads. Some of these work before the server has proven its identity, so a pinned server certificate does not protect against them. On 32-bit devices, such as a 32-bit Raspberry Pi, a crafted length in any message could also crash the bridge ([CWE-129](https://cwe.mitre.org/data/definitions/129.html), [CWE-674](https://cwe.mitre.org/data/definitions/674.html), [CWE-681](https://cwe.mitre.org/data/definitions/681.html)). Advisories: [GHSA-7m4c-fvxf-qg64](https://github.com/gopcua/opcua/security/advisories/GHSA-7m4c-fvxf-qg64), [GHSA-9gf7-v5cx-7gvf](https://github.com/gopcua/opcua/security/advisories/GHSA-9gf7-v5cx-7gvf). Affects benthos-umh v0.17.1 and earlier, including the version in the current umh-core. Update now
- Updated dependencies with known vulnerabilities:
  - BusyBox, now 1.37.0-r32. The flaw (CVE-2026-140044) is in a BusyBox service that the umh-core image does not include, so it was not reachable.

  Update to reduce your attack surface.

## [0.45.8]

### Improvements

- With `USE_FSMV2_BENTHOS_METRICS=true`, output and processor errors no longer keep a flow degraded until its Benthos process restarts. They stop counting 10 minutes after the last error, so the flow recovers without a restart once its other checks pass. See [Data Flow Shows Degraded](https://docs.umh.app/usage/data-flows/data-flow-shows-degraded#early-access-metric-check).

### Fixes

- Historian bridges no longer fill the umh-core log with "Failed to parse port number" warnings while the Management Console shows them.
- Debug log: umh-core no longer writes the content of Management Console actions and their replies to its log. With the log level set to Debug, opening or saving the config file wrote the whole file to the log, including the AUTH_TOKEN and every password in it. The Debug log now shows only each action's type and ID. This keeps those secrets out of log files, which get copied and shared more often than the config file, for example in support requests.

## [0.45.7]

### Improvements

- Updated the bundled Redpanda Connect core (redpanda-data/benthos) from v4.84.0 to v4.85.0. The Redpanda Connect components stay at v4.118.0. See the [Benthos v4.85.0 changelog](https://github.com/redpanda-data/benthos/blob/v4.85.0/CHANGELOG.md) for the full list

### Fixes

- Bridges and stand-alone flows in degraded status now show the total number of processor errors. Before, when several processors reported errors, the status showed the count of only one of them, so the number jumped between values such as 6 and 6478 although the error counters had not changed
- OPC UA, Modbus, S7, Ethernet/IP and Beckhoff ADS inputs, and other inputs that retry rejected messages, no longer hang on shutdown when the stop arrives while they wait between retries of a message that the output keeps rejecting. Before, benthos could wait for the full shutdown_timeout (20s by default) and then stop without closing the input
- HTTP client input and output (http_client) and HTTP processor (http) now hide a token sent as the user name of a URL without a password, such as `https://<token>@github.com/org/repo`, in errors, logs and traces. Before, it was written there in plain text
- Compress processor (compress) and the compress Bloblang method with the gzip algorithm, and the compressed responses of the HTTP server input (http_server), no longer write a modification time of July 2042 into the gzip header. The time is now left unset, so gunzip -N no longer gives unpacked files that date. The pgzip algorithm still writes it
- jq processor (jq) now gives the same results as jq for several edge cases, among them split on an empty input string, getpath on a string, match, test and capture with array arguments, and date functions on fractional or out-of-range numbers. A query that continues after an invalid path error no longer panics
- Bloblang methods parse_duration_iso8601, ts_add_iso8601 and ts_sub_iso8601 now handle durations with more than nine decimal places of seconds, such as PT10.1234567891S. Before, such a duration counted as zero. Fractional months and years are also more precise

## [0.45.6]

### Fixes

- OPC UA input and output: fixed two vulnerabilities that let the OPC UA server a bridge connects to, or anyone who can inject into a connection with security mode None, take the bridge down with a crafted value. A 21-byte value made it use full CPU and ever more memory until it was killed ([CWE-835](https://cwe.mitre.org/data/definitions/835.html)); other crafted values crashed it or made it allocate gigabytes of memory from 10 bytes ([CWE-1284](https://cwe.mitre.org/data/definitions/1284.html), [CWE-789](https://cwe.mitre.org/data/definitions/789.html); reported by abdel084cb of Safetybits). Advisories: [GHSA-h3g2-2pf7-h77p](https://github.com/gopcua/opcua/security/advisories/GHSA-h3g2-2pf7-h77p), [GHSA-798p-q82c-7h3m](https://github.com/gopcua/opcua/security/advisories/GHSA-798p-q82c-7h3m). Affects benthos-umh v0.16.2 and earlier, including the version in the current umh-core. Update now; this fix might not be in a umh-core release yet
- OPC UA input and output: a bridge now rejects a replayed or out-of-order message from the server and reconnects, as the OPC UA specification requires. Conforming servers are unaffected. If a bridge keeps reconnecting to one server after this update while other servers stay connected, that server may break the rule; there is no setting to turn the check off, so please tell us the server and its firmware
- OPC UA input and output: a connection no longer keeps accepting messages secured with an expired security token when the server gives the channel and its token different ids ([CWE-324](https://cwe.mitre.org/data/definitions/324.html)). An attacker would still have needed that token's keys, so this could not be exploited on its own
- OPC UA input and output: username login no longer fails with `remote key size should be 128-256 bytes` on PLCs that list the old Basic128Rsa15 policy first for user names and have a certificate larger than 2048 bits, such as the Siemens S7-1200 G2 and S7-1500
- OPC UA input and output: when a server rejects a single read or write request, the bridge no longer loses its connection to the server, and the error log shows the status the server sent, such as `StatusBadTooManyOperations`, instead of `EOF`. A rejected subscription setup still makes the bridge reconnect
- OPC UA input and output: connecting to a PLC whose clock is behind the bridge's, for example one without a battery-backed clock or NTP, no longer times out with `unable to find instance for SecureChannelID`
- OPC UA input with `autoReconnect` enabled: after a short connection loss in which the server kept the session, the bridge no longer stops delivering data while still showing as connected and logging no error. It now also recovers the values it missed during the loss, as far as the server still holds them; values the server already discarded, for example from a full `queueSize` queue, stay lost
- OPC UA input and output: an endpoint such as `opc.tcp://localhost:4840` no longer fails to connect when the host name resolves to an IPv6 address first and the server listens on IPv4 only. The bridge now tries each address of the host name
- OPC UA input and output with `autoReconnect` enabled: stopping or redeploying a bridge while it reconnects no longer risks a crash or closing the wrong connection, and no longer leaves a socket open when the server accepts the TCP connection but never answers the OPC UA handshake
- OPC UA input and output: the Aes256_Sha256_RsaPss security policy no longer fails with `Could not validate signature` against servers built on the OPC Foundation .NET stack, such as opc-plc
- OPC UA input: a source or server timestamp before 1678 or after 2262 no longer turns into an unrelated date; a wire value of -1, for example, became 2185-07-21. Timestamps up to the year 9999 are now read correctly. In `opcua_source_timestamp` and `opcua_server_timestamp`, a value at or before 1601-01-01 now reads `0001-01-01T00:00:00.000000Z`, and a value after 9999 reads `9999-12-31T23:59:59.000000Z`

## [0.45.5]

### Improvements

- Maintenance release: internal changes only, no user-visible changes.

## [0.45.4]

### Improvements

- Updated the bundled Redpanda Connect components from v4.116.1 to v4.117.0. See the [Redpanda Connect v4.117.0 release notes](https://github.com/redpanda-data/connect/releases/tag/v4.117.0) for the full list
- parquet_encode processor (parquet_encode) now skips type coercion for schemas without logical types, so it encodes them faster
- The CPU status now exclusively uses the CPU health check. `USE_FSMV2_CPU` is ignored and can be removed from the container's environment; the 70% CPU usage rule is no longer available. The `agent.useFSMv2CPU` setting in `config.yaml` is still accepted and has no effect. The `umh_container_cpu_usage_mcores` and `umh_container_cpu_load_percent` Prometheus gauges now always report the CPU health check's 60-second average of the container's own usage, so an alert built on the old reading may need adjusting.
- Updated the bundled Redpanda Connect components from v4.117.0 to v4.118.0. See the [Redpanda Connect v4.118.0 release notes](https://github.com/redpanda-data/connect/releases/tag/v4.118.0) for the full list
- Azure Blob Storage output (azure_blob_storage) can now store blob index tags with each blob through the new tags field, so the blobs can be found and filtered by tag in Azure. A tag key that Azure does not allow is rejected when the config is loaded. With blob_type APPEND, tags are only set on a blob that the output creates, not on one that already exists

### Fixes

- Sparkplug B input now writes Bytes, File and array metrics to the UNS as base64 strings, and names their datatype in spb_datatype. Before, it dropped them without a warning. DataSet and Template metrics are still not supported, and the input now logs a warning when it drops one
- Updated the OpenTelemetry OTLP trace exporters (v1.44.0 to v1.46.0), so a verbose OpenTelemetry logger can no longer write the collector endpoint URL to the log. Only a tracing setup with a custom verbose OpenTelemetry logger was exposed (CVE-2026-81870). Images built before v0.17.0 still contain the older exporters
- Updated the OpenTelemetry log SDK (v0.19.0 to v1.47.0) and the Redpanda OpenTelemetry exporter that uses it, so a full log export buffer can no longer make the batch log processor spin and use up the CPU. benthos-umh itself does not set up such a processor, so only a custom setup that exports OpenTelemetry logs was exposed (CVE-2026-81872). Images built before v0.17.0 still contain the older version
- Rebuilt with Go 1.27.4, which clears twelve Go standard library and toolchain advisories (GO-2026-6848 to GO-2026-6859). The one in the shipped runtime, CVE-2026-97054 (a crash in HTTP/1 servers that limit the request body size), could only be reached through a configured HTTP input such as otlp_http. The other eleven affect only builds with cgo or malicious build inputs. Images built before v0.17.0 still use Go 1.27.3
- Updated the OpenTelemetry modules (otel, otel/trace, otel/sdk and otel/sdk/log to v1.47.0), so a trace attribute value made of Unicode replacement characters (U+FFFD) can no longer get past the configured attribute value length limit, and a large W3C baggage header no longer allocates more memory than needed. Only a tracing setup with the open_telemetry_collector or jaeger tracer and a finite attribute length limit was exposed to the first flaw (CVE-2026-128085). The second one (CVE-2026-128086) was only reachable through W3C baggage propagation
- Azure Blob Storage output (azure_blob_storage) with blob_type APPEND no longer loses data when several writes create the same append blob at once
- OPC UA input now publishes every value under the node it was read from when the server rejects the deadband filter. Before, values could appear under another node's name and tag in the Topic Browser, with no error
- OPC UA input no longer stops reading when a server sends a notification it has no subscription for. Such a notification is now dropped and logged instead of ending the input
- Kafka output (kafka) with idempotent_write enabled now starts. Before, it always failed with a configuration error. The output now waits for all in-sync replicas, as if ack_replicas were true, and sends one request at a time per broker
- SFTP input (sftp) with minimum_age set no longer reads a file up to one second too early. SFTP reports modification times in whole seconds, so a file that a writer had just created could pass minimum_age and be read empty or incomplete. Files now wait up to one second longer than minimum_age
- InfluxDB metrics exporter (metrics.influxdb) stops writing metrics when benthos shuts down. Before, it kept writing the same values at each interval until the process exited
- UNS input (uns) no longer hangs on shutdown while its consumer group is rebalancing, for example when another benthos with the same consumer_group starts or stops at the same time
- AWS DynamoDB CDC input (aws_dynamodb_cdc) no longer emits duplicate events or skips events when the snapshot and the change stream overlap within the same second or across time zones. It also resumes an interrupted snapshot with the right segment count, and keeps retrying when refreshing the table's shards fails instead of stopping

## [0.45.3]

### Improvements

- Lower CPU overhead per running flow, as an opt-in. In a 10-flow test, monitoring overhead per flow dropped about 70%. Requires `USE_FSMV2_BENTHOS_METRICS=true` and a container restart

### Fixes

- The Management Console no longer shows old Historian database figures, such as disk usage and job counts, as current while umh-core cannot read the database
- A historian setting containing `{{`, such as a password, no longer stops the historian status from being reported
- Updated dependencies with known vulnerabilities:
  - OpenSSL (libcrypto3 and libssl3), now 3.5.9-r1 (CVE-2026-88822, CVE-2026-88823, CVE-2026-95691, CVE-2026-95692)

  Update to reduce your attack surface.

## [0.45.2]

### Improvements

- `BYPASS_WRITE_FLOW_VALIDATION=true` now also lets write flows subscribe to topics outside the location of their own bridge, such as a historian bridge that stores data from other sites. These write flows keep running, and the bridge reports degraded with the offending topics in its status. Each topic must still start with `umh.v1.` and name exactly one data contract
- Deploying a bridge while CPU, memory or disk is degraded now fails within a second instead of after 30 seconds. The error says which resource is degraded and how to start bridges anyway, and its error code names the resource: `ERR_BRIDGE_REFUSED_CPU`, `ERR_BRIDGE_REFUSED_MEMORY` or `ERR_BRIDGE_REFUSED_DISK`. As with any failed deploy, the bridge is kept

### Fixes

- A bridge whose flow logs an error right after it starts, for example a Beckhoff ADS symbol that does not exist, now shows degraded for 10 minutes after the error, and its status counts down until the error clears. Before, its status switched between degraded and active about once a second, the status said the error clears in 0s, and deploying or editing the bridge could report success despite the error

## [0.45.1]

### Improvements

- Improved validation of the Historian output's duration fields (`retention`, `compress_after`, `value_chunk_interval`, `attribute_chunk_interval` and `write_timeout`). An invalid value, such as `168` without a unit, now shows up as a config lint error that names the field

### Fixes

- An instance whose CPU status has just gone back to healthy now turns degraded again on the first reading past one of the [CPU health check](https://docs.umh.app/production/cpu-health)'s thresholds. Before, it stayed healthy for up to a minute
- Updated dependencies with known vulnerabilities:
  - zlib, now 1.4-r0 (CVE-2026-4738)
  - MongoDB Go driver, now 2.9.3 in benthos-umh and in the umh-core binary (CVE-2026-107324, CVE-2026-107325, CVE-2026-88031, CVE-2026-81521)
  - go-jose, now 4.1.9 (CVE-2026-116587, CVE-2026-116585, CVE-2026-116586)
  - Go in the umh-core binary, now 1.27.4 — may be reachable through the opt-in Topic Browser GraphQL API (CVE-2026-97054)

  Update to reduce your attack surface.

## [0.45.0]

### New Features

- Preview of more detailed memory reporting. Memory is judged on its average over the last 60 seconds, and a degraded status names the cause: the container's memory limit, the machine's memory, processes waiting for memory, or a process stopped because memory ran out. Turn it on with `USE_FSMV2_MEMORY_MONITOR=true` and recreate the container

### Improvements

- A write flow can now only subscribe to topics beneath the location of its own bridge, so a bridge at `enterprise.site.line` no longer reads data from elsewhere in the hierarchy. Existing write flows that subscribe outside their location stop writing after the upgrade and name the offending topics in the bridge's status, and the bridge's read flow keeps running while the topics are corrected
- Each write flow topic must now name one existing data contract, such as `umh.v1.enterprise.site.line._historian.*`, instead of covering every contract of a location at once. Accepted contracts are `_raw`, `_historian`, and the ones listed under `dataContracts:`, so a typo no longer silently subscribes to nothing. Existing write flows whose topics name no contract, or one that does not exist, stop writing after the upgrade and the bridge's status names the offending topics alongside the contracts they may use
- Setting the environment variable `BYPASS_WRITE_FLOW_VALIDATION=true` lets existing write flows keep running while their topics name a data contract that is not declared under `dataContracts:` or has no version, such as `_mes_order`. Use it to migrate write flows to the new topic rules without stopping them. The bridge then reports degraded and its status names the offending topics. All other topic rules still apply


### Fixes

- A bridge deploy now fails within seconds when benthos rejects the configuration before it starts, for example a misspelled setting (`field retension not recognised`). The error names every rejected setting at once. The bridge is kept and only the rejected flow is stopped. Before, the deploy waited 30 seconds and failed without naming the setting
- Deploying or editing a stand-alone flow, or editing a bridge, with a configuration benthos rejects now shows the benthos error instead of "check the component logs"
- Connection checks now exclusively use FSMv2. `NMAP_BACKEND` is ignored and can be removed from configuration; the FSMv1 fallback is no longer available.
- Updated golang.org/x/net to v0.62.0 in the umh-core binary to patch CVE-2026-78661, where crafted HTML makes parsing use excessive resources, and CVE-2026-97045, where rendering HTML could break out of raw text.

## [0.44.46]

### Improvements

- The CPU status on an instance's page now comes from the [CPU health check](https://docs.umh.app/production/cpu-health) by default, so an instance is degraded, and new bridges wait, when its CPU headroom is gone, its work is measurably delayed or its CPU cannot be measured, not whenever usage reaches 70%. To go back to the 70% CPU usage rule, recreate the container with `-e USE_FSMV2_CPU=false`

## [0.44.45]

### Improvements

- Wait time between reads on the S7 input is now configurable with `timeBetweenReads`, for example `500ms` or `2s`. The default is unchanged at `1s`, and very short values can overload the PLC 

### Fixes

- The Snowflake output uses version 2 of the Snowflake Go driver, the same version Redpanda Connect uses, so benthos no longer exits at startup with "sql: Register called twice for driver snowflake" 
- Beckhoff ADS symbol names are cut at the first NUL byte, so padding after the name no longer ends up in the symbol name 
- The instance now reports the state of its historian database on TimescaleDB 2.26 or later. Before, the report failed with `column ch.dropped does not exist`

## [0.44.44]

### Improvements

- When a bridge's connection is down, the tooltip on the bridge's connection status now says why, for example that the DNS lookup timed out or the device refused the connection, and what to check
- Routine start-up and restart messages from umh-core's internal components are now DEBUG instead of INFO, which makes state changes, warnings and errors easier to spot
- If umh-core cannot start its FSMv2 supervisor, the container now exits with code 1, so its restart policy can start it again. Before, it kept running without FSMv2
- `USE_GATEKEEPER` no longer has any effect and can be removed from your configuration. The `useGatekeeper` key in config.yaml is ignored

### Fixes

- The historian status message now reads "connected to TimescaleDB" instead of "running (no health check)", and a degraded historian says whether TimescaleDB is unreachable or rejected the credentials or database name
- A bridge variable named `historian` is now always ignored, like `location`. Before, `{{ .historian.* }}` rendered that variable when no valid `historian:` section was configured. The bridge now fails with the error to add or fix the `historian:` section, which also says the variable was ignored

## [0.44.43]

### Improvements

- Bridges now start only once CPU, memory and disk are proven healthy, also after a restart. A waiting bridge says why it waits and how to start bridges anyway in an emergency
- Connection checks now run on the "FSMv2 nmap" backend by default, which lowers the total average CPU usage of an UMH-Core instance by up to 25%. Should any errors occur, you can set the `NMAP_BACKEND=fsmv1` environment variable to switch back to the old backend.

### Fixes

- With `USE_FSMV2_CPU=true`, CPU health now shows degraded instead of healthy when the instance cannot read a file it needs to measure the CPU
- With `USE_FSMV2_CPU=true`, CPU health now shows degraded instead of healthy in the first seconds after a start, while it reads "starting up". New bridges wait until the CPU is proven healthy
- An instance now shows as degraded while the emergency setting *Turn off bridge admission* (`agent.enableResourceLimitBlocking: false`) is in place. Instances created before v0.43.12 usually have `false` written in config.yaml and show as degraded after this update: set it to `true` in the Config File to turn bridge admission back on
- A config.yaml without `agent.enableResourceLimitBlocking` now counts as `true`. This affects hand-written config.yaml files and instances upgrading straight from v0.43.11 or earlier: their new bridges wait until health is proven and a slot under the bridge limit is free
- An instance now runs up to its full bridge limit. Before, it stopped one bridge short
- With `USE_FSMV2_CPU=true`, the bridge limit now uses the cores the container is allowed to use, not the host's cores. A container limited to 2 cores on a 32-core host now gets a limit of 5 bridges, not 155

## [0.44.42]

### New Features

- With the historian feature flag enabled in the Management Console, the instance reports the state of its historian database: versions, disk usage and growth, and background job counts with every status update, and compression savings, per-table details and the job list on request
- The communicator now reports its own health, queue usage, and queue peak usage

### Improvements

- A bridge refused because the instance is short of resources now says which resource and why, such as the CPU health message, instead of "System in degraded state". Which bridges are refused is unchanged
- `USE_FSMV2_TRANSPORT` and `USE_FSMV2_MEMORY_CLEANUP` are now always on and can be removed from your configuration
- `ALLOW_INSECURE_TLS` no longer has any effect. To trust a proxy that intercepts TLS, add your corporate CA certificate instead (see the network configuration guide)

### Fixes

- umh-core runs without the Management Console again. It is designed to work without `AUTH_TOKEN` and `API_URL`, but FSMv2 features such as `USE_FSMV2_CPU` accidentally depended on them
- Log messages for stopped flows in bridges are now more consistent
- CPU usage, limit and throttling now read on hosts using the older cgroup v1 hierarchy, such as RHEL 8, where the CPU panel previously showed N/A. Pressure stays unavailable there, since that kernel publishes no per-container pressure figure

## [0.44.41]

### New Features

- The community Beckhoff ADS plugin was replaced by our own implementation. It is still in an experimental state. Refer to the benthos-umh repository for more information.

### Improvements

- The CPU status of an instance whose operating system does not report CPU pressure stats now links to instructions for switching them on
- CPU health readings are now available on the `/metrics` endpoint as a preview, covering the instance's own usage, CPU pressure, throttling and how busy the machine is. Requires `USE_FSMV2_CPU=true` and `USE_FSMV2_TRANSPORT=true`
- Removed stale documentation on using references within data models

### Fixes

- Sparkplug B input: metric datatypes now survive from BIRTH to DATA for devices that repeat the metric name in NDATA/DDATA. The alias cache restored the datatype only when the DATA metric arrived without a name, so devices sending name and alias together kept losing it, leaving `spb_datatype` missing and decoding signed integers as their unsigned wire value (an `Int32` of `-12` surfaced as `4294967284`). Devices sending the alias alone were already correct.

## [0.44.40]

### Fixes

- Adding a data model with a name longer than 53 characters is now rejected with an explanation, instead of only being blocked in the Management Console.

- Instances on some hosts are no longer reported as degraded, which previously stopped every bridge on them from running. Where CPU usage cannot be read, the instance keeps running and reports CPU monitoring as unavailable

## [0.44.39]

### Fixes

- Repointing a bridge to a different host on the same port now waits for a check of the new host, so the previous host can no longer make the deploy report success

## [0.44.38]

### Improvements

- The historian output takes `value_chunk_interval` and `attribute_chunk_interval`, setting how wide a TimescaleDB chunk is for each of its two hypertables, both still defaulting to 168h. An interval applies only when a table is created, so changing it later needs `set_chunk_time_interval` on the database, and a restart warns when a configured interval no longer matches its table

### Fixes

- The historian output now applies compression and retention to every data contract, not only the first one. Existing historian setups are unaffected
- The historian no longer stores `timestamp_ms` as a tag attribute, which previously wrote one attribute row per data point

## [0.44.37]

### Fixes

- Topics no longer go missing from the Topic Browser when several updates arrive in quick succession
- The Topic Browser now updates as data arrives instead of in bursts roughly every 10 seconds

## [0.44.36]

### Improvements

- Topic Browser updates are around 60% smaller on instances with many topics, because per-topic metadata is no longer resent with every refresh. This helps most on slow or metered connections

### Fixes

- Instances with large configurations no longer run out of time in the control loop, which previously caused "not enough time left to reconcile" error log messages.

## [0.44.35]

### Improvements

- A message dropped for a missing `timestamp_ms` says how to supply one, noting that the tag processor sets the field automatically and that any other processing has to carry it in the payload
- The historian output reports dropped messages at error level, one aggregated line per reason per batch, naming the reason, how much of the batch it accounted for, an example topic and the fix. Reporting starts with the first batch rather than after 30 seconds, and `missing_value_or_timestamp` is split into `missing_value` and `missing_timestamp`
- The historian output refuses a whole batch carrying a message for a data contract other than its configured `data_contract_name`, rather than discarding those messages silently, and the batch is not retried. The error names the contracts that arrived and the `umh_topics` pattern to narrow to, so a subscription broader than one contract stores nothing until it is narrowed
- A versioned data contract whose schema was bypassed is rejected by the historian output, because the version claims a schema that was never applied; an unversioned contract such as `_historian` is stored, since it never claimed one. A tag that changes datatype still has its offending rows dropped, and the error names the new `allow_datatype_changes` option that stores both types on it instead. Payloads carrying fields beyond `value` and `timestamp_ms` are rejected as `not_timeseries`
- The historian output's drop counter is renamed from `historian_messages_dropped` to `messages_dropped`, matching the metric name every other plugin already uses
- The historian output stores `data_contract_version` as metadata, read as `attribute->>'data_contract_version'`, so a connected application can tell which contract version a reading arrived under. All versions of a contract share one table and one `umh.tag` row, so no column recorded the version and it was previously dropped


### Fixes

- When the connection to the Management Console degrades after repeated failures, the log now names the upstream cause — the HTTP status and a snippet of the response — instead of only the error count. Previously the cause was recorded internally but never reached the log, so a connection that kept failing and recovering showed repeated degradation with no reason given
- Renaming a bridge whose deployment then fails no longer leaves it impossible to edit or save. A failed deployment now undoes the rename along with the rest of the configuration, while Save Anyway keeps the new name as before
- The historian output no longer discards tags whose virtual path merely starts with the OPC UA diagnostics prefix, such as `Root.Objects.ServerRoom`; only the `Root.Objects.Server` subtree itself is skipped

## [0.44.34]

### Improvements

- New instances now save 7 days of raw messages even in default settings. Existing instances are unaffected, and to switch one over set `internal.redpanda.redpandaServiceConfig.topic.defaultTopicCleanupPolicy` to `delete`. Note that seven days scales with message rate, roughly 40–55 GB for `umh.messages` at 700 msg/s, so check the sizing guide before running a high-throughput instance

## [0.44.33]

### Improvements

- The log viewer's and the metrics views' own polling messages are now DEBUG instead of INFO, which makes it easier to spot actual errors and warnings
- Stopping an EtherNet/IP input no longer waits out the current poll interval
- Connection and session diagnostics from the EtherNet/IP protocol library now surface in the input logs, including failures it previously swallowed

### Fixes

- When the host is CPU-starved, reconciliation deadlines get exceeded and umh-core was logging "context deadline exceeded" and "not enough time to reconcile" once per instance per tick, flooding the log. These are now throttled to at most one warning per minute (with the suppressed count folded in) and escalate to an error when the overload persists, so a genuinely stuck host gets louder instead of drowning in noise
- The EtherNet/IP input now reconnects after losing the connection to the controller; it previously kept reporting a healthy connection while delivering no data
- A single unreadable tag or attribute no longer stops the rest of an EtherNet/IP poll; only a poll where nothing at all can be read triggers a reconnect
- `word`, `dword`, `uint8` and `uint64` values from the EtherNet/IP input are now labelled `eip_tag_type` `number` instead of `string`, and `word` and `dword` attributes decode to a number instead of a stringified byte slice

## [0.44.32]

### New Features

- Node-RED JavaScript processor can return an array of message objects to publish one output message per array element

### Fixes

- A Node-RED JavaScript processor function or tag processor condition that throws now drops only the failing message (warn-logged) and lets the rest of the batch continue, instead of the whole batch failing and retrying
- Node-RED JavaScript and tag processor counters now report throws accurately: messages_errored is gone, throws count in messages_dropped{reason=js_throw}, and messages_processed counts produced outputs instead of every input attempt
- Metadata values in Kafka headers are now serialized consistently across the Node-RED JavaScript and tag processors; non-scalar and nested-null values serialize as JSON so a nested null no longer appears as the literal string <nil>, and in the Node-RED JavaScript processor numeric and boolean metadata values that were previously silently dropped now appear as strings
- UNS schema validation now reports a clear datatype mismatch (e.g. sent timeseries-number, tag registered as timeseries-string) instead of a confusing error that listed the tag as both valid and invalid
- Sparkplug B input derives `spb_timestamp` from each metric's own timestamp when present, falling back to the payload timestamp; multi-metric NDATA/DDATA no longer collapse to one timestamp
- The TimescaleDB historian output no longer warns when a batch holds only other contracts' data; it logs once when it stores its first message, and once if data arrives but none matches the configured data contract
- The tag processor no longer converts numeric-looking string values to numbers; a string read from the source stays a string in the UNS, and msg.meta.datatype = "number" remains available for explicit coercion
- A misconfigured data contract no longer stops your other data contracts from being set up. Valid contracts are now registered and validated as usual, while the misconfigured one is skipped and reported as a warning

## [0.44.31]

### Improvements

- When a bridge fails to reach a running state on first deploy, only the flow that actually failed (read, write, or both) is now left in a stopped state instead of being continuously retried, while a healthy flow keeps running. The config is still saved so you can fix it from the editing view, but the system no longer loops trying to redeploy a flow that needs manual attention.
- A bridge that writes to the historian now derives its connection health check from the instance's stored historian connection instead of a host/port entered on the bridge. The check targets the configured historian database automatically and follows it if the historian connection is later changed, so it can no longer be pointed at the wrong host. The bridges list and detail view show the resolved historian host and port for these bridges rather than the connection placeholder.

## [0.44.30]

### Improvements

- Persistent connection failures now log the HTTP status code and a sanitized snippet of the upstream response, so the cause of a flapping connection (such as a 502 from a reverse proxy) is visible in the worker's logs
- The umh-core log is now easier to scan: each entry lines up in fixed `[level] [caller] [component]` columns
- Repeated reconcile errors no longer flood the umh-core log: the first occurrence is logged at ERROR with a note, then demoted to DEBUG until the error changes or clears, with an ERROR summary at most once a minute reporting how many repeats were suppressed so an ongoing failure stays visible
- The umh-core log is quieter: high-frequency per-tick status detail moved from INFO to DEBUG, and repeated lines below WARN are rate-limited — warnings and errors are never dropped
- Bridge templates can now reference the stored historian connection through `{{ .historian.timescale.host }}`, `{{ .historian.timescale.port }}`, and the other connection fields, so a bridge that writes to the historian's TimescaleDB no longer needs those connection details duplicated in its own variables

## [0.44.29]

### New Features
- Preview: an instance can now store a connection to an external TimescaleDB or PostgreSQL historian database (host, port, database, login, and TLS mode), which can be created, viewed, updated, and removed. Storing the connection does not yet route any data to it

### Improvements

- The full bridge and stream-processor configuration is no longer written to the umh-core log at INFO on every internal re-apply (moved to DEBUG), removing a source of log flooding and CPU pressure when a config keeps being re-applied. While a bridge's observed config differs from its desired config, its status in the Management Console now shows a bounded summary of what differs, and the umh-core log carries one warning per bridge per minute, so the cause is visible without enabling debug logging

## [0.44.28]

### New Features

- Node-RED JS and tag processor expose a `protobuf` namespace (`protobuf.decode` / `protobuf.encode`) to decode and encode protobuf messages inline using an embedded base64 descriptor set, including proto2 extension fields
- Sparkplug B input decodes proto2 extension fields from an inline schema, exposing them per metric as `spb_ext_*` and `spb_metric_decoded` metadata
- TimescaleDB Historian output that saves a UNS data contract into TimescaleDB under a dedicated umh schema. By default every metadata key is stored; metadata_keys_exclude drops selected keys by exact name or prefix_* while keeping the rest.

### Improvements

- The [Authentication and Authorization](https://docs.umh.app/production/security/management-console/authentication-and-authorization) documentation now covers enterprise Auth0 setup: how a default connection routes all logins through your own identity provider, how to choose the Account Owner as a break-glass account, and how inviting UMH personnel via their `@umh.app` address works, including who is responsible for their access

### Fixes

- Stopping umh-core (`docker stop`, Kubernetes pod termination, CTRL-C) now shuts down workers gracefully on the first SIGTERM. Previously the signal killed the internal control loop before the graceful drain ran, so the drain waited out every timeout with nothing left to process — 33 s measured against Docker's 10 s grace period, ending in a hard kill mid-shutdown with workers never running their stopping steps. The drain now keeps the control loop alive, sizes its budget to the depth of the worker tree, and reliably stops workers that were mid-action, blocked behind an unhealthy dependency, or racing the shutdown signal — so it finishes well within the grace period instead of timing out. A second SIGTERM still forces an immediate exit
- Sparkplug B input can nest device data under its edge node via include_edge_node_in_location, so identically-named devices on different edge nodes no longer collide at the top of the hierarchy

## [0.44.27]

### New Features

- Timeseries Data models can now reference `timeseries-boolean` as a payload shape, alongside the built-in `timeseries-number` and `timeseries-string`. Previously only number and string shapes existed, so a model referencing `timeseries-boolean` was rejected at deploy time and boolean process values like machine-running, alarm-active, or valve-open had to be faked as 0/1 numbers, losing type fidelity.

## [0.44.26]

### Improvements

- Bridge deploy, edit, and delete progress messages and the bridge status feed now say "Bridge" instead of "Protocol converter", matching the Management Console terminology

## [0.44.25]

### Improvements

- OPC UA: encrypted connections (`Basic256Sha256`, both `Sign` and `Sign & Encrypt`) now complete reliably, including signing-only mode which previously failed to connect
- When a bridge, flow, or stream processor config fails to render because the result is invalid YAML, the error now includes the failing lines of the rendered output. Previously the error named only a line number (for example `yaml: line 25: did not find expected key`) while the rendered output was discarded, so the failure could not be diagnosed from logs
- Editing a bridge whose new configuration keeps failing to render now fails after three identical render failures (a few seconds) and rolls back to the previous configuration automatically, naming the render failure as the root cause; while the edit is still retrying, each progress update also names the render failure. Previously such an edit retried for the full 30-second timeout before rolling back, and progress updates gave no reason

![Bridge update failed dialog showing the failing region of the rendered config and the automatic rollback message](./changelog-images/2026-06-19-bridge-render-error.png)

### Fixes

- OPC UA: reading or subscribing to large tag sets (roughly a thousand or more) over an encrypted connection no longer drops the connection with an `EOF` error
- OPC UA: subscriptions now survive a reconnect, so data collection resumes automatically after a network interruption instead of stalling until the input is restarted
- OPC UA: connecting to servers that present their certificate as a chain (leaf plus intermediates), such as Siemens WinCC Unified, now works
- OPC UA: a single unreadable or invalid node ID no longer blocks monitoring the rest of a subscribed batch
- OPC UA: browsing certain servers no longer crashes the input

## [0.44.24]

### Fixes

- Sparkplug B output: a standard `tag_processor → sparkplug_b` flow now publishes its tags. The output read the value from a payload field named after the tag, but `tag_processor` emits it under `value`, so every message was silently dropped — leaving only an empty `NBIRTH` on the broker. The output now extracts the value the same way the Sparkplug B input does (`value`/`val`/`data`/`measurement`), makes `virtual_path` optional, and warns instead of dropping silently when a payload can't be turned into a metric
- OPC-UA input now preserves string values exactly; previously, numeric-looking strings like serial codes were emitted as numbers and lost precision. For tags processed by `tag_processor`, also set `msg.meta.datatype = "string"` so auto-detection does not convert them back
- Sparkplug B input: metric datatypes now survive from BIRTH to DATA. Per spec, `NDATA`/`DDATA` carries only alias + value while the BIRTH certificate defines name and datatype — but the input cached only the name, so DATA messages lost their `spb_datatype` metadata and signed integers decoded as their unsigned two's-complement wire value (an `Int32` of `-12` surfaced as `4294967284`). The alias cache now restores the datatype alongside the name, and `Int8`/`Int16`/`Int32`/`Int64` wire values are reinterpreted as signed

## [0.44.23]

### Fixes

- Previously, a standalone data flow that writes to more than one destination (`switch`, `broker`, or `fallback`) showed zero or incomplete throughput in the Management Console even though it was processing data normally. The throughput, error, and connection counts now include every destination

### Preview: Write Flows

- The write flow schema has been updated to use structured fields. The previous flat fields `input_topics` and `output` are replaced by `source.topics`, `destination.protocol`, `destination.code`, `processing`, and `extra`. Write flows configured before this release must be re-created from the UI; read flows and connection settings are not affected.


## [0.44.22]

### Improvements

- Sparkplug B input: `request_birth_on_connect` now defaults to `true`, so `secondary_active`/`primary` bridges proactively rebirth newly seen nodes on connect. Set it to `false` to keep the prior behavior (ignored under `secondary_passive`)
- Sparkplug B input: field descriptions and the primary-role startup log now clarify that `identity.edge_node_id` is the Sparkplug v3.0-compatible `host_id` in the STATE topic (`spBv1.0/STATE/<host_id>`)
- New `snowflake_put` output: ports the [warpstreamlabs/bento Snowflake output](https://warpstreamlabs.github.io/bento/docs/components/outputs/snowflake_put/) into benthos-umh for writing batched messages to Snowflake stages with optional Snowpipe ingestion. Supports user/password and key-pair auth, all gosnowflake compression modes, and per-message stage/Snowpipe interpolation

### Fixes

- When an FSMv2 transport worker (auth, push, or pull) was stuck in a transient-retry state, the supervisor heartbeat printed the same stale reason set on entry — for example `"Desired state is running, transitioning to Starting"` — instead of the live per-tick reason the worker already composes, such as `"auth backoff: 42 errors (cloudflare_challenge), delay 60s"`. The heartbeat now surfaces the live reason within one ~10s cycle.
- Sparkplug B input: `identity.group_id` now filters the MQTT subscription by default. Previously an empty `subscription.groups` subscribed to every Sparkplug group on the broker (`spBv1.0/+/#`) regardless of `identity.group_id`. To restore the old behavior, set `subscription.groups: ["+"]` explicitly
- Sparkplug B input: bridges now request a rebirth when DATA references aliases the cache hasn't seen (typically after a bridge restart with no retained `NBIRTH`/`DBIRTH` on the broker). Previously tags surfaced as `…/_historian/alias_<n>` until something external triggered recovery

### Preview: Write Flows

- Write flows (preview) now take their input topics directly on the flow, with Go template support for values like `{{ .location_path }}`. Write flows configured on this preview before this release are not carried over and need to be re-created from the UI; read flows and connection settings are unaffected

## [0.44.21]

### Fixes

- Editing or deploying a bridge with an invalid config could hang the Management Console in "executing" indefinitely — umh-core's rollback path crashed mid-execution, the instance restarted, and the UI never received a final reply. The bridge often ended up needing delete + recreate to recover. The edit/deploy now ends with a clear failure when the rollback succeeds. Affects v0.44.19
- An unexpected error in umh-core (e.g. editing or deploying a bridge) used to restart the umh-core instance and leave the operation stuck in "executing". Affected operations now end with a clear failure message (`Internal error: <type> action failed unexpectedly. UMH engineering has been notified.`) while the rest of the instance keeps running

## [0.44.20]

### Improvements

- Previously, the component tasked with communicating with the UI could stop working if it rebuilt its HTTP connection (which happens after persistent network failures) while a message was being sent or received. Connection rebuilds and in-flight requests are now coordinated so they cannot interfere.
- Config backup is now enabled by default. Previously, automatic config.yaml backups required setting `ENABLE_CONFIG_BACKUP=true`. After validating the feature in customer environments for over two months, every umh-core instance now writes timestamped copies of `config.yaml` to `/data/config-backups/` on every config write, retaining the 100 most recent versions (roughly 5–20 MB). To opt out, set `ENABLE_CONFIG_BACKUP=false`. To roll back a bad config, use the second-most-recent backup — the most recent one mirrors the bad write
- Previously, `docker stop` and Kubernetes pod terminations killed umh-core immediately, dropping in-flight messages and connections without a clean shutdown. umh-core now handles SIGTERM and lets its background services (e.g., the communicator) finish their in-flight work before exiting, typically well within Docker's 10 s and Kubernetes' 30 s default grace periods.

### Fixes

- A data flow (bridge, standalone, or stream processor) could get stuck in a starting state when its on-disk service directory was left in an inconsistent state — for example after a container restart or OOM-kill interrupted setup. umh-core now detects the inconsistency and rebuilds the directory automatically. Previously, recovery required restarting umh-core or recreating the data flow under a different name.
- OPC-UA input could get stuck while browsing when a configured NodeID did not exist on the server, requiring a manual restart. Browse failures now trigger a clean reconnect
- OPC-UA input no longer spams `Variant is nil` errors when a node sends a status update without a value. These are harmless and now logged at debug level with the NodeID and status code
- Modbus TCP input now reconnects immediately on any transport-level error (timeouts, resets, network failures), not just broken pipes. Previously these stuck the connection for up to 10 seconds
- Modbus TCP input now recovers automatically from transaction-ID mismatches. Previously, when a slow PLC reply arrived after its read timeout, the next poll picked up the stale frame and failed with `modbus: response transaction id 'X' does not match request 'Y'`. The connection thrashed (reconnect, mismatch, reconnect) and reads stalled until conditions cleared or the input was restarted

## [0.44.19]

### Improvements

- Tag processor now supports `msg.meta.datatype` to override value type auto-detection. Set to `"string"`, `"number"`, or `"bool"` to force the output type

## [0.44.18]

Enables FSMv2 communicator by default.

### Improvements

- The FSMv2 communicator is now enabled by default. Previously, enterprise networks with firewalls that dropped idle connections could leave instances appearing offline in the Management Console until the container was restarted. The new communicator uses separate connections for status and commands, so a dropped pull connection no longer prevents heartbeats from reaching the backend, and it recovers automatically when the connection comes back. The memory cleanup routine it depends on is also enabled by default. If you previously disabled FSMv2 by setting `useFSMv2Transport: false` in `config.yaml`, that setting has had no effect since v0.44.8 -- to keep the legacy communicator you must set `USE_FSMV2_TRANSPORT=false` as an environment variable. To roll back, set `USE_FSMV2_TRANSPORT=false` and `USE_FSMV2_MEMORY_CLEANUP=false`.

### Preview: Write Flows

- Previously, write flows used raw `input` for benthos. We now define a user variable `UMH_TOPICS` and automatically generate the proper `input` in umh-core, which provides an improved user experience and less surface for errors.

## [0.44.17]
 
### Improvements

- Cache API for JavaScript processors: new `cache.set(key, value)`, `cache.get(key)`, `cache.exists(key)`, and `cache.delete(key)` methods for tracking state across messages. Previously, state management required complex Benthos `branch`/`request_map`/`result_map` configurations. Now you can store any JSON-compatible value (strings, numbers, objects, arrays) directly from JavaScript. Use `cache.exists(key)` before `cache.get(key)` to handle missing keys. Available in both `nodered_js` and `tag_processor`. Currently in-memory only (lost on restart), persistent backend planned
- Updated Go dependencies, includes security fixes for OIDC and JOSE authentication libraries

### Preview: Disable Read Flows

- Supports extracting metrics for write flows for bridges.

## [0.44.16]

Adds relational field type, per-direction flow metrics, config backup with post-write fix, and retry-resilient status delivery for FSMv2.

### New Features

- Data models now support a new `_relational` field type for defining flat relational data alongside timeseries fields. Each inline field contains named columns with a type (`string`, `number`). This is mutually exclusive with `_payloadshape` and `_refModel` on the same field

### Improvements

- Previously, a Flow only exposed a single health and throughput metric. Starting with this version, umh-core exposes separate throughput metrics and health status for read and write flows.

### Preview: Config Backup

- `ENABLE_CONFIG_BACKUP=true` saves a timestamped copy of `config.yaml` to `/data/config-backups/` every time umh-core writes the config (Management Console actions, and startup after a manual edit). umh-core keeps the 100 most recent backups and deletes older ones. Use these to roll back a bad config
- Fixed: the first config change after a restart was not backed up, because the pre-write file matched the latest backup and the duplicate check skipped it. Backups now run after the write. One caveat: the most recent backup mirrors the most recent write, so to recover the state from before a bad write, use the second-most-recent backup

### Preview: FSMv2 Communicator

- Previously, healthy instances could appear offline in Management Console when earlier status messages failed to send. New status messages now continue to reach Management Console while previous ones are being retried. Only affects instances with `USE_FSMV2_TRANSPORT=true`

## [0.44.15]

Fix issue when redeploying a bridge.

### Fixes

- Previously, if a read flow had a stale error, a new deployment would always fail, even if the current state is healthy. Now, we first always stop the flow, redeploy it and only check the current state, not any stale states.

## [0.44.14]

### Improvements

- Unified Address Field for Modbus: introduces `unifiedAddresses` as a single-string alternative to the existing address object list. Format: `name.register.address.type[:key=value]*` (e.g., `temperature.holding.100.INT16:scale=0.1`). The legacy `addresses` object list continues to work with a deprecation warning. Both fields are mutually exclusive

### Fixes

- CPU health stayed Degraded permanently after any brief throttle event because the ratio used cumulative counters since pod start. Now uses a sliding window, so health recovers when throttling stops
- ADS symbol downloads failed in certain configurations -- bumped ADS plugin to v1.0.8 which fixes the issue

### Preview: FSMv2 Communicator

- Brief network interruptions during authentication (DNS failures, server errors) no longer produce Sentry warnings. If authentication keeps failing for five consecutive failures, a single `persistent_auth_failure` warning is logged. Permanent errors like invalid credentials or a deleted instance still warn immediately on first occurrence. Only affects instances with `USE_FSMV2_TRANSPORT=true`
- When authentication permanently fails (invalid credentials or deleted instance), the transport worker now enters a dedicated failed state instead of retrying indefinitely. It re-attempts authentication automatically when the configuration changes (new auth token, relay URL, or instance UUID). Only affects instances with `USE_FSMV2_TRANSPORT=true`
## [0.44.13]

### Fixes

- Updated gRPC to v1.79.3 to patch CVE-2026-33186, a critical authorization bypass where path-based access control policies could be circumvented via malformed HTTP/2 requests

## [0.44.12]

### Improvements

- Starting with this version, umh-core supports stopping and starting bridges. Previously, bridges were always active and could only be removed entirely. A Management Console update is required to expose this in the UI

### Fixes

- The container previously restarted hundreds of times per minute when config.yaml was missing or invalid and now waits 60 seconds before retrying, giving you time to fix the configuration
- Previously, memory monitoring read host-level values even inside containers, while CPU monitoring already used cgroup-aware values. Memory metrics now read cgroup v2 limits and usage, so dashboards show correct container memory utilization
- Fixed debug logging settings being lost when editing bridges or data flows -- the debug_level flag is now preserved across configuration changes

### Preview: FSMv2 Communicator

- Instances could appear permanently offline in the Management Console even though the pod was running and healthy -- only a restart would fix it. This happened because token re-authentication briefly caused child workers to enter a stopping state from which they could not recover, leaving the communicator stuck indefinitely. Workers now always complete the stop and automatically recover when the parent is healthy again. Requires `USE_FSMV2_TRANSPORT=true`

## [0.44.11]

This release reduces steady-state container memory by roughly 30% on busy systems with many bridges and data flows.

### Improvements

- Previously, internal timing metrics grew continuously in memory the longer your instance ran, consuming over 500 MB on busy systems with many bridges and data flows. These metrics now use fixed-size histogram buckets that no longer grow with uptime, reducing steady-state container memory by roughly 30%

## [0.44.10]

This release simplifies S7 addressing and fixes three edge cases in the Management Console editor and S7 data type handling.

### Improvements

- Previously, S7 addresses for PE, PA, MK, C, and T areas required a block number that served no function. You can now write `PE.X0.0` instead of `PE0.X0.0`. The old format still works but logs a deprecation warning and will be removed in a future version. Data Block addresses (`DB1.DW20`) are unchanged

### Fixes

- The S7 `DateAndTime` data type crashed due to an incorrect buffer size and now reads correctly
- Fields with children that already have default values were incorrectly marked as required when editing bridge configurations -- they are now correctly treated as optional
- Fields marked as deprecated in bridge plugin definitions were not flagged in the Management Console editor -- they now correctly appear as deprecated

### Preview: FSMv2 Communicator

- Status updates and incoming commands now use independent connections, so a connection dropped by an enterprise proxy or firewall no longer prevents the instance from sending heartbeats. Requires `USE_FSMV2_TRANSPORT=true`

## [0.44.9]

This release adds config backup as an opt-in preview and includes stability fixes for FSMv2 communicator preview users. All changes require feature flags -- if you haven't enabled any preview features, this release does not affect you.

### Preview: Config Backup

- Previously, config.yaml could be permanently lost during upgrades or crash loops with no way to recover. Timestamped backups are now created before every write, with deduplication to prevent churn during restarts, retaining the last 100 versions in /data/config-backups/

To enable, set the `ENABLE_CONFIG_BACKUP=true` environment variable and restart your container:

```bash
docker run -e ENABLE_CONFIG_BACKUP=true ...
```

To verify, check that backup files appear in /data/config-backups/ after a config change. If no files appear, confirm the environment variable is set and the container was restarted.

### Preview: FSMv2 Communicator

- The cleanup routine retained state history for 24 hours, allowing hundreds of thousands of entries to accumulate in RAM -- the retention window is now 1 hour, reducing steady-state memory by roughly 95%. Requires `USE_FSMV2_MEMORY_CLEANUP=true`

- The supervisor logged an error on every tick when the communicator temporarily had no workers during a restart cycle -- it now skips the tick and self-heals when workers return. Requires `USE_FSMV2_TRANSPORT=true`

- A nil-pointer panic could occur in ResetTransportAction under specific timing conditions -- the action now safely handles nil state. Requires `USE_FSMV2_TRANSPORT=true`

## [0.44.8]

If you enabled the FSMv2 communicator preview (introduced in v0.44.5), this release fixes three issues that could cause your instance to use a lot of memory, go offline, or restart unexpectedly. We strongly recommend upgrading.

If you have not enabled the FSMv2 preview, this release does not affect you.

### Breaking Changes

**Action Required (FSMv2 Preview Users Only)** - You need to add a new environment variable to get the memory fix.

Regardless of how you enabled FSMv2, set both of these environment variables and restart your container:

- `USE_FSMV2_TRANSPORT=true` — enables FSMv2 (unchanged from before)
- `USE_FSMV2_MEMORY_CLEANUP=true` — **new in v0.44.8**, enables the periodic memory cleanup

```bash
docker run -e USE_FSMV2_TRANSPORT=true -e USE_FSMV2_MEMORY_CLEANUP=true ...
```

**If you enabled FSMv2 via `useFSMv2Transport: true` in config.yaml**, that method no longer works — FSMv2 is silently not running. Remove that line from your config.yaml and use the environment variables above instead.

To verify FSMv2 is running after the change:
```bash
docker exec <container-name> grep "Using FSMv2 communicator" /data/logs/umh-core/current
```
If this returns no output, FSMv2 is not running. Double-check that both environment variables are set and that the container was restarted.

### Fixes

- Previously, long-running instances with FSMv2 enabled would slowly consume more and more memory because internal state changes accumulated without ever being cleaned up. One customer reported 13 GB of RAM usage at only 4 messages per second. Eventually, the system would kill the container to free memory, causing a brief data gap while it restarted. A periodic cleanup routine now keeps memory usage flat regardless of how long the instance runs. This fix requires `USE_FSMV2_MEMORY_CLEANUP=true` (see above)

- Previously, if one of the internal FSMv2 components encountered an unexpected error, it could crash the entire process, taking your instance offline until the container restarted. The system now catches these errors and automatically recovers. If the same error keeps recurring, the affected component is stopped to prevent crash loops while the rest of the system keeps running

- When you changed a configuration and the system restarted an internal component, the new component could inherit a stale "shut down" signal from the old one and immediately stop itself. This could make the instance appear stuck or unresponsive after config changes. The shutdown signal is now properly cleared before starting a replacement

The crash fix and the configuration fix are automatically active for all FSMv2 users and do not require additional configuration.

- Updated container base image to Alpine with security patches

- Updated Go dependencies

## [0.44.7]

This release removes the 20-address limit for S7 bridges and adds per-slave register mapping for Modbus gateways.

### New Features

- You can now assign specific registers to individual slaves when reading from a Modbus TCP/RTU gateway. Previously, all configured addresses were read from every slave, when different slaves expose different registers. This forced you to create separate connections per slave, which could exhaust the limited TCP connections available on many industrial gateways. Now you can add a `slaveID` field to each address entry to target a specific slave. Addresses without a `slaveID` are still read from all configured slaves, so existing configurations work without changes

### Improvements

- S7 connections now negotiate the actual PDU size with the PLC during connection and automatically split addresses into optimally-sized batches. If you previously had to create multiple connections to the same PLC because of the 20-address limit, you can now configure all addresses in a single connection. The `batchMaxSize` configuration field is deprecated and ignored — PDU size is handled automatically. Existing configs with `batchMaxSize` continue to work with a deprecation warning

### Fixes

- Updated container base image to Alpine 3.23.3, includes security patches for OpenSSL vulnerabilities

- Updated Go dependencies, includes security fixes for the Gin framework (GraphQL API) and other dependencies

## [0.44.6]

This release fixes container startup failures on fresh deployments and enables advanced variable types for bridge template configurations.

### Fixes

- Previously, containers could fail to start with "permission denied" errors when services tried to write to temporary directories. This only affected fresh installations without Docker cache - upgrades and cached deployments were not impacted. The issue was caused by a known Docker BuildKit limitation that doesn't preserve directory permissions during multi-stage builds

### Improvements

- You can now use complex variable types in your protocol converter YAML configurations, not just simple text values. This enables bulk configuration patterns like defining a list of PLC addresses with their tag names, units, and data contracts as a single variable, then iterating over them in your template with `{{ range .AddressMappings }}`. This is particularly useful for S7 and OPC UA bridges where you need to map many addresses to tags

Example usage in YAML:
```yaml
templateInfo:
  isTemplated: true
  variables:
    - label: "AddressMappings"
      value:
        - Address: "DB1.DW20"
          TagName: "temperature"
          Unit: "celsius"
        - Address: "DB1.DW24"
          TagName: "pressure"
          Unit: "bar"
```

Then in your template: `{{ range .AddressMappings }}{{ .Address }} -> {{ .TagName }}{{ end }}`

## [0.44.5]

We've made infrastructure improvements to help instances stay connected to the Management Console more reliably.

Some users have experienced instances appearing "offline" in the Management Console even though the instances were running correctly and processing data. This was caused by network interruptions that the legacy communicator couldn't recover from automatically.

### Improvements

- Backend servers are now more stable, reducing connection interruptions

### New Features

- If you've been experiencing connection issues (instances showing offline when they're actually running), you can try our completely rewritten communicator which has better recovery from network interruptions

To enable, add to your `config.yaml`:
```yaml
agent:
  communicator:
    useFSMv2Transport: true
```

Or via environment variable:
```bash
docker run -e USE_FSMV2_TRANSPORT=true ...
```

To verify it's working, exec into your container and check the logs:
```bash
docker exec -it <container-name> sh
grep fsmv2 /data/logs/umh-core/current
```

You should see log entries with `fsmv2` and states like `Syncing` or `TryingToAuthenticate`.

**Note:** To disable later, you must explicitly set `useFSMv2Transport: false` in config.yaml.

## [0.44.4]

This release fixes issues affecting OPC UA data collection and JavaScript-based data processing.

### Fixes

- Previously, if an OPC UA connection dropped and reconnected, the system would report zero detected nodes even though the server was available. Connections now correctly rediscover all nodes after network interruptions

- When using the Tag Processor or Node-RED JS processor with structured JSON data, numeric values were incorrectly treated as objects instead of numbers. Calculations and comparisons involving numbers now work as expected

## [0.44.3]

You can now deploy UMH using Docker Compose as an alternative to single-container Docker or Kubernetes. This deployment option is perfect for production setups that need persistent storage and visualization without the complexity of Kubernetes.

The Docker Compose stack includes umh-core, TimescaleDB for time-series storage, PgBouncer for connection pooling, and Grafana for visualization. An optional Nginx configuration is provided for SSL/TLS termination.

![Docker Compose Setup](./changelog-images/2026-01-19-docker-compose-setup.png)

[View the Docker Compose documentation](https://docs.umh.app/production/deployment/docker-compose/setup)

### Improvements

- Redpanda now runs with the `--overprovisioned` flag enabled by default, improving performance in containerized environments where CPU resources are shared

### Fixes

- Fixed confusing documentation about Docker volume permissions when upgrading from versions before v0.44.0. Previously, the guide showed a `chown` command that didn't match the volume path in the `docker run` command. The guide now correctly explains how to fix permissions for both named volumes (using a temporary container) and bind mounts (using `chown` directly)

## [0.44.0]

**Action Required Before Upgrade**

This version runs as a non-root user (UID 1000) instead of root for better security. Your existing data directory was created by root, so you must change its ownership before starting the new container:

```bash
sudo chown -R 1000:1000 /path/to/umh-core-data
```

If you skip this step, the container will fail to start and show an error message with the exact command to fix it.

For new installations, we recommend using Docker named volumes, which handle permissions automatically:

```bash
docker volume create umh-core-data
docker run -v umh-core-data:/data ...
```

### New Features

- umh-core now runs all processes as a regular user instead of root. This limits potential damage if a vulnerability is ever exploited—even if an attacker gets into the container, they can't gain root-level access

- New documentation at docs/production/security/ explains our security approach including threat model, shared responsibility, and compliance mapping for OWASP, NIST, and IEC 62443 standards

### Breaking Changes

- Container now runs as non-root user (UID 1000). Existing data directories require ownership change before upgrade

## [0.43.18]

You can now access logs and metrics directly from any data flow component page. Click the "Logs" or "Metrics" button to open a side panel without leaving your current context. The panel appears on-demand instead of cluttering the interface with permanent tabs. Works across bridges, stream processors, and all data flow types.

![Logs Panel](./changelog-images/2025-12-01-logs-panel.png)

![Metrics Panel](./changelog-images/2025-12-01-metrics-panel.png)

**Cleaner JavaScript Debugging Output**

Bridge configuration debugging is now significantly easier. Previously, console output from JavaScript processors contained excessive escaped characters, making it difficult to read. The output now uses a Node.js-style representation that's more readable.

![JavaScript Debugging](./changelog-images/v0.43.18-js-debugging.png)

**OPC UA Subscriptions Without Tag Hierarchy**

Fixed an issue where subscribing directly to OPC UA child nodes (without a parent folder hierarchy) would cause validation errors or malformed topics with double dots. Topics are now properly constructed without the optional virtual path segment.

### Improvements

- Status alerts and warnings now have a more consistent look with clearer explanations and collapsible technical details
- Buttons across the platform now follow a consistent design pattern with proper visual hierarchy

### Fixes

- Delete dialogs now properly close when clicking the X button

## [0.43.17]

You can now add `debug_level: true` to your bridge or data flow configurations to enable detailed debug logging when troubleshooting connection issues. This is especially helpful for diagnosing OPC UA problems, as it automatically enables verbose protocol-level debugging.

### Improvements

- You can now use uppercase letters (A-Z) in bridge and component names, in addition to lowercase letters, numbers, dashes, and underscores

### Fixes

- Fixed a critical security vulnerability where malicious service names could potentially be used to access sensitive files on the system. Component names are now strictly validated to prevent path traversal attacks

- Fixed production build configuration to properly disable CGO, improving binary performance and security

## [0.43.16]

Browse operations now use a global worker pool instead of creating separate pools for each starting node, preventing worker exhaustion. Previously, browsing 300 nodes with MaxWorkers=20 created 6,000 concurrent workers; now uses 20 workers total.

### Improvements

- Getting started guide now uses "umh-core-data" folder name consistently across all documentation

- Automatic detection and optimization for Ignition, Kepware, Siemens S7-1200/S7-1500, and Prosys OPC UA servers with vendor-specific tuning

- Automatic detection when Siemens S7-1200 PLCs don't support DataChangeFilter (Micro Embedded Device Profile), preventing subscription errors

### Fixes

- Fixed StatusBadFilterNotAllowed errors when subscribing to S7-1200 PLCs with data filters

- Resolved potential deadlocks during high-concurrency browse operations

## [0.43.15]

Your production system no longer depends on Management Console connectivity to start. Previously, when Management Console was unreachable, the entire data infrastructure would fail to start. Now the system starts immediately and retries the connection in the background.

**Faster Deployments with Large Configurations**

Deployments complete 80-90% faster for customers with large configurations (e.g., 2,000+ OPC UA nodes). The system now logs configuration differences only at debug level instead of logging full structures on every change.

### Fixes

- Fixed issue where location-level fields (Level 2-5) showed placeholder text like "Your level 2 name" instead of actual saved values in Bridge edit views

- When Management Console is unreachable, error logging is now limited to 1 error per second instead of 100 errors per second

## [0.43.14]

Fixed critical deadlock when browsing OPC UA servers with more than 100,000 nodes. Previously, browse operations would hang indefinitely and require container restarts. Now completes in under 1 second for 110k nodes.

**OPC UA Performance Boost**

Browse operations now complete up to 173x faster with 75-90% less memory usage. Connection times for large OPC UA servers are significantly faster, and CPU usage during browse is dramatically reduced.

**Reduced Network Traffic**

OPC UA bridges now automatically suppress duplicate value notifications (deadband filtering), reducing unnecessary network traffic and processing overhead. Enabled by default for all numeric node types.

**Better JavaScript Debugging**

Fixed console.log() and other console methods in JavaScript processors to work like browser environments. You can now properly debug JavaScript transformations by logging complex objects and seeing their actual structure.

### Fixes

- Fixed timing mismatch that caused frequent EOF errors and connection failures in high-latency environments, particularly affecting sites in Japan and other regions with network latency above 200ms

## [0.43.13]

Fixed certificate generation issues that prevented connections to OPC UA servers with strict security requirements (like Ignition 8.3 using Basic256Sha256 security policy). Certificates now include all required security attributes. No configuration changes needed.

### Fixes

- Fixed array handling to preserve whether values are numbers or text when passing data between systems. Previously, arrays like [1,2,3] could be confused with ["1","2","3"], causing data processing errors

- Fixed crashes that could occur when restarting services with active Sparkplug B connections

## [0.43.12]

Resource limit blocking is now enabled by default to protect your system from overload. When your system is at capacity (high CPU/memory/disk usage), new protocol converter deployments will be blocked automatically with clear explanations.

You can disable this protection by setting `agent.enableResourceLimitBlocking: false` in your configuration, but we recommend keeping it enabled.

### Improvements

- When deployment is blocked due to resource constraints, you'll now see the actual reason (like "CPU utilization critical - Reduce system load or disable resource limits") instead of a generic timeout message

### Fixes

- Your custom Redpanda resource limits (CPU cores and memory settings) now persist correctly across restarts. Previously, MaxCores and MemoryPerCoreInBytes were being overwritten to defaults

- Protocol converters blocked by resource limits now show their configured connection details (IP address, port, flows) in the UI instead of "Connection Unavailable"

## [0.43.10]

You can now use underscores in bridge and component names. Previously only lowercase letters, numbers, and hyphens were allowed. This makes it easier to match your existing naming conventions.

**OPC UA Quality Tag Support**

OPC UA data connections now capture quality/status codes from OPC UA servers, appearing in metadata as `opcua_attr_statuscode`. This helps verify data reliability from industrial equipment, especially useful for Ignition-based OPC UA servers.

**Better Error Visibility**

Stream processors now show clear warning messages when they receive incompatible data formats (like JSON objects instead of time-series data). Previously, data would silently disappear without explanation.

**Better Health Status Display**

Idle protocol converter states now correctly show as green/active instead of appearing unhealthy. This prevents false alarms when your data sources are legitimately inactive.

### Fixes

- Container deployments no longer fail if Docker Hub is temporarily unavailable—the system now serves cached container images during outages
- The bridges interface now uses clearer terminology: "All" tab removed for simplicity, "Throughput" renamed to "Read Throughput", "Add Bridge" renamed to "Add Read Flow"
- Stream processors now generate smarter variable names for topics with the same name in different locations (e.g., area1Temperature instead of temperature_1)
- Form validation errors now clear immediately when you correct the input
- Company name now appears immediately after account registration
- Fixed critical issue where NULL-padded strings from S7 PLCs weren't being properly handled by the downsampler
- Fixed confusing IP address input instructions that made new users think they should type literal "{{ .IP }}" into form fields
- Components in idle states now correctly show as "active" health status instead of appearing degraded
