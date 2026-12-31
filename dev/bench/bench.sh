#!/bin/sh
# Measures database clients as they start: the size of the app, how long its window takes to show, the processor time that costs, and what the app holds and uses once idle.
# It starts each app several times and ends what it started, so close the apps before running it.
#
#   dev/bench/bench.sh build/darwin-arm64/PixelRow.app /Applications/DBeaver.app
#
# An argument of NAME=value after an app is set in its environment, as PixelRow's XDG_CONFIG_HOME to start it without the user's own files.
# RUNS is how many times each app is started, IDLE how many seconds it is left alone before it is read, and WATCH how many seconds more its use of the processor is watched.
set -eu

runs=${RUNS:-5}
idle=${IDLE:-10}
watch=${WATCH:-10}
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
swiftc -O -o "$work/launch" "$here/launch.swift"

# The processes of an app, itself and all it started.
family() {
	echo "$1"
	for child in $(pgrep -P "$1" || true); do family "$child"; done
}

# The memory of processes in megabytes, as Activity Monitor counts it.
memory() {
	# shellcheck disable=SC2046
	footprint $(family "$1" | sed 's/^/-p /') 2>/dev/null | awk '
		# For several processes footprint also prints their sum, on a line of its own, which would count each twice.
		/Footprint:/ && !/Summary/ {
			for (i = 1; i <= NF; i++) if ($i == "Footprint:") { n = $(i + 1); unit = $(i + 2) }
			if (unit == "KB") n /= 1024; else if (unit == "GB") n *= 1024; else if (unit == "B") n /= 1048576
			sum += n
		}
		END { printf "%.0f", sum }'
}

# The most memory the processes held at once, in megabytes.
# Each had its peak at a moment of its own, so for several this is above what they ever held together.
peak() {
	for p in $(family "$1"); do footprint -p "$p" 2>/dev/null; done | awk '
		/phys_footprint_peak:/ {
			n = $2
			if ($3 == "KB") n /= 1024; else if ($3 == "GB") n *= 1024; else if ($3 == "B") n /= 1048576
			sum += n
		}
		END { printf "%.0f", sum }'
}

# The seconds of processor the processes have used since they started.
cpu() {
	for p in $(family "$1"); do ps -o time= -p "$p" 2>/dev/null || true; done | awk '
		{
			sub(/-/, ":")
			n = split($1, part, ":")
			for (i = 1; i <= n; i++) unit[n - i] = part[i]
			sum += unit[0] + unit[1] * 60 + unit[2] * 3600 + unit[3] * 86400
			split("", unit)
		}
		END { printf "%.2f", sum }'
}

threads() {
	for p in $(family "$1"); do ps -M -p "$p" 2>/dev/null | tail -n +2; done | wc -l | tr -d ' '
}

median() { sort -n | awk '{ v[NR] = $1 } END { print v[int((NR + 1) / 2)] }'; }

printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' app version size_mb first_window_ms main_window_ms start_cpu_s idle_cpu_percent idle_memory_mb peak_memory_mb threads
while [ $# -gt 0 ]; do
	app=$1
	shift
	env=
	while [ $# -gt 0 ] && [ "${1#*=}" != "$1" ] && [ ! -e "$1" ]; do
		env="$env $1"
		shift
	done
	name=$(basename "$app" .app)
	exe="$app/Contents/MacOS/$(defaults read "$(cd "$app" && pwd)/Contents/Info" CFBundleExecutable)"
	version=$(defaults read "$(cd "$app" && pwd)/Contents/Info" CFBundleShortVersionString)
	size=$(du -sk "$app" | awk '{ printf "%.0f", $1 / 1024 }')
	if pgrep -f "$exe" >/dev/null; then
		echo "$name is running: quit it and run this again" >&2
		exit 1
	fi
	: >"$work/first" >"$work/main" >"$work/mem" >"$work/peak" >"$work/start" >"$work/idle" >"$work/threads"
	run=0
	# One more start than is counted: the first reads the app from the disk, which the rest find in memory.
	while [ "$run" -le "$runs" ]; do
		# shellcheck disable=SC2086
		out=$("$work/launch" "$exe" $env)
		pid=${out%% *}
		rest=${out#* }
		if [ "${rest#* }" -lt 0 ]; then
			for p in $(family "$pid"); do kill "$p" 2>/dev/null || true; done
			echo "$name showed no main window: start it by hand once, and run this again" >&2
			exit 1
		fi
		sleep "$idle"
		mem=$(memory "$pid")
		most=$(peak "$pid")
		count=$(threads "$pid")
		started=$(cpu "$pid")
		sleep "$watch"
		used=$(echo "$started $(cpu "$pid") $watch" | awk '{ printf "%.1f", ($2 - $1) / $3 * 100 }')
		for p in $(family "$pid"); do kill "$p" 2>/dev/null || true; done
		waited=0
		while kill -0 "$pid" 2>/dev/null; do
			# An app that asks before it quits would otherwise hold the next start forever.
			if [ "$waited" -ge 50 ]; then
				echo "$name did not quit: quit it by hand, and run this again" >&2
				exit 1
			fi
			waited=$((waited + 1))
			sleep 0.2
		done
		if [ "$run" -gt 0 ]; then
			echo "${rest%% *}" >>"$work/first"
			echo "${rest#* }" >>"$work/main"
			echo "$mem" >>"$work/mem"
			echo "$most" >>"$work/peak"
			echo "$started" >>"$work/start"
			echo "$used" >>"$work/idle"
			echo "$count" >>"$work/threads"
		fi
		run=$((run + 1))
		sleep 2
	done
	printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$version" "$size" "$(median <"$work/first")" "$(median <"$work/main")" "$(median <"$work/start")" "$(median <"$work/idle")" "$(median <"$work/mem")" "$(median <"$work/peak")" "$(median <"$work/threads")"
done
