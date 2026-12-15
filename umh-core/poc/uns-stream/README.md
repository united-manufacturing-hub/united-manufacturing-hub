# Stream PoC: nine UNS operators as Bridges in umh-core

Nine benthos-umh inputs read the UNS and write the UNS: `join`, `expand`,
`union`, `reroute`, `send_on_trigger`, `filter`, `map`, `aggregate` and
`derive`. They share one engine, `pkg/umh/unsstream`. This directory runs
each of them as a Bridge in umh-core v0.45.11, next to a stand-alone flow
that writes their inputs. `verify.py` then checks every message the Bridges
wrote against the rules of its operator.

The operators are in benthos-umh, branch `poc/uns-stream` (a0e11393), one
directory per operator: `join_plugin/`, `expand_plugin/` and so on. The
`join` alone was tried before in `../uns-join/`.

## What it shows

Measured on 2026-12-15 in Docker on an Apple Silicon Mac, umh-core v0.45.11.

- All nine operators run as Bridges from the UNS to the UNS, with nothing
  changed in umh-core but the benthos-umh binary.
- In 25 minutes, the 12 Bridges wrote 13,730 of the 35,005 messages in
  `umh.messages`. `verify.py` found every one of them right, none missing
  and none written twice.
- A SIGKILL of two Bridges and a restart of umh-core lost no message and
  wrote none twice. No output was repeated either, although at-least-once
  allows it.
- After the restart, each stateful operator rebuilt its state from about
  27,000 messages in 16 to 27 ms.
- The whole instance used 1.57 GiB of memory: Redpanda, umh-core, the
  topic browser, the simulators and 12 benthos-umh processes.
- Stateful operators need a `umh.messages` that is not compacted. Here it
  was not, but a `uns` output can create it compacted: see below.

## An operator as a Bridge

A Bridge from the UNS to the UNS: the connection is the instance's own
Redpanda, and the operator is the input of the read flow. umh-core adds the
`uns` output, as for every Bridge, with a `bridged_by` header that names the
Bridge: `protocol-converter_<node>_<bridge>`. In v0.45.11 the node is
`unimplemented`.

```yaml
protocolConverter:
  - name: filter-capper-errors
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
              filter:
                consumer_group: filter-capper-errors
                events: _raw.status
                where:
                  field: status
                  equals: error
                output: _errors.status
```

Every operator has a `consumer_group`. Redpanda keeps under this name the
offset up to which the operator has written its output. Give every Bridge its
own; here it is the Bridge's name. `broker_address` defaults to
`localhost:9092`.

## What every operator does the same way

- **It reads `umh.messages` in order.** The topic has 1 partition.
- **Stateless operators** (`expand`, `union`, `reroute`, `filter`, and `map`
  with relational output) read from the offset their consumer group
  committed.
- **Stateful operators** (`join`, `send_on_trigger`, `map` with time-series
  output, `aggregate`, `derive`) read `umh.messages` from the first offset on
  every start. They rebuild their state from the messages before the
  committed offset and write output only from that offset on. The 7-day
  retention of the UNS decides how far back they know.
- **A new consumer group starts at the end** of `umh.messages`, and commits
  that offset at once. Its first output comes from the messages that arrive
  after its start.
- **Commits.** The offset moves past a message only once the `uns` output
  acknowledged everything the operator wrote for it. An operator that writes
  nothing still commits about once a second.
- **At least once.** After a crash, an operator writes again what it wrote
  after its last commit. The copy is byte-identical: same topic, same
  payload.
- **Counted, not stopped.** A message an operator cannot use is skipped and
  counted in the metric `<operator>_messages{outcome=...}`, with a warning in
  the log that carries `error_kind="<operator>::<kind>"`.

## umh.messages must not be compacted

A stateful operator refuses to start when the `cleanup.policy` of
`umh.messages` contains `compact`. It logs an error with
`error_kind="<operator>::topic_compacted"`. Compaction keeps only the newest
message of each UNS topic, so the state rebuilt on the next start would
differ from the state the operator had while running.

Check the topic in the container:

```sh
docker compose exec umh-core /opt/redpanda/bin/rpk topic describe umh.messages -c | grep cleanup.policy
```

