"""Check every operator bridge of the stream PoC against its inputs in the UNS.

Reads a dump of umh.messages, one message per line, with the fields offset,
Kafka timestamp in ms, key, headers and value separated by tabs. From this
directory:

    docker compose exec -T umh-core /opt/redpanda/bin/rpk topic consume umh.messages \
        -o :end -f '%o\t%d\t%k\t%h{%k=%v;}\t%v\n' > dump.tsv
    python3 verify.py dump.tsv

With --logs DIR it also reads DIR/<bridge>.log, the log of each bridge, for
the offset each one started from:

    mkdir -p logs
    for b in $(python3 verify.py --bridges); do
      d=/data/logs/benthos-dataflow-read-protocolconverter-$b
      docker compose exec -T umh-core sh -c "cat $d/@* $d/current 2>/dev/null; exit 0" > logs/$b.log
    done
    python3 verify.py dump.tsv --logs logs

The checker of the join PoC reads the same dump for a second opinion on the
join:

    cut -f1,2,3,5 dump.tsv | tr '\t' ' ' | JOIN_OUTPUT=_with_order.temperature python3 ../uns-join/verify_join.py

For every bridge it applies the rules of its operator to the whole topic, in
offset order, as the operator does on every start. That gives every message
the bridge must write, and the message each one comes from. A new consumer
group starts at the end of umh.messages, so only the messages from the
bridge's start on count. The start is the offset that the bridge's log names
on its last start before its first output ("Reading umh.messages from
offsets map[0:N] on", or "emitting from offsets map[0:N] on" for a stateful
operator), or on its first start if it names none before. Without the log,
it is the message that gave the first output.

The checks, per bridge:

  - Every message on the bridge's output topics carries bridged_by
    protocol-converter_<node>_<bridge>, and no message elsewhere names it.
  - Every output is one that the rules give for a message from the start on,
    with the same payload, at a higher offset. Filter and reroute must write
    the bytes of the message.
  - Every message from the start on that gives an output got it, unless it
    reached the UNS in the last 3 s of the dump (in flight).
  - Nothing is handled twice. A byte-identical copy of an output is allowed,
    at least once after a crash, and counted as a repeat.
  - The outputs on a topic keep the order of the messages they come from.
  - The outputs of map-climate-temperature, aggregate and derive must be
    time-series: exactly timestamp_ms and value, with timestamp_ms strictly
    increasing per topic.

The rules, from the doc comments and tests of benthos-umh, branch
poc/uns-stream, and from the expectations of their authors:

  join             A temperature gets the order valid at its timestamp_ms at
                   its location, among the orders that reached the UNS before
                   it, and the timestamp_ms at which that order started. A
                   temperature not newer than the last one there is skipped,
                   and so is an order not newer than the last one of its
                   topic. Otherwise the rules of ../uns-join/verify_join.py.
  expand           A batch becomes one message per reading, with the batch's
                   other fields and readings_index.
  union            A time-series hall temperature at acme.cologne.packaging
                   or below becomes {timestamp_ms, location, value} at
                   acme.cologne.packaging.
  reroute          A part event of acme.cologne.mes goes, unchanged, to line-1
                   or line-2 by its field line.
  send_on_trigger  A finished part gets every _raw.process tag of its location
                   with the value valid at its timestamp_ms, among the values
                   that reached the UNS before it, and the timestamp_ms at
                   which that value started. A time-series value not newer
                   than the last one of its topic is skipped.
  filter           A status whose field status is the string "error" goes
                   on, unchanged.
  map              clean: temp renamed to temperature_c and cast to float,
                   humidity cast to int, unit "C" added. temperature:
                   humidity removed, temp renamed to value and cast to float,
                   and a record not newer than the last one written at its
                   location skipped. A record that cannot be cast is skipped.
  aggregate        The average of the spindle temperatures of each minute,
                   per mill and per line (level 3), at the minute's end. The
                   first value after a minute closes it; a line closes it
                   once both mills passed its end, or one mill is more than a
                   minute ahead of the other. A value not newer than the last
                   one of its mill, or in a closed minute, is skipped.
  derive           part count: the increase of the counter since its previous
                   value, or its new value after a reset; nothing for the
                   first value. machine state: fault, producing or idle from
                   running and the speed and fault valid at its timestamp_ms.
                   A value not newer than the previous one is skipped.

Prints one line per bridge: the offset it started from, the messages of its
input tags from then on (in), the messages it wrote (out), how many of them
are repeats, the outputs still in flight and the errors, then the first
errors of each bridge. -v adds per bridge the outcomes as the operator
counts them in <operator>_messages, its starts from the log and notes.
Exits with 1 on any error.
"""
import argparse
import bisect
import collections
import datetime
import json
import math
import os
import re
import sys

