---
title: Config file
description: Every key in config.toml, the file PixelRow reads its connections from.
---

PixelRow reads connections from this TOML file, and from `connections.toml`, which holds the ones made in the app (see [Connections](../connections/)).
The `[connections]` tables here still work, but the app cannot edit them. A name that is in both files is an error.

## Location

`~/.config/pixelrow/config.toml`, or `$XDG_CONFIG_HOME/pixelrow/config.toml` when that variable is set.

The app creates the file on first launch, with commented-out examples.
**Open Config File** above the sidebar opens it, and **Reload** reads it again after a change.

## Permissions

A file that holds no password or passphrase can have any permissions, so it can be kept in your dotfiles.
A file that holds one is read only if you alone can read and write it:

```sh
chmod 600 ~/.config/pixelrow/config.toml
```

With any other permissions, the app refuses to load such a file and tells you which command to run.

## Errors

The file is validated as a whole, and a file with an error is never partly applied.
The sidebar shows what is wrong: the line number of a syntax error, an unknown key, or an invalid value.
A misspelled key is an error, and is not silently ignored.

## `language`

The language of the app: `"en"` or `"ja"`. Without it, the app follows your system language.
It must go at the top of the file, above the first table.

```toml
language = "ja"
```

## `theme`

The colors of the app: `"light"`, `"dark"`, or `"system"`. Defaults to `"system"`, which follows your system's appearance.
Like `language`, it must go above the first table.

```toml
theme = "dark"
```

## `restore_tabs`

