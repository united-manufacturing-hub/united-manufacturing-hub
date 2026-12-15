"""Check every joined message of the join PoC against its inputs in the UNS.

Reads "<offset> <kafka-ts-ms> <key> <json>" lines from stdin:

    docker compose exec -T umh-core /opt/redpanda/bin/rpk topic consume umh.messages \
        -o :end -f '%o %d %k %v\\n' | python3 verify_join.py [location prefix ...]

With location prefixes, such as acme.cologne, it checks only those locations.
JOIN_OUTPUT sets the joined tag to check; the default is _with_order.temperature,
the output of the stand-alone flow.

It applies the join's rules to the inputs, in the order of the topic:

  - Per location, the history of _raw.order_number by timestamp_ms. A value
    that repeats the one valid at its time adds nothing; of two messages with
    the same timestamp_ms, the first counts.
  - A temperature gets the order valid at its timestamp_ms, among the order
    messages that reached the UNS before it. A temperature that is not newer
    than the last one of its location is skipped, like an invalid one.

Checks:
  - Every joined message matches a temperature at the same location and
    timestamp_ms, carries its value, and the order the rules give.
  - After the first joined temperature of a location, every temperature older
    than 2 s was joined.

Reports duplicates (at-least-once after a restart), the joined messages whose
order would differ if every order message had reached the UNS in time, and the
latency from a temperature's timestamp_ms to its joined message in the UNS.
Exits with 1 if a check fails.
"""
import bisect
import collections
import json
import os
import statistics
import sys

EVENTS, ORDERS = "_raw.temperature", "_raw.order_number"
OUTPUT = os.environ.get("JOIN_OUTPUT", "_with_order.temperature")
MIN_TS = 100_000_000_000  # 1973-03-03: anything smaller is 0 or in seconds
IN_FLIGHT_MS = 2_000


class History:
    """The changes of one tag at one location, as the join keeps them."""

    def __init__(self):
        self.ts, self.values = [], []

    def add(self, ts, value):
        i = bisect.bisect_right(self.ts, ts)
        if i > 0 and (self.ts[i - 1] == ts or self.values[i - 1] == value):
            return
        self.ts.insert(i, ts)
        self.values.insert(i, value)
        if i + 1 < len(self.ts) and self.values[i + 1] == value:
            del self.ts[i + 1]
            del self.values[i + 1]

    def at(self, ts):
        i = bisect.bisect_right(self.ts, ts)
        return (None, None) if i == 0 else (self.values[i - 1], self.ts[i - 1])


def split(key):
    """Location path and tag path of a UNS topic."""
    if not key.startswith("umh.v1."):
        return None, None
    rest = key[len("umh.v1."):]
    i = rest.find("._")
    return (None, None) if i <= 0 else (rest[:i], rest[i + 1:])


def timestamp(payload):
    ts = payload.get("timestamp_ms") if isinstance(payload, dict) else None
    return ts if isinstance(ts, int) and not isinstance(ts, bool) and ts >= MIN_TS else None


def lookup_value(payload):
    if set(payload) == {"timestamp_ms", "value"}:
        return payload["value"]
    return {k: v for k, v in payload.items() if k != "timestamp_ms"}


in_log_order = collections.defaultdict(History)
order_messages = collections.defaultdict(list)
events = {}  # (location, ts) -> offset, kafka ts, value, expected order and its timestamp_ms
events_by_location = collections.defaultdict(list)
last_event = {}
joined = collections.defaultdict(list)  # (location, ts) -> [(offset, kafka ts, payload)]
last_kafka_ts = 0
prefixes = tuple(sys.argv[1:])