MIN_TS = 100_000_000_000  # 1973-03-03: anything smaller is 0 or in seconds
IN_FLIGHT_MS = 3_000
SHOW_ERRORS = 5
BRIDGED_BY = re.compile(r"(?:^|[;\s])bridged_by=([A-Za-z0-9_.-]*)")
BRIDGE_OF = re.compile(r"^protocol-converter_[A-Za-z0-9-]+_([A-Za-z0-9-]+)$")
LOG_START = re.compile(r"(?:Reading umh\.messages|emitting) from offsets map\[0:(\d+)\] on")
LOG_REBUILT = re.compile(r"Rebuilt the \w+ state from (\d+) messages in ([0-9.]+[a-zµ]+)")
LOG_KIND = re.compile(r'error_kind="?([A-Za-z0-9_:]+)')


# The UNS: topics and payloads, as unsstream reads them.

def split_topic(key):
    """The location path and the tag path of a UNS topic."""
    if not key.startswith("umh.v1."):
        return None, None
    rest = key[len("umh.v1."):]
    i = rest.find("._")
    return (None, None) if i <= 0 else (rest[:i], rest[i + 1:])


def topic_of(location, tag):
    return "umh.v1." + location + "." + tag


def parse_json(raw):
    try:
        return json.loads(raw)
    except ValueError:
        return None


def parse_payload(raw):
    """A JSON object with timestamp_ms, an integer in milliseconds."""
    fields = parse_json(raw)
    if not isinstance(fields, dict):
        return None, None
    ts = fields.get("timestamp_ms")
    if not isinstance(ts, int) or isinstance(ts, bool) or ts < MIN_TS:
        return None, None
    return fields, ts


def is_time_series(fields):
    return "value" in fields and len(fields) == 2


def value_of(fields):
    """The value of a time-series payload, or a relational one without timestamp_ms."""
    if is_time_series(fields):
        return fields["value"]
    return {k: v for k, v in fields.items() if k != "timestamp_ms"}


def is_number(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool)


def json_type(v):
    if v is None:
        return "null"
    if isinstance(v, bool):
        return "boolean"
    if is_number(v):
        return "number"
    if isinstance(v, str):
        return "string"
    return "array" if isinstance(v, list) else "object"


def same(a, b):
    """Whether two JSON values are equal: numbers by value, true never 1."""
    if is_number(a) and is_number(b):
        return a == b
    if json_type(a) != json_type(b):
        return False
    if isinstance(a, dict):
        return a.keys() == b.keys() and all(same(a[k], b[k]) for k in a)
    if isinstance(a, list):
        return len(a) == len(b) and all(same(x, y) for x, y in zip(a, b))
    return a == b


def show(value, width=160):
    text = value if isinstance(value, str) else json.dumps(value, separators=(",", ":"))
    return text if len(text) <= width else text[:width - 3] + "..."


class History:
    """The values of one tag at one location by timestamp_ms, as unsstream.History keeps them."""

    def __init__(self):
        self.ts, self.keys, self.values = [], [], []

    def add(self, ts, value):
        """Records a value and reports whether it changed the history."""
        key = json.dumps(value, sort_keys=True, separators=(",", ":"))
        i = bisect.bisect_right(self.ts, ts)
        if i > 0 and (self.ts[i - 1] == ts or self.keys[i - 1] == key):
            return False
        self.ts.insert(i, ts)
        self.keys.insert(i, key)
        self.values.insert(i, value)
        if i + 1 < len(self.ts) and self.keys[i + 1] == key:
            del self.ts[i + 1], self.keys[i + 1], self.values[i + 1]
        return True

    def at(self, ts):
        """The value valid at ts and the timestamp_ms it started at, or (None, None)."""
        i = bisect.bisect_right(self.ts, ts)
        return (None, None) if i == 0 else (self.values[i - 1], self.ts[i - 1])


def where(fields, field, op, want):
    """What a where condition finds in a payload, as unsstream.Where.Check does:
    "met", "not_met", "no_value" (the field is missing or null) or "wrong_type"
    (no value of the condition has the field's JSON type)."""
    got = fields.get(field)
    if got is None:
        return "no_value"
    if op in ("greater_than", "less_than"):
        if not is_number(got):
            return "wrong_type"
        return "met" if (got > want if op == "greater_than" else got < want) else "not_met"
    wants = want if op == "one_of" else [want]
    if not any(json_type(got) == json_type(w) for w in wants):
        return "wrong_type"
    hit = any(json_type(got) == json_type(w) and got == w for w in wants)
    return "met" if hit != (op == "not_equals") else "not_met"


# The operators. handle() gets every message of the tags an operator reads,
# in offset order, and returns its outcome and outputs, as the operator's
# Handle does with live=true. Every operator updates its state the same way
# for a message before its resume point, so one pass from offset 0 gives the
# outputs of every start.

