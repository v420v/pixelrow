---
title: Connections
description: The sidebar, the tree of a connection, and the settings a connection can have in the config file.
---

A connection is one `[connections.<name>]` table in the [config file](../config-file/).
The sidebar lists the connections in the current space, in file order.

## The buttons above the sidebar

| Button | What it does |
| --- | --- |
| **Close Tabs** (the broom) | Closes the tabs of the current space |
| **Open Config File** | Opens the config file in your system's default editor |
| **Reload** | Reads the config file again |

The app reads the file when it starts, and again only when you click **Reload**.
If the file has an error, the sidebar shows what is wrong, with the line number for a syntax error. Connections that were already loaded stay as they were.

## The tree of a connection

Click a connection to connect. PixelRow connects only to the connections you open. It never connects on its own.

Under a connection are its schemas, and under a schema its tables and views.
The dot at the end of a connection's row shows its state: not connected, connecting, connected, or failed to connect.

Right-click an item in the tree for more:

| Right-click | Menu items |
| --- | --- |
| A connection | **New Query**, **Run SQL File…**, **Refresh**, **Disconnect** |
| A schema | **ER Diagram**, **Dump Schema…**, and, for MySQL and MariaDB, **Run SQL File…** |
| A table | **Open**, **Dump Table…** |

An item the database does not support, such as a dump for Redis, is shown but disabled.

**Refresh** reloads the connection's schemas and tables, for when something else has changed them.

## Search

The field at the top of the sidebar searches connections, databases, and tables. It matches any part of a name and ignores case.
Tables are searched only in open connections, since the app does not connect to the others just to search.

## Tell connections apart

A `color` marks the connection wherever it appears: in the sidebar and on its tabs.

```toml
[connections.production]
host = "db.internal"
database = "app"
color = "#dc2626"
readonly = true
```

A red production database and a green local one are hard to confuse.
`readonly = true` goes further and keeps the app from writing: see [Read-only connections](../read-only/).

## Driver options

Any other connection parameter the database accepts goes in `options`, under the database's own name for it.

```toml
[connections.production.options]
sslmode = "verify-full"
sslrootcert = "~/certs/ca.pem"
```

| Kind | What `options` accepts |
| --- | --- |
| PostgreSQL, CockroachDB | Connection parameters (`sslmode`, `sslrootcert`, `connect_timeout`, …) and session settings (`search_path`, `statement_timeout`, …) |
| MySQL, MariaDB | The parameters of their Go driver (`tls`, `charset`, `timeout`, …), as well as `ssl-ca`, `ssl-cert`, and `ssl-key` for certificate files |
| SQLite | Its PRAGMAs (`foreign_keys`, `busy_timeout`, …) |
| Redis | `tls`: `"true"`, or `"skip-verify"` to encrypt without checking the certificate |

A value that starts with `~/` is relative to your home folder.
An option cannot set the host, the port, the user, the password, or the database. Set those on the connection itself.
