<h1 align="center">PixelRow</h1>

<p align="center">
  A lightweight desktop database client written in Go.
</p>

<p align="center">
  <b>English</b> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/postgres-dark.svg"><img src="docs/logos/postgres.svg" alt="PostgreSQL" title="PostgreSQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mysql-dark.svg"><img src="docs/logos/mysql.svg" alt="MySQL" title="MySQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mariadb-dark.svg"><img src="docs/logos/mariadb.svg" alt="MariaDB" title="MariaDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/cockroach-dark.svg"><img src="docs/logos/cockroach.svg" alt="CockroachDB" title="CockroachDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/sqlite-dark.svg"><img src="docs/logos/sqlite.svg" alt="SQLite" title="SQLite" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/redis-dark.svg"><img src="docs/logos/redis.svg" alt="Redis" title="Redis" width="28" height="28"></picture>
</p>

<p align="center">
  <img src="docs/query.png" alt="PixelRow running a query, with the connection tree on the left and the result below the editor" width="900">
</p>

> [!NOTE]
> PixelRow is still small and has a lot of growing to do. It is developed on macOS, there are no prebuilt downloads yet, and things will change.

## Features

- **Connections**: PostgreSQL, MySQL, MariaDB, CockroachDB, SQLite and Redis, several open at once, each in its own tabs, read from a TOML file.
- **Spaces**: keep the connections of each project in a space of their own, with its own tabs and colors, and swipe sideways to go from one to the next.
- **Search**: narrow the tree down by the name of a connection, a database or a table.
- **SQL editor**: syntax highlighting, and completion for tables, columns and aliases.
- **Running queries**: the selection or the statement at the caret with <kbd>Cmd</kbd>+<kbd>Enter</kbd>, everything with <kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>Enter</kbd>, each with a button above the editor too. A query runs once and is read to its end: its first thousand rows are shown, with how many it had. A running query can be cancelled.
- **Several results**: a run of several statements shows the result of each behind a tab of its own.
- **History**: the queries you ran on a connection since the app started, with what came of each, to put back in the editor. It is kept in memory alone, and gone when the app quits.
- **Tables**: data, columns, indexes, foreign keys and DDL. The rows are read a hundred at a time as you scroll, sorted by the columns of the primary key. Write a condition above them, such as `WHERE age > 20`, in a field that colors and completes SQL as the editor does, and press <kbd>Enter</kbd> to read only the rows it holds for; the button above it, or <kbd>Cmd</kbd>+<kbd>Enter</kbd>, reads them again. The button at the end of the field shows the whole query that reads the rows, to copy. Cells and rows can be edited where the table has a primary key.
- **Sorting**: a click on the header of a column sorts the rows by it, and another the other way. The rows of a table are sorted by its database, which is asked for them again in that order; the result of a query is sorted as it was read. Either way `NULL` comes after every value, and first going down.
- **Foreign keys**: in the rows of a table, point at a cell of a foreign key and press the arrow that shows to open the row it refers to.
- **Value panel**: the whole value of a cell beside the rows, for what one line of the grid cuts short. JSON is laid out and highlighted.
- **Copy and export**: copy the cells chosen with <kbd>Cmd</kbd>+<kbd>C</kbd> to paste into a spreadsheet, or as CSV or JSON from their menu. Export writes the rows to a CSV or JSON file: every row of a table, under its condition and in its order, read on a session of its own, and the rows shown of the result of a query.
- **Diagrams**: an entity-relationship diagram of a schema, or of one table and what refers to it.
- **Dump and SQL files**: dump with `pg_dump`, `mysqldump`, `mariadb-dump` or `sqlite3`, and run a SQL file with `psql`, `mysql`, `mariadb` or `sqlite3`.
- **SSH tunnels**: reach a database behind a bastion through your own `ssh`.
- **Color and read-only**: mark a connection with a color, and keep the app from writing to it.
- **Languages**: English and Japanese.

<p align="center">
  <img src="docs/diagram.png" alt="Entity-relationship diagram of a schema" width="900">
</p>

## Getting started