class Operator:
    kind = ""
    time_series = False  # every output must be time-series
    exact = False  # every output is the bytes of the message it comes from

    def __init__(self, name):
        self.name = name

    def reads(self, key, location, tag):
        raise NotImplementedError

    def handle(self, key, location, tag, raw, fields, ts):
        raise NotImplementedError

    def key_of(self, topic, payload):
        """Identifies an output: one message gives at most one per key."""
        return topic, payload.get("timestamp_ms")

    def notes(self, outputs):
        return []


class Join(Operator):
    kind = "join"

    def __init__(self, name, events, with_, output):
        super().__init__(name)
        self.events, self.with_, self.output = events, with_, output
        self.fields = {tag: field for field, tag in with_.items()}
        self.history = collections.defaultdict(lambda: collections.defaultdict(History))
        self.last = {}  # location -> timestamp_ms of its newest event
        self.last_value = {}  # UNS topic of a with tag -> timestamp_ms of its newest time-series value

    def reads(self, key, location, tag):
        return tag == self.events or tag in self.fields

    def handle(self, key, location, tag, raw, fields, ts):
        last = self.last.get(location)
        if fields is None:
            return "invalid", []
        if tag in self.fields:
            # A time-series value at or before the last one of its topic is a
            # repeat or late, and the join skips it. A relational one is a
            # correction, and goes in its place.
            if is_time_series(fields):
                newest = self.last_value.get(key, 0)
                if ts <= newest:
                    return ("repeat" if ts == newest else "late"), []
                self.last_value[key] = ts
            if not self.history[location][self.fields[tag]].add(ts, value_of(fields)):
                return "unchanged", []
            return ("changed_late" if last is not None and ts <= last else "changed"), []
        if is_time_series(fields) and last is not None and ts <= last:
            return ("repeat" if ts == last else "late"), []
        self.last[location] = ts if last is None else max(last, ts)
        out, outcome = dict(fields), "joined"
        for field in self.with_:
            value, at = self.history[location][field].at(ts)
            if at is None:
                outcome = "unmatched"
            out[field], out[field + "_timestamp_ms"] = value, at
        return outcome, [(topic_of(location, self.output), out)]

    def notes(self, outputs):
        unmatched = sum(1 for _, p in outputs if any(p.get(f) is None for f in self.with_))
        return [f"{unmatched} joined messages with a field null"]


class Expand(Operator):
    kind = "expand"

    def __init__(self, name, events, field, output):
        super().__init__(name)
        self.events, self.field, self.output = events, field, output
        self.index = field + "_index"

    def reads(self, key, location, tag):
        return tag == self.events

    def handle(self, key, location, tag, raw, fields, ts):
        if fields is None:
            return "invalid", []
        elements = fields.get(self.field)
        if not isinstance(elements, list):
            return "no_array", []
        if not elements:
            return "empty", []
        if self.index in fields:
            return "index_taken", []
        outs = []
        for i, element in enumerate(elements):
            out = dict(fields)
            out[self.field], out[self.index] = element, i
            outs.append((topic_of(location, self.output), out))
        return "expanded", outs

    def key_of(self, topic, payload):
        return topic, payload.get("timestamp_ms"), payload.get(self.index)


class Union(Operator):
    kind = "union"

    def __init__(self, name, location, events, output):
        super().__init__(name)
        self.location, self.events = location, events
        self.topic = topic_of(location, output)

    def reads(self, key, location, tag):
        return tag == self.events and (location == self.location or location.startswith(self.location + "."))

    def handle(self, key, location, tag, raw, fields, ts):
        if fields is None:
            return "invalid", []
        if not is_time_series(fields):
            return "not_timeseries", []
        return "combined", [(self.topic, {"timestamp_ms": ts, "location": location, "value": fields["value"]})]

    def key_of(self, topic, payload):
        return topic, payload.get("location"), payload.get("timestamp_ms")

    def notes(self, outputs):
        back, last = 0, None
        for _, p in outputs:
            back += last is not None and p["timestamp_ms"] < last
            last = p["timestamp_ms"]
        return [f"records from {len({p['location'] for _, p in outputs})} locations; "
                f"the topic goes back in time {back} times, as relational data may"]


class Reroute(Operator):
    kind = "reroute"
    exact = True

    def __init__(self, name, from_, events, routes):
        super().__init__(name)
        self.events, self.routes = events, routes  # routes: (field, op, value, to)
        self.topic = topic_of(from_, events)

    def reads(self, key, location, tag):
        return key == self.topic

    def handle(self, key, location, tag, raw, fields, ts):
        if fields is None:
            return "invalid", []
        # The first route that cannot compare the event says why it met none.
        outcome = "unmatched"
        for field, op, want, to in self.routes:
            match = where(fields, field, op, want)
            if match == "met":
                return "rerouted", [(topic_of(to, self.events), raw)]
            if outcome == "unmatched" and match != "not_met":
                outcome = match
        return outcome, []


