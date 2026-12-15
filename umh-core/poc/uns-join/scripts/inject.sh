#!/bin/sh
# Writes one message to the UNS of the running PoC, to test the join's rules:
#
#   late-order     an order change of filler-1, ORD-LATE, from 10 s ago. The
#                  temperatures of the last 10 s already got the order before
#                  it; the join logs that and counts it as changed_late.
#   late-event     a temperature of filler-1 from 5 s ago. The join skips it
#                  as late: it is older than the last temperature.
#   invalid-event  a temperature of filler-1 with timestamp_ms in seconds.
#                  The join skips it as invalid.
#
# Run it from the PoC directory, e.g. scripts/inject.sh late-order
set -eu

location=umh.v1.acme.cologne.packaging.filler-1
now=$(($(date +%s) * 1000))

produce() {
	printf '%s %s\n' "$1" "$2" |
		docker compose exec -T umh-core /opt/redpanda/bin/rpk topic produce umh.messages -f '%k %v\n'
}

case "${1:-}" in
late-order) produce "$location._raw.order_number" "{\"timestamp_ms\":$((now - 10000)),\"value\":\"ORD-LATE\"}" ;;
late-event) produce "$location._raw.temperature" "{\"timestamp_ms\":$((now - 5000)),\"value\":99.9}" ;;
invalid-event) produce "$location._raw.temperature" "{\"timestamp_ms\":$((now / 1000)),\"value\":99.9}" ;;
*)
	echo "usage: $0 late-order | late-event | invalid-event" >&2
	exit 2
	;;
esac
