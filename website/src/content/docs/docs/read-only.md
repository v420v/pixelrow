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

Reading is unaffected: queries, exports, dumps, and diagrams work as they do on any other connection.

## How it is enforced

| Kind | How |
| --- | --- |
| PostgreSQL, CockroachDB | Every transaction in the session is read-only by default |
| MySQL, MariaDB | The session's transactions are set to read-only |
| SQLite | The file is opened read-only |
| Redis | Commands that write, manage the server, or run a script are not sent, and neither are commands the server does not recognize |

:::note
This guards against accidents, such as an `UPDATE` run in the wrong tab.
If nothing must ever be written, also connect as a database user without write privileges.
:::