class SendOnTrigger(Operator):
    kind = "send_on_trigger"

    def __init__(self, name, trigger, values, output):
        super().__init__(name)
        self.trigger, self.values, self.output = trigger, values, output
        self.tags = collections.defaultdict(dict)  # location -> tag -> [History, last timestamp_ms]
        self.last = {}  # location -> timestamp_ms of its newest trigger

    def entry_of(self, tag):
        return next((e for e in self.values if tag == e or tag.startswith(e + ".")), None)

    def reads(self, key, location, tag):
        return tag == self.trigger or self.entry_of(tag) is not None

    def handle(self, key, location, tag, raw, fields, ts):
        last = self.last.get(location, 0)
        if fields is None:
            return "invalid", []
        if tag == self.trigger:
            if is_time_series(fields) and ts <= last:
                return ("repeat" if ts == last else "late"), []
            self.last[location] = max(last, ts)
            values, found = {}, set()
            for t, (history, _) in self.tags[location].items():
                value, at = history.at(ts)
                if at is not None:
                    values[t] = {"timestamp_ms": at, "value": value}
                    found.add(self.entry_of(t))
            outcome = "sent"
            for entry in self.values:
                if entry not in found:
                    values[entry], outcome = None, "unmatched"
            out = {"timestamp_ms": ts, "trigger": value_of(fields), "values": values}
            return outcome, [(topic_of(location, self.output), out)]
        state = self.tags[location].setdefault(tag, [History(), 0])
        if is_time_series(fields):
            if ts <= state[1]:
                return ("repeat" if ts == state[1] else "late"), []
            state[1] = ts
        if not state[0].add(ts, value_of(fields)):
            return "unchanged", []
        return ("changed_late" if ts <= last else "changed"), []


class Filter(Operator):
    kind = "filter"
    exact = True

    def __init__(self, name, events, field, op, want, output):
        super().__init__(name)
        self.events, self.field, self.op, self.want, self.output = events, field, op, want, output

    def reads(self, key, location, tag):
        return tag == self.events

    def handle(self, key, location, tag, raw, fields, ts):
        if fields is None:
            return "invalid", []
        match = where(fields, self.field, self.op, self.want)
        if match == "met":
            return "kept", [(topic_of(location, self.output), raw)]
        return {"not_met": "dropped"}.get(match, match), []


def cast(value, to):
    """map's cast: (True, the value as type to), or (False, None) if that would change it."""
    def as_type(b):
        return ("true" if b else "false") if to == "string" else b if to == "bool" else int(b)

    if value is None:
        return True, None
    if isinstance(value, bool):
        return True, as_type(value)
    if isinstance(value, (dict, list)):
        return False, None
    if to == "string":
        return True, value if isinstance(value, str) else json.dumps(value)
    text = value.strip() if isinstance(value, str) else json.dumps(value)
    if text.lower() in ("true", "false"):
        return True, as_type(text.lower() == "true")
    try:
        number = float(text)
    except ValueError:
        number = math.nan
    if not math.isfinite(number):
        return False, None
    if to == "bool":
        return (True, number == 1) if number in (0, 1) else (False, None)
    if to == "float":
        return True, number
    if re.fullmatch(r"[+-]?[0-9]+", text):
        return True, int(text)
    if number != math.trunc(number) or abs(number) >= 2 ** 53:
        return False, None
    return True, int(number)


class Map(Operator):
    kind = "map"

    def __init__(self, name, events, output, output_format, remove=(), rename=None, cast_=None, add=None):
        super().__init__(name)
        self.events, self.output = events, output
        self.remove, self.rename, self.cast, self.add = set(remove), rename or {}, cast_ or {}, add or {}
        self.time_series = output_format == "time-series"
        self.last = {}  # time-series: location -> timestamp_ms of the last message written

    def reads(self, key, location, tag):
        return tag == self.events

    def handle(self, key, location, tag, raw, fields, ts):
        if fields is None:
            return "invalid", []
        last = self.last.get(location)
        if self.time_series and last is not None and ts <= last:
            return ("repeat" if ts == last else "late"), []
        out = {k: v for k, v in fields.items() if k not in self.rename and k not in self.remove}
        for old in sorted(self.rename):
            if old not in fields:
                return "missing_field", []
            if self.rename[old] in out:
                return "conflict", []
            out[self.rename[old]] = fields[old]
        for field in sorted(self.cast):
            if field not in out:
                return "missing_field", []
            ok, out[field] = cast(out[field], self.cast[field])
            if not ok:
                return "cast_failed", []
        for field in sorted(self.add):
            if field in out:
                return "conflict", []
            out[field] = self.add[field]
        if is_time_series(out) != self.time_series:
            return "wrong_format", []
        if self.time_series:
            self.last[location] = ts
        return "mapped", [(topic_of(location, self.output), out)]


