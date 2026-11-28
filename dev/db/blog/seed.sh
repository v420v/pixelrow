#!/bin/sh
# Puts the MySQL server back to seed.sql: every database that is not the server's own goes, whoever made it.
set -eu

client() {
    mysql --host=blog --user=root --default-character-set=utf8mb4 "$@"
}

client --batch --skip-column-names --execute="
    SELECT CONCAT('DROP DATABASE \`', REPLACE(schema_name, '\`', '\`\`'), '\`;')
    FROM information_schema.schemata
    WHERE schema_name NOT IN ('mysql', 'sys', 'information_schema', 'performance_schema')" | client
client < /seed/seed.sql
