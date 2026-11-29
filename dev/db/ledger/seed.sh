#!/bin/sh
# Puts the CockroachDB server back to seed.sql: every database that is not the server's own goes, whoever made it.
set -eu

client() {
    cockroach sql --insecure --host=ledger "$@"
}

client --format=raw --execute="
    SELECT 'DROP DATABASE ' || quote_ident(database_name) || ' CASCADE;'
    FROM [SHOW DATABASES] WHERE database_name NOT IN ('system', 'defaultdb', 'postgres')" | grep '^DROP ' | client || true
# What was dropped is kept for hours unless told otherwise, and every seeding drops everything.
client --execute="ALTER RANGE default CONFIGURE ZONE USING gc.ttlseconds = 600" > /dev/null
client < /seed/seed.sql
