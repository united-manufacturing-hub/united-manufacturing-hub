# Join PoC: the current order number on every temperature

A benthos-umh input, `join`, adds to every message of one UNS tag the value
that other tags had at its `timestamp_ms`, at the same location. It reads the
UNS and writes the UNS. It keeps no state of its own: on every start it reads
`umh.messages` from the beginning, and the 7-day retention of the UNS decides
how far back it knows the values.

This directory runs it in umh-core v0.45.11. The input itself is in
benthos-umh, branch `poc/uns-join`, directory `join_plugin/`.

## The config

The join runs as a stand-alone flow (`dataFlow:`) or as a bridge
(`protocolConverter:`). `config.yaml` runs both, each with its own consumer
group and output tag, so their results can be compared. The stand-alone flow:

```yaml
dataFlow:
  - name: temperature-with-order
    desiredState: active
    dataFlowComponentConfig:
      benthos:
        input:
          join:
            consumer_group: temperature-with-order
            events: _raw.temperature
            with:
              order_number: _raw.order_number
            output: _with_order.temperature
        output:
          uns: {}
```

As a bridge, the connection is the instance's own Redpanda and the join is
the input of the read flow. umh-core adds the `uns` output, as for every
bridge, and a `bridged_by` header with the bridge's name:

```yaml
protocolConverter:
  - name: temperature-with-order-bridge
    desiredState: active
    protocolConverterServiceConfig:
      config:
        connection:
          nmap:
            target: localhost
            port: "9092"
        dataflowcomponent_read:
          benthos:
            input:
              join:
                consumer_group: temperature-with-order-bridge
                events: _raw.temperature
                with:
                  order_number: _raw.order_number
                output: _with_order_bridge.temperature
```

With these two messages in the UNS:

```text
umh.v1.acme.cologne.packaging.filler-1._raw.order_number  {"timestamp_ms":1797344760777,"value":"ORD-1001"}
umh.v1.acme.cologne.packaging.filler-1._raw.temperature   {"timestamp_ms":1797344780573,"value":22.6}
```

the join writes:

```text
umh.v1.acme.cologne.packaging.filler-1._with_order.temperature
{"order_number":"ORD-1001","order_number_timestamp_ms":1797344760777,"timestamp_ms":1797344780573,"value":22.6}
```

| Field | Meaning |
|---|---|
| `consumer_group` | Redpanda keeps under this name the offset up to which the join emitted its events. Give every join its own. |
| `events` | The tag path of the events: the part of the UNS topic after the location path. Every event produces one joined message. |
| `with` | The tags whose value is added to each event, by output field. More than one is allowed. |
| `output` | The tag path of the joined messages, at the event's location. The joined payload is relational, so it needs its own data contract. An unversioned contract such as `_with_order` is not validated. |
| `broker_address` | The Kafka address of the UNS. Default `localhost:9092`. |

## How it joins

- **By location.** A temperature of `filler-1` gets the order of `filler-1`. A
  tag at a parent location does not count.
- **By event time.** The join takes the value that was valid at the event's
  `timestamp_ms`: the newest value with a `timestamp_ms` at or before it, among
  the messages that reached the UNS before the event.
- **With the version.** `<field>_timestamp_ms` is the `timestamp_ms` at which
  the value started. A message that repeats the current value does not start a
  new version. Of two messages with the same `timestamp_ms`, the first counts.
  Both fields are `null` while the tag has no value at that time.
- **Time-series events stay in order.** An event of the form
  `{"timestamp_ms", "value"}` that is not newer than the last event of its
  location is skipped: a repeat or a late message. Relational events are always
  joined. An event without a valid `timestamp_ms` (missing, 0, or in seconds)
  is skipped.
- **Relational values.** A relational message in a `with` tag adds its fields
  without `timestamp_ms` as one object.

The join counts every message it reads, the rebuild included, in the metric
`join_messages{outcome=...}`. Events: `joined`, `unmatched` (a field was
`null`), `late`, `repeat`, `invalid`, and `replayed` for an event it only
read to rebuild. Values of the `with` tags: `changed`, `unchanged`, and
`changed_late` for a change that reached the UNS after events it applies to.
Other messages: `ignored`.

## The UNS is the state

- On every start, the join reads `umh.messages` from the first offset. It only
  rebuilds the history from the messages before the offset its consumer group
  committed, and it emits the events from that offset on. A new consumer group
  emits the events that arrive after its start.
- The history is the list of changes of each `with` tag at each location, by
  `timestamp_ms`. It lives in memory.
- The committed offset moves past an event only once the `uns` output
  acknowledged it and every event before it. After a crash the join emits again
  the events after the last commit: at least once. A repeated message has the
  same topic and `timestamp_ms`, so a consumer recognises it.

## Run it

1. Build the benthos-umh binary of the branch into `bin/` (`GOARCH=amd64` on
   an x86 machine):

   ```sh
   cd <a checkout of benthos-umh on branch poc/uns-join>
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" \
     -o <this directory>/bin/benthos ./cmd/benthos
   ```

2. Start umh-core with `config.yaml`: two fillers write a temperature every
   second, filler-1 a new order every 30 s, filler-2 every 45 s.

   ```sh
   docker compose up -d --build
   ```

   umh-core runs without a Management Console. To connect it, set
   `AUTH_TOKEN` in your shell first.

3. Watch the joined messages, the join's log and its metrics:

   ```sh
   docker compose exec umh-core /opt/redpanda/bin/rpk topic consume umh.messages -o end -f '%k %v\n' | grep _with_order
   docker compose exec umh-core tail -f /data/logs/benthos-dataflow-temperature-with-order/current
   docker compose exec umh-core sh -c 'wget -qO- localhost:$(grep -A1 "^http:" /run/service/benthos-dataflow-temperature-with-order/config/benthos.yaml | grep -o "[0-9]*$")/metrics' | grep join_messages
   ```