The `uns` output creates `umh.messages` with its own
`cleanup.policy=compact,delete` when the topic does not exist yet
(`uns_plugin/uns_message_publisher.go` in benthos-umh). The SOURCE column
then shows `DYNAMIC_TOPIC_CONFIG`, and `defaultTopicCleanupPolicy: delete`
in `config.yaml` does not change it. On any instance where a `uns` output
created the topic, set the policy once and restart the stateful Bridges, or
umh-core:

```sh
docker compose exec umh-core /opt/redpanda/bin/rpk topic alter-config umh.messages --set cleanup.policy=delete
docker compose restart umh-core
```

In this run the step was not needed. Redpanda created `umh.messages` itself,
1 ms after the simulators' `uns` output started to connect, without a policy
of its own: umh-core runs Redpanda with `auto_create_topics_enabled: true`.
The output then found the topic and never ran its own create, as no log has
its "Created output topic" line. So the topic took the cluster default that
umh-core sets from `config.yaml`:

```text
KEY                                   VALUE       SOURCE
cleanup.policy                        delete      DEFAULT_CONFIG
retention.ms                          604800000   DEFAULT_CONFIG
```

Whether Redpanda or a `uns` output creates the topic can differ between
instances, so check the policy before you rely on a stateful operator.

## Run it

1. Build the benthos-umh binary of the branch into `bin/` (`GOARCH=amd64` on
   an x86 machine):

   ```sh
   cd <a checkout of benthos-umh on branch poc/uns-stream>
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" \
     -o <this directory>/bin/benthos ./cmd/benthos
   ```

2. Start umh-core with `config.yaml`. The stand-alone flow `simulators`
   writes the inputs of all operators, and each of the 12 Bridges runs one
   operator. No operator reads a tag that another one writes.

   ```sh
   docker compose up -d --build
   ```

   umh-core runs without a Management Console. To connect it, set
   `AUTH_TOKEN` in your shell first.

3. Check that every stateful Bridge started: see "umh.messages must not be
   compacted" above. Each Bridge logs where it starts:

   ```sh
   docker compose exec umh-core sh -c 'grep -h -e "Reading umh.messages" -e "Rebuil" /data/logs/benthos-dataflow-read-protocolconverter-*/current'
   ```

4. Watch the messages of one operator, for example the filter:

   ```sh
   docker compose exec umh-core /opt/redpanda/bin/rpk topic consume umh.messages -o end -f '%k %v\n' | grep _errors.status
   ```

5. Check every message the Bridges wrote. `verify.py` reads a dump of the
   whole topic and the logs of the Bridges. It exits with 1 on any error:

   ```sh
   docker compose exec -T umh-core /opt/redpanda/bin/rpk topic consume umh.messages -o :end \
     -f '%o\t%d\t%k\t%h{%k=%v;}\t%v\n' > dump.tsv
   mkdir -p logs
   for b in $(python3 verify.py --bridges); do
     d=/data/logs/benthos-dataflow-read-protocolconverter-$b
     docker compose exec -T umh-core sh -c "cat $d/@* $d/current 2>/dev/null; exit 0" > logs/$b.log
   done
   python3 verify.py dump.tsv --logs logs -v
   ```

   The checker of the join PoC gives a second opinion on the join:

   ```sh
   cut -f1,2,3,5 dump.tsv | tr '\t' ' ' | JOIN_OUTPUT=_with_order.temperature python3 ../uns-join/verify_join.py
   ```