class Aggregate(Operator):
    kind = "aggregate"
    time_series = True

    def __init__(self, name, events, function, window_ms, output, group_by_level=None):
        super().__init__(name)
        self.events, self.function, self.length, self.output = events, function, window_ms, output
        self.level = group_by_level
        self.groups = {}  # location of the group -> its windows

    def reads(self, key, location, tag):
        return tag == self.events

    def group_of(self, location):
        if self.level is None:
            return location
        levels = location.split(".")
        return None if len(levels) <= self.level else ".".join(levels[:self.level + 1])

    def handle(self, key, location, tag, raw, fields, ts):
        group = self.group_of(location)
        if group is None:
            return "no_group", []
        if fields is None:
            return "invalid", []
        if not is_time_series(fields) or not is_number(fields["value"]):
            return "not_a_number", []
        g = self.groups.setdefault(group, {"last": {}, "closed_until": 0, "open": []})
        last = g["last"].get(location)
        if last is not None and ts <= last:
            return ("repeat" if ts == last else "late"), []
        if ts < g["closed_until"]:
            g["last"][location] = ts
            return "window_closed", []
        if not self.add(self.window(g, ts - ts % self.length), float(fields["value"])):
            return "out_of_range", []
        g["last"][location] = ts
        closed = self.close(g)
        outs = [(topic_of(group, self.output), {"timestamp_ms": w["start"] + self.length, "value": self.result(w)})
                for w in closed]
        return ("closed" if outs else "added"), outs

    @staticmethod
    def window(g, start):
        i = 0
        while i < len(g["open"]) and g["open"][i]["start"] < start:
            i += 1
        if i == len(g["open"]) or g["open"][i]["start"] != start:
            g["open"].insert(i, {"start": start, "count": 0, "value": 0.0})
        return g["open"][i]

    def add(self, w, v):
        if self.function in ("sum", "avg"):
            if math.isinf(w["value"] + v):
                return False
            w["value"] += v
        elif self.function == "min" and (w["count"] == 0 or v < w["value"]):
            w["value"] = v
        elif self.function == "max" and (w["count"] == 0 or v > w["value"]):
            w["value"] = v
        w["count"] += 1
        return True

    def close(self, g):
        """Closes the windows every location of the group passed, or that only a lagging one has not."""
        newest = max([0] + list(g["last"].values()))
        passed = newest
        for t in g["last"].values():
            if newest - t <= self.length:
                passed = min(passed, t)
        g["closed_until"] = max(g["closed_until"], passed - passed % self.length)
        n = 0
        while n < len(g["open"]) and g["open"][n]["start"] + self.length <= g["closed_until"]:
            n += 1
        closed, g["open"] = g["open"][:n], g["open"][n:]
        return closed

    def result(self, w):
        if self.function == "count":
            return w["count"]
        return w["value"] / w["count"] if self.function == "avg" else w["value"]

    def notes(self, outputs):
        by_topic = collections.defaultdict(list)
        for topic, p in outputs:
            by_topic[topic].append(p)
        notes = []
        for topic, ps in sorted(by_topic.items()):
            ends = [p["timestamp_ms"] for p in ps]
            gaps = sum(1 for a, b in zip(ends, ends[1:]) if b - a != self.length)
            mean = sum(p["value"] for p in ps) / len(ps)
            notes.append(f"{split_topic(topic)[0]}: {len(ps)} results, mean {mean:.2f}, {gaps} gaps between windows")
        return notes


def increase(this):
    """derive's calculate: increase. (True, result or None), or (False, None) if it fails."""
    previous, now = this["previous"], this["value"]
    if previous is None:
        return True, None
    if not is_number(now):
        return False, None
    if not is_number(previous["value"]):
        return True, None
    now, before = float(now), float(previous["value"])
    return True, max(now, 0.0) if now < before else now - before


def machine_state(this):
    """derive-machine-state's mapping:
    root = if this.fault == true { "fault" } else if this.value == true && this.speed.or(0) > 0 { "producing" } else { "idle" }
    """
    if this.get("fault") is True:
        return True, "fault"
    if this.get("value") is not True:
        return True, "idle"
    speed = 0 if this.get("speed") is None else this["speed"]
    if not is_number(speed):
        return False, None
    return True, "producing" if speed > 0 else "idle"


def scheduled_state(ts):
    """The state the derive simulators aim at: a 10-minute cycle by the clock."""
    minute = ts // 60_000 % 10
    return "fault" if minute == 7 else "idle" if minute in (3, 4, 8) else "producing"