4. Check every joined message against its inputs. `verify_join.py` applies
   the rules above to the whole topic and exits with 1 on a mismatch, a
   temperature that was not joined, or a joined message without a temperature:

   ```sh
   docker compose exec -T umh-core /opt/redpanda/bin/rpk topic consume umh.messages -o :end -f '%o %d %k %v\n' | python3 verify_join.py acme.cologne
   ```

   For the bridge, set the tag it writes:
   `JOIN_OUTPUT=_with_order_bridge.temperature python3 verify_join.py`. Its
   log is in `/data/logs/benthos-dataflow-read-protocolconverter-temperature-with-order-bridge/`.

5. Send a message that breaks a rule: `scripts/inject.sh late-order`,
   `late-event` or `invalid-event`.

6. Fill `umh.messages` with 2,000,000 messages (`bench.yaml`):

   ```sh
   docker compose cp bench.yaml umh-core:/tmp/bench.yaml
   docker compose exec umh-core /usr/local/bin/benthos -c /tmp/bench.yaml
   ```

7. Remove everything, the data volume included: `docker compose down -v`.

## Results

Measured on 2026-12-15 in Docker on an Apple Silicon Mac, umh-core v0.45.11.

| Test | Result |
|---|---|
| Live for 10 minutes: 2 fillers, 1 temperature per second each, orders every 30 and 45 s | 1,473 temperatures, each joined once with the order valid at its `timestamp_ms`. `verify_join.py`: 0 errors. |
| The same join as a bridge, next to the stand-alone flow, 3 minutes | 190 temperatures joined, 0 errors, 0 duplicates, with the same orders as the stand-alone flow. Its messages carry `bridged_by=protocol-converter_unimplemented_temperature-with-order-bridge`, those of the stand-alone flow `bridged_by=umh_core`. |
| Latency from a temperature in the UNS to its joined message in the UNS | Median 92 to 100 ms, p95 102 ms while nothing restarted. The `uns` output sends a batch every 100 ms. |
| Join flow stopped for 36 s and for 2 min, then started | It emitted exactly the temperatures written while it was stopped, with the orders that started meanwhile. No temperature lost, none twice. |
| umh-core restarted | The same: none lost, none twice. Rebuilding from 700 messages took 750 ms, right after Redpanda started. |
| An order change from 10 s ago, a temperature from 5 s ago, a temperature with `timestamp_ms` in seconds | Counted as `changed_late`, `late` and `invalid`. The order change logs a warning with `error_kind="join::late_change"`, and the 11 temperatures of those 10 s keep the order before it. The two temperatures are not joined. |
| 2,000,000 messages written in 4 s: 100 machines, 70 % other tags, 20 % temperatures, 10 % orders | The join kept up: 1 s after the burst, its lag was 1 message, and a joined message followed its temperature by 18 ms (median). It joined 399,437 of the 400,000 temperatures. The other 563 reached the UNS after a newer temperature of their machine, because the benchmark writes 8 batches at once, and were skipped as `late`. |
| Rebuild from 2,401,170 messages | 654 ms: 10,029 changes at 102 locations. |
| Memory of the join's process | Any benthos-umh process uses about 172 MB. The join adds 3 MB idle and 24 MB with 10,029 changes. Peak during the 2.4M rebuild: 275 MB. |

The topic browser of umh-core grew to 3.2 GB while it indexed the 2,000,000
messages. That is not the join.

benthos-umh tests: 40 unit tests and 3 tests against Redpanda in a container
(`make test-join-redpanda`), 90.5 % coverage.

## Limits

- **The join does not wait for the history.** It joins an event as soon as it
  reads it. If an order change reaches the UNS after temperatures it applies
  to, those temperatures keep the order before it. The join logs a warning and
  counts `changed_late`, but it does not correct them. Waiting would mean
  holding every event until each `with` tag has a message at or after its
  `timestamp_ms`. That adds latency to every event, and tags that change
  rarely would need a heartbeat.
- **Values older than the retention are gone after a restart.** An order that
  started 8 days ago is `null` after the next restart, until the next order
  starts. The source can write its current value again every day, or the
  values can go to a compacted topic.
- **One partition.** `umh.messages` has 1 partition. With more, the order in
  which messages reached the UNS is not defined across partitions, and the
  result would depend on the read order.
- **Memory grows with the changes.** The join keeps every change of the last 7
  days. 100 machines with a new order every hour are 16,800 changes.
- **Every start reads all of `umh.messages`.** 2.4M messages took 0.65 s.
- **A conflict is skipped like a repeat.** A time-series event with the same
  `timestamp_ms` as the last one and another value is counted as `repeat`.
  There is no dead-letter queue.

## Next steps

- An option to wait for the history, for joins where a late change matters.
- Values older than the retention: a compacted topic, or a heartbeat from the
  source.
- A value at a parent location, for example an order of the whole line for
  every machine on it.
- A page in the benthos-umh docs.

## Files

| File | |
|---|---|
| `config.yaml` | The umh-core config: the join as a stand-alone flow and as a bridge, and the simulated fillers. |
| `Dockerfile` | umh-core v0.45.11 with the benthos-umh binary in `bin/`. |
| `docker-compose.yaml` | umh-core with `config.yaml` in its data volume. No ports are published. |
| `verify_join.py` | Checks every joined message against its inputs. |
| `scripts/inject.sh` | Sends a late or invalid message. |
| `bench.yaml` | Writes 2,000,000 messages to `umh.messages`. |

In benthos-umh, `join_plugin/join.go` holds the rules, `offsets.go` the
commits and `input.go` the plugin.