6. Kill a Bridge's process, or restart umh-core, then check again:

   ```sh
   docker compose exec umh-core /command/s6-svc -k /run/service/benthos-dataflow-read-protocolconverter-filter-capper-errors
   docker compose restart umh-core
   ```

   A restart of umh-core deletes the logs of the Bridges. Copy them first,
   and put the copy in front of the new log of each Bridge (see "Hard kill
   and restart").

7. Remove everything, the data volume included: `docker compose down -v`.

## How verify.py checks

For every Bridge, `verify.py` applies the rules of its operator to the whole
topic, in offset order, as the operator does on every start. That gives every
message the Bridge must write. The rules follow the doc comments and tests of
benthos-umh. Then, per Bridge:

- Every output is one the rules give, with the same payload, after the
  message it comes from. `filter` and `reroute` must write the bytes of the
  message.
- Every message from the Bridge's start on that gives an output got it. Only
  the last 3 s of the dump may still be in flight.
- Nothing is handled twice. A byte-identical copy is allowed after a crash
  and counted as a repeat. A second, different output is an error.
- The outputs on a topic keep the order of the messages they come from.
- Every message on the Bridge's topics carries its `bridged_by`.
- Time-series outputs are exactly `timestamp_ms` and `value`, with
  `timestamp_ms` increasing per topic.

A Bridge's start is the offset its log names when it starts. Without logs,
it is the message of its first output.

## The operators

Results below are from the final check of this run: 25 minutes, with the
hard kill and the restart below. "In" counts the messages of the operator's
input tags from the Bridge's start on, "out" the messages it wrote. Every
Bridge had 0 errors, 0 repeats and 0 messages in flight.

| Bridge | In | Out |
|---|---:|---:|
| `join-temperature-with-order` | 3,137 | 3,052 |
| `expand-checkweigher-readings` | 306 | 1,530 |
| `union-hall-temperature` | 2,286 | 2,286 |
| `reroute-part-events` | 761 | 761 |
| `send-on-trigger-part-snapshot` | 3,190 | 152 |
| `filter-capper-errors` | 758 | 152 |
| `map-climate-clean` | 1,512 | 1,362 |
| `map-climate-temperature` | 1,510 | 1,360 |
| `aggregate-mill-avg-1m` | 3,010 | 50 |
| `aggregate-line-avg-1m` | 3,008 | 25 |
| `derive-part-count` | 1,501 | 1,501 |
| `derive-machine-state` | 4,497 | 1,499 |

### join

Adds to every event the value that other tags had at its `timestamp_ms`, at
the same location.

```yaml
join:
  consumer_group: join-temperature-with-order
  events: _raw.temperature
  with:
    order_number: _raw.order_number
  output: _with_order.temperature
```

Two fillers write a temperature every second, and a new order every 30 s
(filler-1) and 45 s (filler-2).

```text
umh.v1.acme.cologne.packaging.filler-1._raw.order_number      {"timestamp_ms":1797351153981,"value":"ORD-1003"}
umh.v1.acme.cologne.packaging.filler-1._raw.temperature       {"timestamp_ms":1797351161981,"value":28.6}
umh.v1.acme.cologne.packaging.filler-1._with_order.temperature
{"order_number":"ORD-1003","order_number_timestamp_ms":1797351153981,"timestamp_ms":1797351161981,"value":28.6}
```

The join skips a time-series event or `with` value that is not newer than
the last one of its topic, counted as `late` or `repeat`.

Result: 3,052 temperatures joined, none with a `null` order. 40 order
changes reached the UNS after a temperature with the same `timestamp_ms`:
the simulators write both in the same millisecond. Those temperatures kept the
order before the change, as the join is meant to do (`changed_late`, logged
as `join::late_change`). The checker of the join PoC agrees: 0 errors. From
a temperature in the UNS to its joined message in the UNS: median 57 ms,
p95 101 ms.

### expand

Turns the array in one field into one message per element.

```yaml
expand:
  consumer_group: expand-checkweigher-readings
  events: _raw.batch
  field: readings
  output: _expanded.reading
```

A checkweigher writes a batch of 5 weights every 5 s.

```text
umh.v1.acme.cologne.packaging.checkweigher-1._raw.batch
{"batch_id":"B-1797351133982","readings":[501.4,506,507.8,500.2,497.8],"timestamp_ms":1797351133982}
umh.v1.acme.cologne.packaging.checkweigher-1._expanded.reading
{"batch_id":"B-1797351133982","readings":501.4,"readings_index":0,"timestamp_ms":1797351133982}
... 4 more, readings_index 1 to 4
```

Result: 306 batches gave 1,530 readings, 5 each.

### union

Writes one tag of every location below a location into one topic of that
location, as relational records.

```yaml
union:
  consumer_group: union-hall-temperature
  location: acme.cologne.packaging
  events: _raw.hall_temperature
  output: _union.hall_temperature
```

Three lines write their hall temperature every 2 s. line-3 writes
timestamps 5 s in the past.

```text
umh.v1.acme.cologne.packaging.line-1._raw.hall_temperature  {"timestamp_ms":1797351137982,"value":23.1}
umh.v1.acme.cologne.packaging.line-2._raw.hall_temperature  {"timestamp_ms":1797351137982,"value":22}
umh.v1.acme.cologne.packaging._union.hall_temperature  {"timestamp_ms":1797351137982,"location":"acme.cologne.packaging.line-1","value":23.1}
umh.v1.acme.cologne.packaging._union.hall_temperature  {"timestamp_ms":1797351137982,"location":"acme.cologne.packaging.line-2","value":22}
```

Result: 2,286 records from the 3 lines, one per message. The topic goes back
in time 584 times, because line-3 is 5 s behind. Relational records may do
that: each location keeps its own order. The authors' own checker agrees: 0
errors.

### reroute

Moves the events of one topic, unchanged, to the location of the first
route whose condition they meet.

```yaml
reroute:
  consumer_group: reroute-part-events
  from: acme.cologne.mes
  events: _raw.part_event
  routes:
    - where: {field: line, equals: 1}
      to: acme.cologne.packaging.line-1
    - where: {field: line, equals: 2}
      to: acme.cologne.packaging.line-2
```

The MES writes a part event every 2 s, for line 2, 1, 2, and so on.

```text
umh.v1.acme.cologne.mes._raw.part_event                {"line":1,"part":"P-22","timestamp_ms":1797351135983}
umh.v1.acme.cologne.packaging.line-1._raw.part_event   {"line":1,"part":"P-22","timestamp_ms":1797351135983}
```

An event that meets no route stays where it is: `unmatched`, or `no_value`
(field missing or null) or `wrong_type` by the first route that cannot
compare it.

Result: 761 events, each written once to its line with the same bytes.

### send_on_trigger

On every trigger message, writes a snapshot of the values other tags had at
the trigger's `timestamp_ms`, at the same location.

```yaml
send_on_trigger:
  consumer_group: send-on-trigger-part-snapshot
  trigger: _raw.part_finished
  values: [_raw.process]
  output: _snapshot.part_finished
```

`_raw.process` takes every tag below it. press-1 writes pressure and
temperature every second, and a finished part every 10 s.

```text
umh.v1.acme.cologne.packaging.press-1._raw.process.pressure     {"timestamp_ms":1797351163983,"value":164.1}
umh.v1.acme.cologne.packaging.press-1._raw.process.temperature  {"timestamp_ms":1797351163983,"value":64.1}
umh.v1.acme.cologne.packaging.press-1._raw.part_finished        {"part_id":"P-8","timestamp_ms":1797351163984}
umh.v1.acme.cologne.packaging.press-1._snapshot.part_finished
{"timestamp_ms":1797351163984,"trigger":{"part_id":"P-8"},"values":{"_raw.process.pressure":{"timestamp_ms":1797351163983,"value":164.1},"_raw.process.temperature":{"timestamp_ms":1797351163983,"value":64.1}}}
```

Result: 152 snapshots, one per finished part. In 84 cases a new value with
the trigger's own `timestamp_ms` reached the UNS after the trigger: the
simulators write both in the same millisecond. The snapshot then holds the
value before it (`changed_late`, logged as `send_on_trigger::late_change`).
This is the first open question of `send_on_trigger` below.

### filter

Forwards, unchanged, the messages whose field meets a condition.

```yaml
filter:
  consumer_group: filter-capper-errors
  events: _raw.status
  where:
    field: status
    equals: error
  output: _errors.status
```

capper-1 writes its status every 2 s: ok, ok, warning, ok, error, and again.

```text
umh.v1.acme.cologne.packaging.capper-1._raw.status     {"code":503,"status":"error","timestamp_ms":1797351159984}
umh.v1.acme.cologne.packaging.capper-1._errors.status  {"code":503,"status":"error","timestamp_ms":1797351159984}
```

The other statuses count as `dropped`. A missing or null field counts as
`no_value`, a value of another type as `wrong_type`. `reroute` uses the same
`where`.

Result: 152 errors of 758 statuses forwarded with the same bytes, 606
dropped. The simulator writes only strings, so no message was `no_value` or
`wrong_type`.

### map

Removes, renames, casts and adds fields, and writes time-series or
relational output. Two Bridges map the same records.

```yaml
map:
  consumer_group: map-climate-clean
  events: _raw.climate
  output: _clean.climate
  output_format: relational
  rename:
    temp: temperature_c
  cast:
    temperature_c: float
    humidity: int
  add:
    unit: C
```

```yaml
map:
  consumer_group: map-climate-temperature
  events: _raw.climate
  output: _climate.temperature
  output_format: time-series
  remove: [humidity]
  rename:
    temp: value
  cast:
    value: float
```

Two labelers write a climate record as text every 2 s. labeler-2 writes
`"n/a"` as temperature in every 5th record.

```text
umh.v1.acme.cologne.packaging.labeler-1._raw.climate        {"humidity":"42","temp":"20.6","timestamp_ms":1797351141984}
umh.v1.acme.cologne.packaging.labeler-1._clean.climate      {"humidity":42,"temperature_c":20.6,"timestamp_ms":1797351141984,"unit":"C"}
umh.v1.acme.cologne.packaging.labeler-1._climate.temperature  {"timestamp_ms":1797351141984,"value":20.6}
```

The record with `"n/a"` gives no output: `cast_failed`, with a warning for
each.

Result: the two Bridges mapped 1,362 and 1,360 records, and each skipped 150
with `"n/a"` as `cast_failed`. They started 55 messages apart, hence the
difference. Every time-series output was exactly `timestamp_ms` and `value`.

### aggregate

Calculates `avg`, `sum`, `min`, `max` or `count` over windows of event time,
per location or per group of locations.

```yaml
aggregate:
  consumer_group: aggregate-mill-avg-1m
  events: _raw.spindle_temperature
  function: avg
  window: 1m
  output: _agg.spindle_temperature_avg_1m
```

The second Bridge adds `group_by_level: 3`: one result for both mills of
`line-1`, written at `acme.cologne.machining.line-1`. Two mills write a
spindle temperature every second. A result is time-series, with the end of
its window as `timestamp_ms`. It comes with the first value after the
window.

```text
umh.v1.acme.cologne.machining.line-1.mill-1._agg.spindle_temperature_avg_1m  {"timestamp_ms":1797351240000,"value":64.60333333333334}
umh.v1.acme.cologne.machining.line-1.mill-2._agg.spindle_temperature_avg_1m  {"timestamp_ms":1797351240000,"value":54.60333333333334}
umh.v1.acme.cologne.machining.line-1._agg.spindle_temperature_avg_1m         {"timestamp_ms":1797351240000,"value":59.60333333333333}
```

Result: 25 results per mill and 25 for the line, one per minute, without a
gap. Means over the run: 64.94 (mill-1), 54.94 (mill-2) and 59.94 (line-1).

### derive

Calculates one value per event: the increase of a counter, or a Bloblang
mapping over the event and the values of other tags at its `timestamp_ms`.

```yaml
derive:
  consumer_group: derive-part-count
  events: _raw.counter
  calculate: increase
  output: _derived.part_count
```

```yaml
derive:
  consumer_group: derive-machine-state
  events: _raw.running
  with:
    speed: _raw.speed
    fault: _raw.fault
  mapping: |
    root = if this.fault == true { "fault" } else if this.value == true && this.speed.or(0) > 0 { "producing" } else { "idle" }
  output: _derived.state
```

palletizer-1 writes a part counter, running, speed and fault every second.
The counter goes back to 0 every 5 minutes. A 10-minute cycle stops the
machine in minutes 3 and 4, has a fault in minute 7, and speed 0 while
running in minute 8.

```text
umh.v1.acme.cologne.packaging.palletizer-1._raw.counter         {"timestamp_ms":1797351149985,"value":209}
umh.v1.acme.cologne.packaging.palletizer-1._raw.counter         {"timestamp_ms":1797351150985,"value":210}
umh.v1.acme.cologne.packaging.palletizer-1._derived.part_count  {"timestamp_ms":1797351150985,"value":1}

umh.v1.acme.cologne.packaging.palletizer-1._raw.running  {"timestamp_ms":1797351151987,"value":true}
umh.v1.acme.cologne.packaging.palletizer-1._raw.speed    {"timestamp_ms":1797351151987,"value":100}
umh.v1.acme.cologne.packaging.palletizer-1._raw.fault    {"timestamp_ms":1797351151987,"value":false}
umh.v1.acme.cologne.packaging.palletizer-1._derived.state  {"timestamp_ms":1797351151987,"value":"producing"}
```

Result: 1,501 part counts, one per counter value, and 1,499 states: 887
`producing`, 485 `idle`, 127 `fault`. 7 states differ from the 10-minute
cycle, each at the first `running` value of a minute. The `speed` or `fault`
of that second had a `timestamp_ms` a few ms later, or reached the UNS after
the `running` value, so the state used the value before. The rules give
exactly those 7.

## Hard kill and restart

| Test | Result |
|---|---|
| After 15 minutes, SIGKILL of the benthos process of `filter-capper-errors` (stateless) and `aggregate-line-avg-1m` (stateful), with `s6-svc -k`, at 16:27:37 UTC | S6 restarted both within 2 s. Just before the kill, both groups had committed the end of the topic: offset 21,909, lag 0. The filter read on from 21,909. The aggregate rebuilt its state from 21,952 messages in 14 ms and wrote from 21,909 on. Checked 3 minutes later: nothing lost, nothing twice, no repeat. |
| `docker compose restart umh-core` at 16:31:08, then 5 minutes | Redpanda kept its data. The 12 Bridges started again 9 to 38 s after the container, one after the other. Each read on from the offset its group had committed (26,800 to 26,814). The stateful ones rebuilt from about 27,000 messages in 16 to 27 ms. Nothing lost, nothing twice, no repeat: each Bridge had committed what it wrote before it stopped. |

No output was repeated in either test. At-least-once would allow a
byte-identical repeat of the outputs written after the last commit. A Bridge
commits as soon as the `uns` output acknowledges a batch, so only a crash in
that short window repeats an output.

The restart deleted the logs of the 12 Bridges. umh-core removes a service's
log directory together with the service (`pkg/service/s6/lifecycle.go`), and
it did that for every Bridge during the restart. The logs of the stand-alone
flow, Redpanda and umh-core stayed. `verify.py` takes each Bridge's start
from its log, so the final check used the logs copied before the restart,
followed by the new ones. Without logs, `verify.py` takes the message of a
Bridge's first output as its start: that check also gives 0 errors.

## Open questions

From the authors of the operators, one line each.

All operators:

- The engine assumes `umh.messages` has 1 partition, as umh-core sets it up.
- No dead-letter queue: invalid messages and conflicting values are skipped and counted.
- The `uns` output writes up to 100 batches at once and retries a failed one, so a retried batch could land after a newer one. Not seen yet.
- A batch the `uns` output rejects is retried forever, so the operator stops at that message.
- Nothing checks across flows: two operators can feed each other in a loop, and a copied Bridge with the same consumer group writes everything twice.

join:

- No wait for a slow input: a value that reaches the UNS after its event does not change that event (`changed_late`).
- A value that last changed more than 7 days ago is `null` after a restart (`unmatched`).
- The history keeps every change for 7 days. Nothing prunes it yet.

expand:

- The output is relational, also when the elements are plain numbers.

union:

- The field is `location`, where UMH elsewhere says `location_path`. To be decided once for all operators.

reroute:

- No default route: an event that meets no route is written nowhere.
- A late time-series event at `from` can be the first event in its target topic, where readers accept it.
- Several sources need several flows.

send_on_trigger:

- No wait for the history to reach the trigger's time, as the handbook's state page suggests.
- `values: [_raw]` holds every raw change at the location for 7 days.
- A value's version is when it started, so a constant value shows an old `timestamp_ms`. Add the time of its latest message?
- Every trigger message fires. A condition needs a filter before it.

filter:

- No `not_one_of`, no selecting null, top-level keys only, no location filter.
- Stateless, so repeats and late time-series messages pass as they are.

map:

- A time-series map replays up to 7 days on every start.
- One message with a timestamp far in the future blocks that location's time-series output until the clock passes it.
- One warning per skipped live message, so a source that never fits logs on every message.

aggregate:

- `avg` is the plain mean of the values received, not weighted by time.
- A result comes with the next event: a line that stops gets its last result only when it sends again.
- One clock running more than a window ahead closes its line's windows early.
- 24h windows run from midnight to midnight UTC. No weekly or monthly windows.

derive:

- Only the `events` tag triggers a calculation. Recalculating on any input change is open.
- `increase` counts a glitch (1000, 0, 1001) as a reset, and loses the counts just before a wrapping counter wraps.
- The part count is a delta per event. Parts per interval would be an aggregate after it.
- Late relational events are skipped.

## Files

| File | |
|---|---|
| `config.yaml` | The umh-core config: the stand-alone flow `simulators` and the 12 Bridges. |
| `Dockerfile` | umh-core v0.45.11 with the benthos-umh binary in `bin/`. |
| `docker-compose.yaml` | umh-core with `config.yaml` in its data volume. No ports are published. |
| `verify.py` | Checks every message of the Bridges against the rules of its operator. |
