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

How PixelRow and three other database clients start, measured on a MacBook with an Apple M1 and 8 GB of memory, on macOS 26.3, on 2026-12-31.

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/benchmarks-dark.svg"><img src="docs/benchmarks.svg" alt="Bars for each app's time to window, CPU time to start and memory when idle. PixelRow has the shortest bar in all three, and DBeaver the longest" width="900"></picture>
</p>

| App | Version | App size | Time to window | CPU time to start | Peak memory | Memory when idle |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| PixelRow | 0.2.0 | 22 MB | 214 ms | 0.18 s | 69 MB | 46 MB |
| DBeaver | 26.3.0 | 204 MB | 3,210 ms | 10.04 s | 455 MB | 347 MB |
| Sequel Ace | 6.1.0 | 25 MB | 1,105 ms | 1.07 s | 96 MB | 94 MB |
| TablePlus | 27.6.2 | 479 MB | 716 ms | 0.84 s | 60 MB | 59 MB |

- **App size** is the size of the app in the Applications folder.
- **Time to window** is the time from starting the app to its main window showing. A splash screen doesn't count.
- **CPU time to start** is the processor time the app used from its start until 10 seconds after the window shows.
- **Peak memory** is the most the app held at once in that time.
- **Memory when idle** is what the app and the processes it started hold 10 seconds after the window shows, with no connection open, counted as Activity Monitor counts it.

Each app was started six times. The first start, which reads the app from the disk, is left out, and the numbers are the medians of the other five. The benchmark opens no connection and runs no query, so it says nothing about how fast an app reads a table.

To measure on your own Mac, quit the apps and run:

```sh
dev/bench/bench.sh build/darwin-arm64/PixelRow.app /Applications/DBeaver.app "/Applications/Sequel Ace.app" /Applications/TablePlus.app
```

## Documentation

TODO

## Contributing

Issues and pull requests are welcome.

The PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQLite, and Redis logos are trademarks of their respective owners and are used solely to identify database types. See [internal/app/logos](internal/app/logos/README.md).

## License

PixelRow is released under the [MIT License](LICENSE).

---

Built with [Claude Code](https://claude.com/claude-code) and Claude Fable.