Whether the app opens the [tabs of the last launch](../queries/#tabs-on-the-next-launch) again. Defaults to `true`.
With `false`, the app saves no tabs, and removes `tabs.json` when it next quits or launches, whichever comes first.
It keeps your [saved queries](../queries/#save-a-query) and their file, `queries.json`.
Like `language`, it must go above the first table.

```toml
restore_tabs = false
```

## `notify_after`

How many seconds a query, a dump, or a SQL file must run before PixelRow [notifies you](../queries/#notifications) that it ended. Defaults to `10`.
With `0`, PixelRow shows no notifications. A negative number is an error.
Like `language`, it must go above the first table.

```toml
notify_after = 30
```

## `[connections.<name>]`

One table per connection. Quote names that contain spaces: `[connections."My DB"]`.
The sidebar lists the connections in file order, those that name a `group` after the others.

| Key | Type | Meaning |
| --- | --- | --- |
| `kind` | string | `"postgres"`, `"mysql"`, `"mariadb"`, `"tidb"`, `"cockroach"`, `"sqlite"`, or `"redis"`. Defaults to `"postgres"` |
| `host` | string | The database server |
| `port` | number | Defaults to the standard port for the kind: 5432, 3306, 4000, 26257, or 6379 |
| `user` | string | The user to connect as |
| `password` | string | That user's password. Without one, the connection reads a [password file](../connections/#password-files) |
| `password_file` | string | The file to read the password from when `password` isn't set. Defaults to `~/.pgpass` or `~/.my.cnf`, by kind |
| `database` | string | The database to connect to. For Redis, a database number, such as `"0"` |
| `path` | string | The SQLite database file, used instead of `host` |
| `ssh` | string or table | The SSH server to tunnel through: see [SSH tunnels](../ssh-tunnels/) |
| `space` | string | The space the connection appears in: see [Spaces](../spaces/) |
| `group` | string | The group the sidebar lists the connection under, within its space: see [Group connections](../connections/#group-connections). Defaults to none |
| `color` | string | A color that identifies the connection, as `#rgb` or `#rrggbb` |
| `readonly` | boolean | Keeps the app from writing: see [Read-only connections](../read-only/) |
| `options` | table | Extra parameters for the driver: see [Connections](../connections/#driver-options) |

A connection has either a `host` or a `path`, never both.

A `path` or a `password_file` that starts with `~/` is relative to your home folder. Any other relative path is relative to the folder that contains the config file.

## `[connections.<name>.ssh]`

| Key | Type | Meaning |
| --- | --- | --- |
| `host` | string | The SSH server, as you would pass it to the `ssh` command |
| `user` | string | The user to log in as |
| `port` | number | The port, if it is not the one `ssh` would use by default |
| `key` | string | The path of the private key |
| `passphrase` | string | The passphrase that unlocks the key |
| `password` | string | The password for the server |

## `[spaces.<name>]`

| Key | Type | Meaning |
| --- | --- | --- |
| `color` | string | One color that tints the app while the space is showing |
| `colors` | list of strings | Two or more colors, for a gradient |

A space has either `color` or `colors`, never both.

## `[editor]`

The font and the text size of the editors: the SQL of a query, the filter above the rows of a table, the DDL of a table and the whole value of a cell.

```toml
[editor]
font = "JetBrains Mono"
size = 15
```

| Key | Type | Meaning |
| --- | --- | --- |
| `font` | string | The family of a font installed on your system. Defaults to the system's monospaced font |
| `size` | number | The text size, from `8` to `40`. Defaults to `13` |

A font your system does not have is not an error: the editors stay in the system's monospaced font.
Tabs that are already open change when the file is reloaded.

## `[results]`

How many rows PixelRow reads:

```toml
[results]
max_rows = 5000
page_rows = 500
```

| Key | Type | Meaning |
| --- | --- | --- |
| `max_rows` | integer | Rows of a query's result PixelRow keeps, from `100` to `100000`. Defaults to `1000` |
| `page_rows` | integer | Rows of a table loaded at a time, from `50` to `10000`. Defaults to `100` |

A new value applies after you click **Reload**, to the next query you run and the next rows a table loads. Results that are already showing don't change.
A larger `max_rows` uses more memory for each result.

## `[keys]`

The keys that do the app's actions. Each key of the table is an action, and its value is the keys that do it:

```toml
[keys]
run = "cmd+r"
next_tab = ["cmd+shift+]", "ctrl+tab"]
history = []
```

| Key | What it does | Default |
| --- | --- | --- |
| `new_query` | Opens a query on the selected connection | `"cmd+t"` |
| `reopen_tab` | Reopens the tab closed last | `"cmd+shift+t"` |
| `close_tab` | Closes the tab | `"cmd+w"` |
| `next_tab` | Goes to the next tab | `["cmd+shift+]", "ctrl+tab"]` |
| `previous_tab` | Goes to the previous tab | `["cmd+shift+[", "ctrl+shift+tab"]` |
| `next_space` | Goes to the next space | `"cmd+alt+right"` |
| `previous_space` | Goes to the previous space | `"cmd+alt+left"` |
| `search` | Puts the keyboard in the sidebar's search field | `"cmd+shift+f"` |
| `reload` | Reads the config file again | `"cmd+shift+r"` |
| `run` | Runs the statement of a query, reloads the rows of a table, or applies the value panel's JSON | `"cmd+enter"` |
| `run_all` | Runs every statement of a query | `"cmd+shift+enter"` |
| `commit` | Commits the edits | `"cmd+s"` |
| `history` | Opens or closes **History** | `"cmd+shift+y"` |

These thirteen actions are the only ones the table accepts. The other keys on the [Keyboard shortcuts](../shortcuts/) page are fixed.

A value is one key in quotes, or an array of keys.
An empty array leaves the action without a key.
An action the table doesn't name keeps its default.

A value replaces the default and doesn't add to it: `next_tab = "cmd+]"` takes <kbd>Ctrl</kbd><kbd>Tab</kbd> away from the action.

A new table applies after you click **Reload**, to the tabs that are already open too.
**Reopen Closed Tab** shows the first key of `reopen_tab` in its menu.

### Write a key

Write a key as modifiers and one key, joined with `+`: `cmd+shift+f`.

- The modifiers are `cmd`, `shift`, `alt` and `ctrl`. `cmd` is <kbd>⌘</kbd> on macOS, and <kbd>Ctrl</kbd> on Windows and Linux, so `cmd+tab` and `ctrl+tab` are the same key there. `alt` is <kbd>Option</kbd> on macOS.
- The key is a letter, a digit, `f1` to `f12`, `enter`, `escape`, `backspace`, `tab`, `space`, `delete`, `home`, `end`, `pageup`, `pagedown`, `left`, `right`, `up`, `down`, or one of ``[ ] - = , . / ; ' \ ` ``.
- A key needs `cmd`, `ctrl` or `alt`, so that it isn't a key that types. `f1` to `f12` need no modifier.

You can't write a key of two presses, such as <kbd>⌘</kbd><kbd>K</kbd> <kbd>⌘</kbd><kbd>S</kbd>.

### Keys the table refuses

Each of these is an error, and the sidebar says which action and which key:

- An action the table doesn't have, or a key PixelRow can't read.
- A key without `cmd`, `ctrl` or `alt`, other than `f1` to `f12`.
- One key for two actions. The default of an action the table doesn't name counts. To move a key from one action to another, set both.
- `cmd+c`, `cmd+x`, `cmd+v`, `cmd+a`, `cmd+z` and `cmd+shift+z`, which every text field uses.
- `cmd+k`, which starts the editor's two-key commands.
- On macOS, a key of the menu bar, which never reaches the window: `cmd+q`, `cmd+h`, `cmd+alt+h`, `cmd+m`, `cmd+shift+w`, `cmd+0`, `cmd+=`, `cmd+-`, `ctrl+cmd+f`, `cmd+alt+i` and `cmd+shift+alt+v`.

As with every error in the file, the keys stay what they were until the file reads again.

### Keys in an editor

A key of an action does the action while the keyboard is in an editor too.
The editor's own command on that key no longer runs.
With `history = "cmd+d"`, for example, <kbd>⌘</kbd><kbd>D</kbd> opens **History** and no longer selects the next match of the word at the caret.
Give the action another key and click **Reload**, and the editor has its command back.

## `[tools]`

Paths to the command-line tools the app runs, for when it cannot find them on its own.

```toml
[tools]
pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
pg_restore = "/opt/homebrew/opt/libpq/bin/pg_restore"
psql = "/opt/homebrew/opt/libpq/bin/psql"
mysqldump = "/opt/homebrew/opt/mysql-client/bin/mysqldump"
mysql = "/opt/homebrew/opt/mysql-client/bin/mysql"
mariadb-dump = "/opt/homebrew/opt/mariadb/bin/mariadb-dump"
mariadb = "/opt/homebrew/opt/mariadb/bin/mariadb"
sqlite3 = "/opt/homebrew/opt/sqlite/bin/sqlite3"
ssh = "/usr/bin/ssh"
```

These nine names are the only ones the table accepts.

## A complete example

```toml
language = "en"

[connections.shop]
space = "Storefront"
kind = "postgres"
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "shop"
color = "#2f9461"

[connections.production]
space = "Storefront"
host = "db.internal"
user = "app"
password = "secret"
database = "shop"
color = "#dc2626"
readonly = true

[connections.production.ssh]
host = "bastion.example.com"
user = "me"
key = "~/.ssh/id_ed25519"

[connections.production.options]
sslmode = "verify-full"

[connections.notes]
kind = "sqlite"
path = "~/Documents/notes.db"

[spaces.Storefront]
color = "#2f9461"

[keys]
run = "cmd+r"
next_tab = ["cmd+shift+]", "ctrl+tab"]
history = []
```