class Derive(Operator):
    kind = "derive"
    time_series = True  # both calculations here return a number or a string

    def __init__(self, name, events, calculation, output, with_=None):
        super().__init__(name)
        self.events, self.calculate, self.output = events, calculation, output
        self.with_ = with_ or {}
        self.fields = {tag: field for field, tag in self.with_.items()}
        self.history = collections.defaultdict(lambda: collections.defaultdict(History))
        self.last = {}  # location -> (timestamp_ms, value) of its newest event
        self.formats = {}  # location -> whether its output is time-series

    def reads(self, key, location, tag):
        return tag == self.events or tag in self.fields

    def handle(self, key, location, tag, raw, fields, ts):
        previous = self.last.get(location)
        if fields is None:
            return "invalid", []
        if tag in self.fields:
            if not self.history[location][self.fields[tag]].add(ts, value_of(fields)):
                return "unchanged", []
            return ("changed_late" if previous is not None and ts <= previous[0] else "changed"), []
        if previous is not None and ts <= previous[0]:
            return ("repeat" if ts == previous[0] else "late"), []
        value = value_of(fields)
        self.last[location] = (ts, value)
        this = {"timestamp_ms": ts, "value": value,
                "previous": None if previous is None else {"timestamp_ms": previous[0], "value": previous[1]}}
        for field in self.with_:
            this[field] = self.history[location][field].at(ts)[0]
        ok, result = self.calculate(this)
        if not ok:
            return "failed", []
        if result is None:
            return "no_result", []
        out = dict(result) if isinstance(result, dict) else {"value": result}
        out["timestamp_ms"] = ts
        if self.formats.setdefault(location, is_time_series(out)) != is_time_series(out):
            return "format_changed", []
        return "derived", [(topic_of(location, self.output), out)]

    def notes(self, outputs):
        if self.calculate is not machine_state:
            return []
        off = [p["timestamp_ms"] for _, p in outputs if p["value"] != scheduled_state(p["timestamp_ms"])]
        edge = sum(1 for ts in off if ts % 60_000 < 1_500)
        return [f"{len(off)} of {len(outputs)} states differ from the 10-minute cycle, "
                f"{edge} of them in the first 1.5 s of a minute"]


# The bridges of config.yaml, with the same settings.
BRIDGES = [
    Join("join-temperature-with-order", events="_raw.temperature",
         with_={"order_number": "_raw.order_number"}, output="_with_order.temperature"),
    Expand("expand-checkweigher-readings", events="_raw.batch", field="readings", output="_expanded.reading"),
    Union("union-hall-temperature", location="acme.cologne.packaging", events="_raw.hall_temperature",
          output="_union.hall_temperature"),
    Reroute("reroute-part-events", from_="acme.cologne.mes", events="_raw.part_event",
            routes=[("line", "equals", 1, "acme.cologne.packaging.line-1"),
                    ("line", "equals", 2, "acme.cologne.packaging.line-2")]),
    SendOnTrigger("send-on-trigger-part-snapshot", trigger="_raw.part_finished", values=["_raw.process"],
                  output="_snapshot.part_finished"),
    Filter("filter-capper-errors", events="_raw.status", field="status", op="equals", want="error",
           output="_errors.status"),
    Map("map-climate-clean", events="_raw.climate", output="_clean.climate", output_format="relational",
        rename={"temp": "temperature_c"}, cast_={"temperature_c": "float", "humidity": "int"}, add={"unit": "C"}),
    Map("map-climate-temperature", events="_raw.climate", output="_climate.temperature",
        output_format="time-series", remove=["humidity"], rename={"temp": "value"}, cast_={"value": "float"}),
    Aggregate("aggregate-mill-avg-1m", events="_raw.spindle_temperature", function="avg", window_ms=60_000,
              output="_agg.spindle_temperature_avg_1m"),
    Aggregate("aggregate-line-avg-1m", events="_raw.spindle_temperature", function="avg", window_ms=60_000,
              output="_agg.spindle_temperature_avg_1m", group_by_level=3),
    Derive("derive-part-count", events="_raw.counter", calculation=increase, output="_derived.part_count"),
    Derive("derive-machine-state", events="_raw.running", calculation=machine_state, output="_derived.state",
           with_={"speed": "_raw.speed", "fault": "_raw.fault"}),
]


# The check.

Record = collections.namedtuple("Record", "offset kts key headers raw")
Expected = collections.namedtuple("Expected", "src kts topic key payload")
Copy = collections.namedtuple("Copy", "offset topic raw payload")


def read_dump(lines, problems):
    records = []
    for line in lines:
        parts = line.rstrip("\n").split("\t", 4)
        if len(parts) == 5 and parts[0].isdigit() and parts[1].lstrip("-").isdigit():
            records.append(Record(int(parts[0]), int(parts[1]), parts[2], parts[3], parts[4]))
        elif line.strip():
            problems.append(f"a line that is no message: {show(line.rstrip())}")
    for a, b in zip(records, records[1:]):
        if b.offset <= a.offset:
            problems.append(f"offset {b.offset} after offset {a.offset}: the dump must be of one partition, in order")
            break
    return records


