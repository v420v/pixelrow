# Features

One file per feature a user sees. Each says what it is, how a user gets to it, how to drive it with `dev/verify`, and what goes wrong.
The page of the website that describes the feature is the longer text: `website/src/content/docs/docs`.

| Feature | File | Journey that runs |
| --- | --- | --- |
| Connections and the tree | [connections.md](connections.md) | `journeys/table.steps` |
| Rows of a table | [tables.md](tables.md) | `journeys/table.steps` |
| Queries | [queries.md](queries.md) | `journeys/query.steps` |
| Export and files | [files.md](files.md) | `journeys/export.steps` |
| ER diagrams | [diagrams.md](diagrams.md) | `journeys/diagram.steps` |
| Editing rows | [editing.md](editing.md) | `journeys/editing.steps` |
| Dumps | [dumps.md](dumps.md) | `journeys/dump.steps` |
| Redis keys | [redis.md](redis.md) | `journeys/redis.steps` |
| Find and replace | [find.md](find.md) | `journeys/find.steps` |
| Tabs: closing and reopening | [tabs.md](tabs.md) | none yet |
| Activity: the sessions of a server | [activity.md](activity.md) | `journeys/activity.steps` |
| Locks: the lock waits of a server | [locks.md](locks.md) | `journeys/locks.steps` |
| Keys: changing the keyboard shortcuts | [keys.md](keys.md) | none yet |

Not mapped yet: the connection dialog, importing from other clients, SQL files, SSH tunnels, read-only connections, spaces and their colors, the keys of the config file.
Add the file when a change touches one.

## The data

`dev/pixelrow/config.toml` has these connections, and `dev/db` what they hold.

| Connection | Space | Kind | Where its tables are |
| --- | --- | --- | --- |
| `shop` | Shop | PostgreSQL | schema `public`; `showcase` for every type and awkward names |
| `warehouse` | Shop | PostgreSQL | schemas `dim` and `fact`; the tables of `fact` have foreign keys to `dim`, another schema |
| `cache` | Shop | Redis | databases `db0` and on, with keys and no tables |
| `blog` | Content | MySQL | database `blog`; `showcase` |
| `helpdesk` | Content | MariaDB | |
| `rides` | Connections, in the group Distributed SQL | TiDB | |
| `ledger` | Connections, in the group Distributed SQL | CockroachDB | |
| `notes` | Connections | SQLite | schema `main`, which opens by itself |

Tables for the awkward cases:

| Case | Where |
| --- | --- |
| Every type, with a binary column in the middle | `showcase.data_types` of `shop` (`a_bytea`) and of `blog` |
| A column for each editor of a cell, and values no type holds SQLite to | `data_types` of `notes` |
| Names that need quoting | `showcase."Mixed Case Table"` of `shop`, with the columns `select`, `with space` and `日本語の列` |
| No primary key | `showcase.no_primary_key` of `shop` |
| Many rows | `showcase.many_rows`: 250,000 in `shop`, 200,000 in `blog`. `orders` of `shop` has 5,000, and `customers` 500 |
| A table the server has no estimate of the rows of | `showcase.never_analyzed` of `shop`, made after the seed's `ANALYZE` |
| A generated column | `order_items.line_total` of `shop`, `posts.word_count` of `blog`, `notes.word_count` of `notes` |
| A key of two columns without a default | `order_items` of `shop` |
| A column without a type, holding a blob in its first row | `settings.value` of `notes` |
| A read-only connection, with an option | `warehouse` |
| A second database on a server, with a table named as one of the first | `shop_archive` on the server of `shop`, whose `orders` has 5 rows: see [connections.md](connections.md) |
| Foreign keys to another schema | `fact` of `warehouse` |

A value the seed does not have, as a text with `|`, is added from outside before the run, and is gone at the next `docker compose up -d --wait`.
