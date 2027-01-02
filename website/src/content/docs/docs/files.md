---
title: Exports, dumps, and SQL files
description: Write rows to CSV, JSON, TSV, Markdown or INSERT statements, dump a schema or a table, and run a SQL file or restore a pg_dump archive.
---

Rows can be exported as CSV, JSON, TSV, Markdown or `INSERT` statements, and schemas can be dumped to and loaded from SQL files or `pg_dump` archives.
Dumps, SQL files, and exports run at the same time, on one connection or on several.
The bottom of the sidebar shows a row for each one, in the order you started them: what runs, its progress, and a **Cancel** button that stops that one alone.

When one ends, its row shows the outcome until you click **Dismiss**.
If it failed, the row shows the first line of the error. Hover over the row to read the whole error.
The rows take up to a third of the sidebar's height, and scroll when there are more.

PixelRow doesn't start a dump or an export to a file that a running dump or export is still writing.
Wait for that one to end, or choose another file.

When a dump or a SQL file that ran for at least 10 seconds ends while another app is in front, PixelRow shows a system notification.
Its title is the connection's name, and its text is `Dump finished:` with the file's name, `SQL file finished`, or that it failed, with the first line of the error.
PixelRow shows none for an export, or for a dump or a SQL file you canceled.
To change the number of seconds, or to turn notifications off, set [`notify_after`](../config-file/#notify_after) in the config file.

## Export rows

**Export**, below a result, writes its rows to a file: **Export as CSV…**, **Export as JSON…**, **Export as TSV…**, **Export as Markdown…**, or **Export as INSERT…**.

- For a table, it writes every row that matches the current filter, in the current order, not just the rows already loaded.
- For a query, it writes the rows the app kept (the first 1,000, or the number you set as [`max_rows`](../config-file/#results)), and tells you if the query returned more.

In CSV, `NULL` is an empty field, and the first line names the columns.
In JSON, the file is an array with one object per row. Numbers and booleans keep their types, `NULL` becomes `null`, and a JSON column is written as JSON, not as a string.
In TSV, tabs separate the fields, the first line names the columns, and `NULL` is an empty field.
In Markdown, the file is a table under a line of column names, with `NULL` written as `NULL`.

**Export as INSERT…** writes a `.sql` file with one `INSERT` statement per row.
Numbers and booleans are written as they are, `NULL` as `NULL`, and every other value as quoted text.
It works on the rows of a table, not on a query's result, and is disabled for a table with a binary column.

> **Note:** The statements name every column. If the table has a column the database computes, such as a generated column, the database refuses them. Remove that column from the statements before you run the file.

## Dump a schema or a table

Right-click a schema and choose **Dump Schema…**, or a table and choose **Dump Table…**.

| Option | Meaning |
| --- | --- |
| **Content** | Structure and data, structure only, or data only |
| **Format** | PostgreSQL only: **SQL**, or **Custom (for pg_restore)**. Defaults to **SQL** |
| **Drop each object before creating it** | Lets the dump replace what the target database already has |
| **Tables** | For a schema, which tables to include |

Some options are specific to one kind of database: triggers and stored procedures for MySQL and MariaDB, the snapshot for TiDB, owners and privileges for PostgreSQL.

The dump is written by the database's own tool, so the file is the same as the one that tool would write if you ran it in a terminal.

### Compress a dump

To write a smaller file, check **Compress with gzip**. The save dialog then suggests a name that ends in `.sql.gz`.
If you choose a name without `.gz`, PixelRow adds it.

PixelRow compresses a dump when the file's name ends in `.gz`, so you can also type that ending yourself.
To load the file again, use **Run SQL File…**, which decompresses it.

### Dump in the custom format

For PostgreSQL, **Format** chooses what `pg_dump` writes:

- **SQL** writes a file of SQL statements. This is the default.
- **Custom (for pg_restore)** writes an archive in the custom format of `pg_dump`, which `pg_restore` reads.

The save dialog suggests a name that ends in `.dump` for an archive.
**Content** and **Tables** work as they do for SQL.

The dialog hides three options for the custom format:

- **Compress with gzip**, because `pg_dump` compresses an archive itself.
- **Drop each object before creating it** and **Owners and privileges**, because you choose them when you [restore the archive](#restore-a-pg_dump-archive). The archive always holds the owners and privileges.

CockroachDB has no custom format in PixelRow. PixelRow can't write the directory and tar formats of `pg_dump`.

## Run a SQL file

Right-click a connection and choose **Run SQL File…**. For MySQL, MariaDB, and TiDB, where a schema is a database, a schema's menu has it too.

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

### Restore a pg_dump archive

To restore an archive that `pg_dump` wrote in the custom format, choose it with **Run SQL File…** on a PostgreSQL connection.
PixelRow recognizes an archive by its first five bytes, `PGDMP`, not by its name, and runs `pg_restore` instead of `psql`.
PixelRow first decompresses an archive whose name ends in `.gz`.

`pg_restore` restores the archive into the connection's database. It doesn't create a database.

For an archive, the dialog has four options, all off by default:

| Option | Meaning |
| --- | --- |
| **Keep going after a statement fails** | Restores the rest of the archive instead of stopping at the first error |
| **Run in one transaction, undone as a whole if it fails** | Stops at the first error, even if **Keep going after a statement fails** is checked |
| **Drop each object before creating it** | Lets the archive replace what the database already has |
| **Owners and privileges** | Restores who owns each object and who may use it. When off, everything belongs to the connection's user |

If `pg_restore` fails, PixelRow shows what it said. An archive written by a newer `pg_dump` than your `pg_restore` is refused this way.

These limits apply:

- PixelRow restores an archive only on a PostgreSQL connection. On any other connection, including CockroachDB, it shows an error and runs nothing.
- `pg_restore` reads the archive as a stream, so it restores with one job, not several in parallel.
- You can't choose which objects of an archive to restore.
- PixelRow can't restore the directory and tar formats of `pg_dump`.
- You can't restore an archive on a [read-only connection](../read-only/).

## Required tools

Dumps and SQL files use the databases' own command-line tools, which must be installed.

| Kind | To dump | To run a SQL file |
| --- | --- | --- |
| PostgreSQL | `pg_dump` | `psql`, and `pg_restore` to restore an archive |
| CockroachDB | `pg_dump` | `psql` |
| MySQL | `mysqldump` | `mysql` |
| MariaDB | `mariadb-dump` | `mariadb` |
| TiDB | `mysqldump` | `mysql` |
| SQLite | `sqlite3` | `sqlite3` |
| Redis | not available | not available |

A MySQL connection needs MySQL's own `mysqldump`, not the one MariaDB installs under that name.
Its dumps hold no GTIDs, so that a server such as Amazon RDS, which refuses the lock that reading them takes, can be dumped.
mysqldump 8.0.32 takes that lock all the same, so use 8.0.33 or later to dump such a server.

### Option files

PixelRow starts `mysql`, `mysqldump`, `mariadb`, and `mariadb-dump` with `--no-defaults`, so they read no option file, such as `~/.my.cnf`.
A password in an option file would otherwise replace the connection's saved password, and a key the tool doesn't know would stop it.

PixelRow reads the password of `~/.my.cnf` itself, for a connection saved without one: see [Password files](../connections/#password-files).
To set anything else for a connection, use its [`options`](../connections/#driver-options).

### TiDB

TiDB is dumped with `mysqldump` and loaded with `mysql`.

**Read every table as it was when the dump started** is on by default.
It makes the dump read from a snapshot of the cluster, taken at the second the dump starts, so that the tables in the file match one another even if rows change while it runs.
`mysqldump` usually gets this from a transaction, which TiDB ends too early for it to work.

Turn the option off in these cases, and the tables are then read one after another, as they are at that moment:

- **The server has no TiKV behind it**, such as a single `tidb-server` started for testing. It keeps no snapshots.
- **The dump takes longer than the cluster keeps snapshots.** That time is the cluster's `tidb_gc_life_time`, ten minutes unless it was changed. You can raise it instead.
- **Your `mysqldump` does not have `--init-command`**, which the app uses to ask for the snapshot. A newer `mysqldump` has it.

In each of these cases the dump fails, and no file is written.

What `mysqldump` writes for TiDB has these limits:

- **A sequence is dumped as it was created**, so in the copy it starts again from its first value.
- **A dump with Drop each object before creating it cannot replace a sequence.** It drops tables, not sequences, so loading it over a database that already has the sequence stops there with an error, part of the way through. Drop the sequence first.
- **A view names the database it was dumped from.** Loaded into a database of another name, the view still reads the tables of the original.

When a SQL file runs on TiDB, the app lets it set the values of `AUTO_RANDOM` keys, which TiDB otherwise refuses. A dump writes those values out.

The app looks for them in its own `PATH`, and then in the places where Homebrew, Postgres.app, the MySQL installer, and Nix install them, because a desktop app does not inherit your shell's `PATH`.
If a tool is not found, the dialog asks for its path. To make a path permanent, set it under `[tools]` in the [config file](../config-file/#tools):

```toml
[tools]
pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
pg_restore = "/opt/homebrew/opt/libpq/bin/pg_restore"
psql = "/opt/homebrew/opt/libpq/bin/psql"
```
