---
title: Exports, dumps, and SQL files
description: Write rows to CSV or JSON, dump a schema or a table, and run a SQL file.
---

Rows can be exported as CSV or JSON, and schemas can be dumped to and loaded from SQL files.
Only one dump, SQL file, or export runs at a time. While it runs, it is shown at the bottom of the sidebar with a button to cancel it.

## Export rows

**Export**, below a result, writes its rows to a file, with **Export as CSV…** or **Export as JSON…**.

- For a table, it writes every row that matches the current filter, in the current order, not just the rows already loaded.
- For a query, it writes the rows the app kept (the first 1,000), and tells you if the query returned more.

In CSV, `NULL` is an empty field, and the first line names the columns.
In JSON, the file is an array with one object per row. Numbers and booleans keep their types, `NULL` becomes `null`, and a JSON column is written as JSON, not as a string.

## Dump a schema or a table

Right-click a schema and choose **Dump Schema…**, or a table and choose **Dump Table…**.

| Option | Meaning |
| --- | --- |
| **Content** | Structure and data, structure only, or data only |
| **Drop each object before creating it** | Lets the dump replace what the target database already has |
| **Tables** | For a schema, which tables to include |

Some options are specific to one kind of database: triggers and stored procedures for MySQL and MariaDB, owners and privileges for PostgreSQL.

The dump is written by the database's own tool, so the file is the same as the one that tool would write if you ran it in a terminal.

## Run a SQL file

Right-click a connection and choose **Run SQL File…**. For MySQL and MariaDB, where a schema is a database, a schema's menu has it too.

The dialog shows the file and the database it will run on, and has up to two options:

| Option | Meaning |
| --- | --- |
| **Keep going after a statement fails** | Runs the rest of the file instead of stopping at the first error |
| **Run in one transaction, undone as a whole if it fails** | PostgreSQL only |

A file whose name ends in `.gz` is decompressed on the fly. Files are streamed, so a large file does not use extra memory.

:::caution
The statements in the file change the database. Canceling stops the run, but statements that have already run are not undone, unless the file runs in one transaction.
:::

SQL files cannot be run on a [read-only connection](../read-only/).

## Required tools

Dumps and SQL files use the databases' own command-line tools, which must be installed.

| Kind | To dump | To run a SQL file |
| --- | --- | --- |
| PostgreSQL | `pg_dump` | `psql` |
| CockroachDB | `pg_dump` | `psql` |
| MySQL | `mysqldump` | `mysql` |
| MariaDB | `mariadb-dump` | `mariadb` |
| SQLite | `sqlite3` | `sqlite3` |
| Redis | not available | not available |

A MySQL connection needs MySQL's own `mysqldump`, not the one MariaDB installs under that name.
Its dumps hold no GTIDs, so that a server such as Amazon RDS, which refuses the lock that reading them takes, can be dumped.
mysqldump 8.0.32 takes that lock all the same, so use 8.0.33 or later to dump such a server.

The app looks for them in its own `PATH`, and then in the places where Homebrew, Postgres.app, the MySQL installer, and Nix install them, because a desktop app does not inherit your shell's `PATH`.
If a tool is not found, the dialog asks for its path. To make a path permanent, set it under `[tools]` in the [config file](../config-file/#tools):

```toml
[tools]
pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
psql = "/opt/homebrew/opt/libpq/bin/psql"
```
