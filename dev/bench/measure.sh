# What bench.sh and result.sh both read of the processes of an app. It is sourced, not run.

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

median() { sort -n | awk '{ v[NR] = $1 } END { print v[int((NR + 1) / 2)] }'; }
