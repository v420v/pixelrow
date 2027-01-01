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

Not mapped yet: editing rows, the connection dialog, importing from other clients, dumps and SQL files, SSH tunnels, Redis keys, read-only connections, spaces and their colors.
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
| `rides` | Connections | TiDB | |
| `ledger` | Connections | CockroachDB | |
| `notes` | Connections | SQLite | |