You need [Go](https://go.dev/dl/) 1.27 or later.

```sh
git clone https://github.com/v420v/pixelrow.git
cd pixelrow
go tool mygo dev      # run it, reloading as the code changes
go tool mygo build    # package it as an app into build/
```

On the first start PixelRow creates `~/.config/pixelrow/config.toml` with commented examples. Add a connection and press Reload:

```toml
[connections.local]
kind = "postgres"       # or "mysql", "mariadb", "cockroach", "sqlite" or "redis"; postgres when left out
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

Want something to connect to? The repository has a `compose.yaml` with two PostgreSQL servers, a MySQL server, a MariaDB server, a CockroachDB server, a Redis server and a SQLite file, filled with tables of every sort, and a config file with the connections to them:

```sh
docker compose up -d --wait
chmod 600 dev/pixelrow/config.toml
XDG_CONFIG_HOME="$PWD/dev" go tool mygo dev
```

Every `docker compose up -d` puts the databases back to that data, whatever was done to them in between.

## Configuration

The file is at `$XDG_CONFIG_HOME/pixelrow/config.toml`, or `~/.config/pixelrow/config.toml`. Each `[connections.<name>]` table is one connection.

A SQLite database is a file, so its connection has a `path` in place of a `host`:

```toml
[connections.notes]
kind = "sqlite"
path = "~/Documents/notes.db"   # a path that does not start at / or ~ starts at the config file's folder
```

The file must be there already: PixelRow does not make a database of a path that is misspelled.

> [!WARNING]
> Passwords are stored in this file as plain text. PixelRow creates it readable by you alone (`0600`), and refuses to read it with any other permissions.

### Language

PixelRow follows the language of the system where it speaks it, and shows English elsewhere. To choose one, name it at the top of the file, above the first table:

```toml
language = "ja"   # or "en"
```

What the screens say is translated. The words of the database itself stay as it says them, as do the mistakes the config file is told of and what the programs that dump and run SQL files print, which are in English.

### Spaces

A `space` puts a connection on a page of the sidebar with the others of the same space, to keep each project's connections together:

```toml
[connections.shop]
space = "Acme Shop"
host = "127.0.0.1"

[connections.shop-staging]
space = "Acme Shop"
host = "staging.example.com"
```

- Swipe sideways on the sidebar to go to the next space, or press one of the dots under it. The heading names the space that shows.
- The spaces come in the order the file first names them. Connections without a `space` share a page of their own, which comes first.
- A search looks in the space that shows.
- Each space has its own tabs: the tab bar shows those of the connections of the space in view, and each space comes back to the tab it last showed. A tab opened on a connection of another space goes to that space.
- The tabs and connections of the other spaces stay open, and their queries keep running.
- The broom above the tree closes the tabs of the space that shows. A tab with edits not yet committed stays.

A `[spaces.<name>]` table gives a space a color, or several for a gradient through them:

```toml
[spaces."Acme Shop"]
color = "#2f9461"

[spaces.Blog]
colors = ["#4a6fe3", "#c026d3", "#f97316"]
```

The colors tint the sidebar, the tab bar and the status line under a result while the space shows, in their hue but as light or dark as the theme is, so that text reads on them as well as without, and blend into those of the next space as the sidebar slides there. A space without a table keeps the colors of the theme.

### Redis

Redis has neither tables nor SQL, so PixelRow shows it in the shape of what has:

```toml
[connections.cache]
kind = "redis"
host = "127.0.0.1"
password = "secret"   # with user, where the server has users
database = "0"        # the number of the database to start in
```

- The tree lists the numbered databases that hold a key, `db0` and up, and in each the ways its keys start: `user:*` stands for `user:1`, `user:2:name` and every other key that starts with `user:`. `*` is every key.
- Opening one lists its keys with their type, the seconds they have left, how much they hold and the start of their value. The keys are read with `SCAN`, the first thousand of them: an export writes them all.
- A query is commands as `redis-cli` takes them, one to a line: `HGETALL user:7`. Quote what has spaces. <kbd>Cmd</kbd>+<kbd>Enter</kbd> runs the command on the line of the caret alone, and a `;` at the end of a command is allowed and left out.
- `SHOW KEYS [pattern] [IN database]` is PixelRow's own: it is what opening an item of the tree runs. Written as a query, it reads the first thousand keys too, and the status line says that reading stopped.
- A connection with `readonly = true` asks the server what each command does, and runs only those that read. Scripts are refused, as they can do anything.

Keys are not edited in the grid, and there are no dumps: use the commands. Cluster and Sentinel are not there yet.

### Color and read-only

```toml
[connections.production]
host = "db.example.com"
user = "app"
password = "secret"
database = "app"
color = "#dc2626"       # #rgb or #rrggbb
readonly = true
```

### Options

Anything else the driver takes when it connects goes in an `options` table, under the driver's own names.

```toml
[connections.production.options]
sslmode = "verify-full"
sslrootcert = "~/certs/ca.pem"
connect_timeout = 10
statement_timeout = "30s"
```

- **PostgreSQL** and **CockroachDB**: the [connection parameters](https://www.postgresql.org/docs/current/libpq-connect.html#LIBPQ-PARAMKEYWORDS) that [pgx](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#ParseConfig) knows, such as `sslmode`, `sslrootcert`, `sslcert`, `sslkey`, `connect_timeout` and `target_session_attrs`. Any other name is a setting of the session, such as `search_path` or `statement_timeout`.
- **Redis**: `tls`, as `true`, or `skip-verify` to encrypt without checking the certificate.
- **SQLite**: its [PRAGMAs](https://sqlite.org/pragma.html), such as `busy_timeout` and `journal_mode`. Foreign keys are checked unless `foreign_keys = "off"` says otherwise.
- **MySQL** and **MariaDB**: the [parameters of the Go driver](https://github.com/go-sql-driver/mysql#parameters), such as `tls` (`true`, `skip-verify`, `preferred`), `charset`, `collation` and `timeout`, and `ssl-ca`, `ssl-cert` and `ssl-key` for certificate files. Any other name is a system variable of the session, such as `sql_mode`.

Dumps and SQL files connect with the same options, except that the programs of MySQL and MariaDB only take the ones about TLS, and need `ssl-ca` to check a certificate. `host`, `port`, `user`, `password` and `database` stay on the connection itself, and `readonly` cannot be lifted from here.

### SSH tunnel

`host` is the database as the SSH server sees it.

```toml
[connections.production]
host = "db.internal"
user = "app"
password = "secret"
database = "app"

[connections.production.ssh]
host = "bastion.example.com"
user = "me"
port = 22                     # ssh's own default when left out
key = "~/.ssh/id_ed25519"     # ssh picks a key itself when left out
passphrase = "..."            # when the key has one
password = "..."              # when the server asks for one as well
```

A host that is already set up in `~/.ssh/config` takes one line: `ssh = "bastion"`. The server's host key must be known already, so connect to a new bastion once from a terminal first.

### Tools

PixelRow looks for `pg_dump`, `psql`, `mysqldump`, `mysql`, `mariadb-dump`, `mariadb`, `sqlite3` and `ssh` on your `PATH` and in the usual Homebrew, Postgres.app and Nix places. Tell it where they are when it does not find them:

```toml
[tools]
pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
psql = "/opt/homebrew/opt/libpq/bin/psql"
mysqldump = "/opt/homebrew/opt/mysql-client/bin/mysqldump"
mysql = "/opt/homebrew/opt/mysql-client/bin/mysql"
mariadb-dump = "/opt/homebrew/opt/mariadb/bin/mariadb-dump"
mariadb = "/opt/homebrew/opt/mariadb/bin/mariadb"
sqlite3 = "/opt/homebrew/opt/sqlite/bin/sqlite3"
```

CockroachDB is dumped with `pg_dump` and runs SQL files with `psql`. `pg_dump` must be at least the version of PostgreSQL the server gives as its own, which is 18 for CockroachDB 26, and a server too old to answer `pg_dump` cannot be dumped. To run such a dump, check "Keep going after a statement fails": it creates the schema `public`, which is there already. A hash-sharded index does not come back from it, and a dump cannot drop what it creates.

SQLite is dumped, and runs SQL files, with `sqlite3` 3.37 or later, which macOS comes with. It runs in its safe mode, where a file cannot run a program or open another database, and a file that fails is undone only as far as it opened a transaction itself, as a dump does.

A MariaDB server also answers a connection of kind `mysql`, but is dumped with MariaDB's own programs only as kind `mariadb`: `mysqldump` asks it for tables it does not have.


## Contributing

Issues and pull requests are welcome.

The PostgreSQL, MySQL, MariaDB, CockroachDB, SQLite and Redis logos are trademarks of their owners and are used only to tell connections apart. See [internal/app/logos](internal/app/logos/README.md).

## License

PixelRow is released under the [MIT License](LICENSE).

---

Co-authored by [Claude Code](https://claude.com/claude-code), with Claude Fable doing the work.
