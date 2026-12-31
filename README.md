<p align="center">
  <img src="resources/icon.png" alt="" width="96" height="96">
</p>

<h1 align="center">PixelRow</h1>

<p align="center">
  A desktop database client that groups your connections and tabs by project, inspired by Arc Browser's Spaces.
</p>

<p align="center">
  <b>English</b> | <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://github.com/v420v/pixelrow/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/v420v/pixelrow/ci.yml?branch=main&style=flat&label=CI" alt="CI" height="28"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/v420v/pixelrow?style=flat&color=4a6fe3" alt="License: MIT" height="28"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/v420v/pixelrow?style=flat&color=4a6fe3" alt="Go version" height="28"></a>
  <a href="https://awesomemygo.dev/apps/pixelrow"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo" height="28"></a>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/postgres-dark.svg"><img src="docs/logos/postgres.svg" alt="PostgreSQL" title="PostgreSQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mysql-dark.svg"><img src="docs/logos/mysql.svg" alt="MySQL" title="MySQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mariadb-dark.svg"><img src="docs/logos/mariadb.svg" alt="MariaDB" title="MariaDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/tidb-dark.svg"><img src="docs/logos/tidb.svg" alt="TiDB" title="TiDB" width="28" height="28"></picture>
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

## What is PixelRow

PixelRow is a database client I built for my own use. I work on several projects at once, and I wanted a better way to keep each project's connections and tabs organized.

Each project gets its own space, which holds its connections and tabs. Swipe the sidebar to switch between spaces.

### Key features

- **Spaces**: Keep each project's connections and tabs together. When you swipe the sidebar to another project, its connections and tabs come with it.
- **Read-only**: A connection with `readonly = true` rejects writes, so you can't change its data by accident.
- **Supported databases**: PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQLite, and Redis.

<p align="center">
  <img src="docs/spaces.png" alt="The sidebar slides from the space Storefront to the space Support and back, and the tabs and the colors change with it" width="900">
</p>

## Getting started

Requires [Go](https://go.dev/dl/) 1.27 or later.

```sh
git clone https://github.com/v420v/pixelrow.git
cd pixelrow
go tool mygo dev      # run with automatic reloading
go tool mygo build    # build the app into build/
```

To add a connection, click **+** above the sidebar. PixelRow saves these connections in a separate file, and stores their passwords in the keychain on macOS, or in your desktop's keyring on Linux.

You can also add connections to `~/.config/pixelrow/config.toml`. PixelRow creates this file on first launch, with examples. After you edit it, click **Reload**:

```toml
[connections.local]
kind = "postgres"       # or "mysql", "mariadb", "tidb", "cockroach", "sqlite" or "redis"; defaults to postgres
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

> [!WARNING]
> Passwords in this file are stored in plain text. PixelRow creates the file with `0600` permissions, so only you can read and write it. If the file holds a password or passphrase and has any other permissions, PixelRow refuses to load it.

## Benchmarks

Measured on an M1 MacBook (8 GB, macOS 26.3) on 2026-12-31. Lower is better.

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/benchmarks-dark.svg"><img src="docs/benchmarks.svg" alt="Bar charts of time to window, CPU time to start and idle memory for the four apps. PixelRow is lowest in all three" width="900"></picture>
</p>

### Startup

| App | Version | App size | Time to window | CPU time | Peak memory | Idle memory |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| PixelRow | 0.2.0 | 22 MB | 214 ms | 0.18 s | 69 MB | 46 MB |
| DBeaver | 26.3.0 | 204 MB | 3,210 ms | 10.04 s | 455 MB | 347 MB |
| Sequel Ace | 6.1.0 | 25 MB | 1,105 ms | 1.07 s | 96 MB | 94 MB |
| TablePlus | 27.6.2 | 479 MB | 716 ms | 0.84 s | 60 MB | 59 MB |

Median of five starts, with no connection open.

### A query on 200,000 rows

| App | Rows loaded | Memory | CPU time to scroll |
| --- | ---: | ---: | ---: |
| PixelRow | 1,000 | 96 MB | 5.73 s |
| DBeaver | 200 | 469 MB | 8.70 s |
| Sequel Ace | 200,000 | 140 MB | 4.87 s |
| TablePlus | 200,000 | 373 MB | 6.13 s |

Each app ran `SELECT *` on a local MySQL with its default settings, then scrolled the result for 20 seconds. The apps load different numbers of rows, so the memory column doesn't compare the same work.

The scripts are in [dev/bench](dev/bench).

## Documentation

Read the documentation at [pixelrow.app/docs](https://pixelrow.app/docs/).

## Contributing

Issues and pull requests are welcome.

The PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQLite, and Redis logos are trademarks of their respective owners and are used solely to identify database types. See [internal/app/logos](internal/app/logos/README.md).

## License

PixelRow is released under the [MIT License](LICENSE).

---

Built with [Claude Code](https://claude.com/claude-code) and Claude Fable.
