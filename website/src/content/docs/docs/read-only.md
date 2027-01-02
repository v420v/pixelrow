---
title: Read-only connections
description: Mark a connection so that the app does not write to its database.
---

PixelRow does not write to a connection marked `readonly = true`.

```toml
[connections.production]
host = "db.internal"
database = "app"
color = "#dc2626"
readonly = true
```

Each of its tabs shows **Read-only** in the toolbar, and the connection's tooltip in the sidebar says so too.

## What it blocks

- **Queries that write.** The session itself is read-only, so an `INSERT`, `UPDATE`, `DELETE`, or schema change is rejected by the database, in every tab.
- **Edits.** Table rows cannot be edited.
- **SQL files.** **Run SQL File…** is disabled.
- **Other databases.** The server's [other databases](../connections/#other-databases) are read-only too: their sessions reject writes, and **Run SQL File…** is disabled in their menus.
- **Stopping sessions.** The [**Activity**](../connections/#activity) tab lists the server's sessions, but you can't stop one: **Cancel Query** and **Terminate Session** are disabled, and the tab says why. The [**Locks**](../connections/#locks) tab lists the lock waits the same way, and stops no session either.

Reading is unaffected: queries, exports, dumps, and diagrams work as they do on any other connection.

## How it is enforced

| Kind | How |
| --- | --- |
| PostgreSQL, CockroachDB | Every transaction in the session is read-only by default |
| MySQL, MariaDB | The session's transactions are set to read-only |
| SQLite | The file is opened read-only |

:::note
This guards against accidents, such as an `UPDATE` run in the wrong tab.
If nothing must ever be written, also connect as a database user without write privileges.
:::

## Redis and TiDB

A connection to Redis or TiDB cannot be read-only.
Neither has a setting that keeps one connection from writing, so the app could only guess which commands write, and it does not promise what the database does not enforce.

With `readonly = true`, such a connection does not open, and the app tells you why.
To keep the app from writing to one, connect as a database user that may only read.
