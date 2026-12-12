#!/bin/sh
# Puts the TiDB server back to seed.sql: every database that is not the server's own goes, whoever made it.
set -eu

client() {
    mysql --host=rides --port=4000 --user=root --default-character-set=utf8mb4 "$@"
}

# TiDB writes the names of some of its own databases in upper case.
client --batch --skip-column-names --execute="
    SELECT CONCAT('DROP DATABASE \`', REPLACE(schema_name, '\`', '\`\`'), '\`;')
    FROM information_schema.schemata
    WHERE LOWER(schema_name) NOT IN ('mysql', 'sys', 'information_schema', 'performance_schema', 'metrics_schema')" | client
client < /seed/seed.sql