for line in sys.stdin:
    parts = line.rstrip("\n").split(" ", 3)
    if len(parts) != 4:
        continue
    offset, kafka_ts, key, raw = int(parts[0]), int(parts[1]), parts[2], parts[3]
    last_kafka_ts = max(last_kafka_ts, kafka_ts)
    location, tag = split(key)
    if tag not in (EVENTS, ORDERS, OUTPUT) or (prefixes and not location.startswith(prefixes)):
        continue
    try:
        payload = json.loads(raw)
    except ValueError:
        continue
    ts = timestamp(payload)
    if ts is None:
        continue
    if tag == ORDERS:
        in_log_order[location].add(ts, lookup_value(payload))
        order_messages[location].append((ts, lookup_value(payload)))
    elif tag == EVENTS:
        if location in last_event and ts <= last_event[location]:
            continue  # a repeat or late: the join skips it
        last_event[location] = ts
        events[(location, ts)] = (offset, kafka_ts, payload.get("value"), in_log_order[location].at(ts))
        events_by_location[location].append((offset, kafka_ts, ts))
    else:
        joined[(location, ts)].append((offset, kafka_ts, payload))

errors = []
for (location, ts), copies in joined.items():
    event = events.get((location, ts))
    if event is None:
        errors.append(f"{location} {ts}: joined message without a temperature")
        continue
    event_offset, _, value, (order, order_ts) = event
    for offset, _, payload in copies:
        got = (payload.get("value"), payload.get("order_number"), payload.get("order_number_timestamp_ms"))
        if got != (value, order, order_ts):
            errors.append(f"{location} {ts}: got {got}, want {(value, order, order_ts)}")
        if offset < event_offset:
            errors.append(f"{location} {ts}: joined message before its temperature")

missing = []
for location, located in events_by_location.items():
    first = min((o for o, _, ts in located if (location, ts) in joined), default=None)
    if first is None:
        continue
    for offset, kafka_ts, ts in located:
        if offset > first and (location, ts) not in joined and kafka_ts < last_kafka_ts - IN_FLIGHT_MS:
            missing.append(f"{location} {ts}")
if missing:
    errors.append(f"{len(missing)} temperatures not joined, first: {missing[:5]}")

by_event_time = collections.defaultdict(History)
for location, messages in order_messages.items():
    for ts, value in messages:
        by_event_time[location].add(ts, value)
late = sorted(f"{loc} {ts}" for (loc, ts), copies in joined.items()
              if (loc, ts) in events and by_event_time[loc].at(ts) != (copies[0][2].get("order_number"), copies[0][2].get("order_number_timestamp_ms")))

total = sum(len(c) for c in joined.values())
print(f"joined messages: {total}, temperatures joined: {len(joined)}, duplicates: {total - len(joined)}")
for location in sorted({loc for loc, _ in joined}):
    located = [c[0][2] for (loc, _), c in joined.items() if loc == location]
    orders = sorted({p["order_number"] for p in located if p.get("order_number") is not None})
    unmatched = sum(1 for p in located if p.get("order_number") is None)
    print(f"  {location}: {len(located)} joined, {unmatched} without order, orders {orders[0] if orders else '-'} .. {orders[-1] if orders else '-'} ({len(orders)})")
print(f"order differs from the order by event time (a change reached the UNS after the temperature): {len(late)}"
      + (f", e.g. {late[:3]}" if late else ""))

to_uns = [c[0][1] - ts for (loc, ts), c in joined.items() if (loc, ts) in events]
by_join = [c[0][1] - events[(loc, ts)][1] for (loc, ts), c in joined.items() if (loc, ts) in events]
if to_uns:
    def describe(values):
        values = sorted(values)
        return f"median {statistics.median(values):.0f} ms, p95 {values[int(len(values) * 0.95) - 1 if len(values) > 1 else 0]} ms, max {values[-1]} ms"
    print(f"timestamp_ms to joined message in the UNS: {describe(to_uns)}")
    print(f"temperature in the UNS to joined message in the UNS: {describe(by_join)}")

print("errors: " + str(len(errors)))
for e in errors[:20]:
    print("  " + e)
sys.exit(1 if errors else 0)
