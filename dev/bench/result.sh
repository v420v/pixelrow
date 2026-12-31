#!/bin/sh
# Measures a database client that shows the result of a query: the memory it holds, and the processor time it uses while the result is scrolled.
# Open the app, run the query in it, leave its window in front, and pass the id of its process:
#
#   dev/bench/result.sh "$(pgrep -x TablePlus)"
#
# It moves the pointer onto the window and scrolls it, so leave the mouse alone while it runs.
# RUNS is how many times the result is scrolled, and SECONDS_EACH_WAY how long each scroll goes down, and then up.
set -eu

runs=${RUNS:-3}
each=${SECONDS_EACH_WAY:-10}
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
swiftc -O -o "$work/scroll" "$here/scroll.swift"
. "$here/measure.sh"

pid=$1
mem=$(memory "$pid")
: >"$work/cpu"
run=0
while [ "$run" -lt "$runs" ]; do
	before=$(cpu "$pid")
	"$work/scroll" "$pid" "$each"
	echo "$before $(cpu "$pid")" | awk '{ printf "%.2f\n", $2 - $1 }' >>"$work/cpu"
	run=$((run + 1))
done
printf '%s\t%s\n' result_memory_mb scroll_cpu_s
printf '%s\t%s\n' "$mem" "$(median <"$work/cpu")"
