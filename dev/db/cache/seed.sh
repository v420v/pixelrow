#!/bin/sh
# Puts the Redis server back to seed.lua: every key of every database goes first, whoever set it.
set -eu

redis-cli -h cache FLUSHALL > /dev/null
redis-cli -h cache --eval /seed/seed.lua > /dev/null