def read_log(path):
    starts, rebuilds, kinds = [], [], collections.Counter()
    with open(path, errors="replace") as f:
        for line in f:
            m = LOG_START.search(line)
            if m:
                starts.append(int(m.group(1)))
            m = LOG_REBUILT.search(line)
            if m:
                rebuilds.append(f"{m.group(1)} messages in {m.group(2)}")
            m = LOG_KIND.search(line)
            if m:
                kinds[m.group(1)] += 1
    return starts, rebuilds, kinds


def matches(bridge, copy, expected):
    if bridge.exact:
        return copy.raw == expected.payload
    return copy.payload is not None and same(copy.payload, expected.payload)


def check(bridge, expected, written, read, starts, last_kts):
    """Compares what a bridge wrote with what its rules give. Returns its summary line's fields."""
    errors = []  # (offset, text)
    by_key = collections.defaultdict(list)
    for e in expected:
        by_key[e.key].append(e)
    copies = collections.defaultdict(list)
    for r in written:
        payload = parse_json(r.raw)
        key = bridge.key_of(r.key, payload) if isinstance(payload, dict) else None
        if key is None:
            errors.append((r.offset, f"an output that is no JSON object: {show(r.raw)}"))
        else:
            copies[key].append(Copy(r.offset, r.key, r.raw, payload))

    # The start: the last start in the log before the first output, else the
    # message of the first output.
    first = None
    for key, cs in copies.items():
        for c in cs:
            src = next((e.src for e in by_key.get(key, ()) if matches(bridge, c, e)), None)
            if src is not None and (first is None or src < first):
                first = src
    before = [s for s in starts if first is None or s <= first]
    start = before[-1] if before else starts[0] if starts else first
    if start is None:
        start = math.inf
        if expected:
            errors.append((0, "no output at all"))

    repeats = in_flight = 0
    matched = []
    for key in set(by_key) | set(copies):
        due = [e for e in by_key.get(key, ()) if e.src >= start]
        early = [e for e in by_key.get(key, ()) if e.src < start]
        cs = copies.get(key, [])
        used = [False] * len(cs)
        missing = []
        for e in due:
            i = next((i for i, c in enumerate(cs) if not used[i] and matches(bridge, c, e)), None)
            if i is None:
                missing.append(e)
            else:
                used[i] = True
                matched.append((cs[i], e))
        left = []
        for i, c in enumerate(cs):
            if used[i]:
                continue
            if any(used[j] and cs[j].raw == c.raw for j in range(len(cs))):
                repeats += 1
            else:
                left.append(c)
        for e in missing:
            if left:
                c = left.pop(0)
                errors.append((c.offset, f"{show(c.raw)} for the message at offset {e.src}, want {show(e.payload)}"))
            elif e.kts > last_kts - IN_FLIGHT_MS:
                in_flight += 1
            else:
                errors.append((e.src, f"no output for the message at offset {e.src}, want {e.topic} {show(e.payload)}"))
        for c in left:
            src = next((e.src for e in early if matches(bridge, c, e)), None)
            if src is not None:
                errors.append((c.offset, f"an output for the message at offset {src}, before the start {start} "
                                         "(or the log misses an earlier start)"))
            elif due:
                errors.append((c.offset, f"a second output that differs from the first: {show(c.raw)}"))
            else:
                errors.append((c.offset, f"an output that no message gives: {c.topic} {show(c.raw)}"))

    by_topic = collections.defaultdict(list)
    for c, e in matched:
        if c.offset <= e.src:
            errors.append((c.offset, f"an output before the message it comes from, at offset {e.src}"))
        by_topic[c.topic].append((c.offset, e.src, c))
    for topic, items in by_topic.items():
        items.sort(key=lambda item: item[0])
        last_src = last_ts = None
        for offset, src, c in items:
            if last_src is not None and src < last_src:
                errors.append((offset, f"the output for offset {src} comes after the output for offset "
                                       f"{last_src} on {topic}"))
            last_src = src if last_src is None else max(last_src, src)
            if bridge.time_series:
                ts = c.payload.get("timestamp_ms")
                if set(c.payload) != {"timestamp_ms", "value"}:
                    errors.append((offset, f"an output that is not time-series: {show(c.raw)}"))
                elif last_ts is not None and ts <= last_ts:
                    errors.append((offset, f"timestamp_ms {ts} is not newer than {last_ts}, the last one on {topic}"))
                last_ts = ts if last_ts is None else max(last_ts, ts)

    live = [outcome for offset, outcome in read if offset >= start]
    matched.sort(key=lambda m: m[0].offset)
    return {
        "start": start, "in": len(live), "out": len(written), "repeats": repeats, "in_flight": in_flight,
        "errors": sorted(errors), "outcomes": collections.Counter(live),
        "notes": bridge.notes([(c.topic, c.payload) for c, _ in matched]),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("dump", nargs="?", help="the dump of umh.messages; standard input without it")
    parser.add_argument("--logs", metavar="DIR", help="a directory with <bridge>.log, the log of each bridge")
    parser.add_argument("--bridges", action="store_true", help="print the names of the bridges and exit")
    parser.add_argument("-v", "--verbose", action="store_true", help="print outcomes, starts and notes")
    args = parser.parse_args()
    if args.bridges:
        print("\n".join(b.name for b in BRIDGES))
        return 0

    problems = []
    with (open(args.dump) if args.dump else sys.stdin) as f:
        records = read_dump(f, problems)
    if not records:
        print("no messages in the dump", file=sys.stderr)
        return 2

    # Every message the rules give, from offset 0 on.
    expected = {b.name: [] for b in BRIDGES}
    read = {b.name: [] for b in BRIDGES}
    for r in records:
        location, tag = split_topic(r.key)
        if location is None:
            continue
        fields, ts = parse_payload(r.raw)
        for b in BRIDGES:
            if not b.reads(r.key, location, tag):
                continue
            outcome, outs = b.handle(r.key, location, tag, r.raw, fields, ts)
            read[b.name].append((r.offset, outcome))
            for topic, payload in outs:
                key = b.key_of(topic, parse_json(payload) if b.exact else payload)
                expected[b.name].append(Expected(r.offset, r.kts, topic, key, payload))

    # What each bridge wrote: every message on its topics, and any other that names it.
    owner = {}
    for b in BRIDGES:
        for e in expected[b.name]:
            if owner.setdefault(e.topic, b.name) != b.name:
                problems.append(f"{e.topic} is an output of {owner[e.topic]} and of {b.name}")
    written = {b.name: [] for b in BRIDGES}
    header_errors = {b.name: [] for b in BRIDGES}
    for r in records:
        m = BRIDGED_BY.search(r.headers)
        bridged_by = m.group(1) if m else None
        m = BRIDGE_OF.match(bridged_by or "")
        named = m.group(1) if m else None
        if r.key in owner:
            name = owner[r.key]
            written[name].append(r)
            if named != name:
                header_errors[name].append(
                    (r.offset, f"bridged_by is {bridged_by!r}, want protocol-converter_<node>_{name}"))
        elif named in written:
            written[named].append(r)  # check() reports it: no message gives it

    logs = {}
    if args.logs:
        for b in BRIDGES:
            path = os.path.join(args.logs, b.name + ".log")
            if os.path.exists(path):
                logs[b.name] = read_log(path)
            else:
                problems.append(f"no log {path}")

    last_kts = max(r.kts for r in records)
    first_ts, last_ts = (datetime.datetime.fromtimestamp(t / 1000, datetime.timezone.utc).strftime("%Y-%m-%d %H:%M:%S")
                         for t in (min(r.kts for r in records), last_kts))
    print(f"umh.messages: {len(records)} messages at offsets {records[0].offset} to {records[-1].offset}, "
          f"{first_ts} to {last_ts} UTC")
    print(f"{'operator':16} {'bridge':30} {'start':>7} {'in':>7} {'out':>7} {'repeats':>7} "
          f"{'in flight':>9} {'errors':>6}")
    results, total = {}, len(problems)
    for b in BRIDGES:
        starts = logs.get(b.name, ([], [], None))[0]
        res = check(b, expected[b.name], written[b.name], read[b.name], starts, last_kts)
        res["errors"] = sorted(res["errors"] + header_errors[b.name])
        results[b.name] = res
        total += len(res["errors"])
        start = "-" if res["start"] == math.inf else res["start"]
        print(f"{b.kind:16} {b.name:30} {start:>7} {res['in']:>7} {res['out']:>7} {res['repeats']:>7} "
              f"{res['in_flight']:>9} {len(res['errors']):>6}")

    for problem in problems:
        print("dump: " + problem)
    for b in BRIDGES:
        res = results[b.name]
        if res["errors"]:
            print(f"{b.name}: {len(res['errors'])} errors, the first:")
            for offset, text in res["errors"][:SHOW_ERRORS]:
                print(f"  {text}")
        if args.verbose:
            print(f"{b.name}:")
            print("  outcomes from the start: " + ", ".join(f"{k} {v}" for k, v in sorted(res["outcomes"].items())))
            if b.name in logs:
                starts, rebuilds, kinds = logs[b.name]
                line = f"  log: started from offsets {starts}"
                if rebuilds:
                    line += ", rebuilt from " + ", ".join(rebuilds)
                if kinds:
                    line += ", warnings " + ", ".join(f"{k} {v}" for k, v in sorted(kinds.items()))
                print(line)
            for note in res["notes"]:
                print("  " + note)
    print(f"errors: {total}")
    return 1 if total else 0


if __name__ == "__main__":
    sys.exit(main())
