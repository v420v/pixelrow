---
title: Databases
description: What differs between PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQLite, and Redis in PixelRow.
---

PixelRow works the same way with every kind of database, wherever the database supports a feature.
This page lists the differences.

| Kind | `kind` | Default port | Dump and SQL files | [Activity](../connections/#activity) | [Locks](../connections/#locks) | [Sizes](../tables/#size) |
| --- | --- | --- | --- | --- | --- | --- |
| PostgreSQL | `"postgres"` | 5432 | `pg_dump`, `psql`, `pg_restore` | yes | yes | yes |
| MySQL | `"mysql"` | 3306 | `mysqldump`, `mysql` | yes | yes | yes |
| MariaDB | `"mariadb"` | 3306 | `mariadb-dump`, `mariadb` | yes | yes, without metadata locks | yes |
| TiDB | `"tidb"` | 4000 | `mysqldump`, `mysql` | not available | not available | yes, without index sizes |
| CockroachDB | `"cockroach"` | 26257 | `pg_dump`, `psql` | not available | not available | not available |
| SQLite | `"sqlite"` | none | `sqlite3` | not available | not available | not available |
| Redis | `"redis"` | 6379 | not available | not available | not available | not available |

## PostgreSQL

```toml
[connections.shop]
kind = "postgres"
host = "127.0.0.1"
user = "postgres"
password = "postgres"
database = "shop"
```

- The tree lists the schemas of the database, with their tables, views, and materialized views.
- The tree lists the server's other databases in the folder [**Other Databases**](../connections/#other-databases). Each opens on a session of its own.
- A SQL file can run in one transaction, which is undone as a whole if the file fails.
- `options` takes connection parameters such as `sslmode`, and session settings such as `search_path` and `statement_timeout`.
- [**Activity**](../connections/#activity) lists the sessions from `pg_stat_activity`, and stops them with `pg_cancel_backend` and `pg_terminate_backend`.
- [**Locks**](../connections/#locks) lists the lock waits from `pg_locks`, `pg_blocking_pids`, and `pg_stat_activity`.
- [**Size**](../tables/#size) shows `pg_table_size` as **Data**, which includes the TOAST table, and `pg_indexes_size` as **Indexes**. **Rows** is `reltuples` from `pg_class`.
- A partitioned table shows the sums over its partitions, and each of its indexes shows the sum over that index's partitions.

## MySQL and MariaDB

```toml
[connections.blog]
kind = "mysql"          # or "mariadb"
host = "127.0.0.1"
user = "root"
password = "mysql"
database = "blog"
```

- The schemas in the tree are the server's databases, so you can run a SQL file on one of them from its menu.
- MariaDB has its own kind because it needs its own dump tool: `mysqldump` asks a MariaDB server for tables that the server does not have.
- A dump can include triggers, as well as stored procedures, functions, and events.
- [**Activity**](../connections/#activity) lists the sessions from `information_schema.PROCESSLIST`, and stops them with `KILL QUERY` and `KILL CONNECTION`.
- [**Locks**](../connections/#locks) lists the waits for an InnoDB lock from `sys.innodb_lock_waits`. MySQL also lists the waits for a metadata lock, from `sys.schema_table_lock_waits`. MariaDB doesn't.
- [**Size**](../tables/#size) shows `table_rows`, `data_length`, and `index_length` from `information_schema.tables`. MySQL reads them with `information_schema_stats_expiry` set to `0` for the session, so they aren't a day old.
- The size of an index comes from `mysql.innodb_index_stats`. If your user can't read that table, each index shows `—`. The primary key always shows `—`, because its pages are the table's data.
- `options` takes `tls`, `charset`, `timeout`, and the other parameters of the Go driver, as well as `ssl-ca`, `ssl-cert`, and `ssl-key` for certificate files.

## TiDB

```toml
[connections.rides]
kind = "tidb"
host = "127.0.0.1"
user = "root"
database = "rides"
```

- The app talks to TiDB the way it talks to MySQL, and dumps and loads it with MySQL's tools. It is tested with TiDB 8.5.
- The schemas in the tree are the cluster's databases, so you can run a SQL file on one of them from its menu.
- A sequence is listed under [**Sequences**](../connections/#sequences), not among the tables, since it has no rows to read.
- `options` takes what a MySQL connection takes, such as `tls` for a cluster that only accepts encrypted connections.
- A connection to TiDB cannot be [read-only](../read-only/#redis-and-tidb).
- A dump reads every table as it was when the dump started, from a snapshot: see [Exports, dumps, and SQL files](../files/#tidb).
- A TiDB cluster needs the kind `tidb`. With `kind = "mysql"`, a dump fails.
- A connection to TiDB has no [**Activity**](../connections/#activity) and no [**Locks**](../connections/#locks).
- [**Size**](../tables/#size) shows the table's figures. TiDB doesn't report the size of an index, so each index shows `—`.

## CockroachDB

```toml
[connections.ledger]
kind = "cockroach"
host = "127.0.0.1"
user = "root"
database = "ledger"

[connections.ledger.options]
sslmode = "disable"     # for a server without TLS
```

- The app talks to CockroachDB the way it talks to PostgreSQL, and dumps and loads it with PostgreSQL's tools.
- A dump cannot drop each object before creating it, and a SQL file cannot run in one transaction.
- The tree lists the server's other databases in the folder [**Other Databases**](../connections/#other-databases), without `system`.
- A connection to CockroachDB has no [**Activity**](../connections/#activity) and no [**Locks**](../connections/#locks).
- **Structure** shows no [**Size**](../tables/#size).

## SQLite

```toml
[connections.notes]
kind = "sqlite"
path = "~/Documents/notes.db"
```

- A database is a file, set with `path` instead of `host`.
- A relative path is relative to the folder that contains the config file.
- `options` takes PRAGMAs, such as `foreign_keys` and `busy_timeout`.
- A SQLite database cannot use an SSH tunnel.
- **Structure** shows no [**Size**](../tables/#size).

## Redis

```toml
[connections.cache]
kind = "redis"
host = "127.0.0.1"
password = "secret"
database = "0"
```

Redis has neither tables nor SQL, so the app maps it onto the same tree and tabs as the other databases.

- **A schema** in the tree is one of the server's numbered databases: `db0`, `db1`, and so on.
- **A table** is a group of keys that share the same prefix up to the first colon: `user:*` holds `user:1` and `user:2:name`. The table `*` holds every key.
- **The rows** of a table are its keys, each shown with its `type`, its `ttl` in seconds, its `length`, and the beginning of its `value`.

A query is a list of commands as you would type them in `redis-cli`, one per line:

```
GET session:42
HGETALL user:1
```

`SHOW KEYS` is PixelRow's own command, and lists keys the way a table does:

```
SHOW KEYS user:* IN 0
```

Some things work differently:

- Keys are changed with commands such as `SET` and `HSET`, not by editing cells.
- A table of keys has no filter field, and clicking a header sorts only the keys already loaded.
- Keys are scanned a page at a time, never all at once, since that would block the server. The scan stops at 1,000 keys, or at the number you set as [`max_rows`](../config-file/#results), and the app tells you that it stopped.
- A diagram of a Redis database is empty, and dumps and SQL files are not available.
- A password alone is enough if the server has no users set up.
- A connection to Redis cannot be [read-only](../read-only/#redis-and-tidb).
- **Structure** shows no [**Size**](../tables/#size).
- `options` accepts only `tls`.
