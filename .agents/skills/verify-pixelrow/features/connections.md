# Connections and the tree

The sidebar lists the connections of the space in view. Clicking one connects it and opens its tree of schemas and tables.

## Sub-features

- Spaces: the dots at the bottom of the sidebar, **Connections**, **Shop**, **Content**.
- Groups: a row with a folder and the group's name, after the connections of the space that name no group, with its own connections under it. The space **Connections** has the group **Distributed SQL**, of `rides` and `ledger`, after `notes`.
- The form of a connection (**+**, or **Edit…** and **Duplicate…** in the menu of a connection) has the field **Group** beside **Space**.
- The form has the field **Password file** under **Password**, for the kinds that read one: PostgreSQL, CockroachDB, MySQL, MariaDB and TiDB.
- A connection without a password takes it from `~/.pgpass` or `~/.my.cnf` of the run's home folder, or from the file its `password_file` names.
- The menu of a connection: **New Query**, **Run SQL File…**, **Activity** ([activity.md](activity.md)), **Locks** ([locks.md](locks.md)), **Refresh**, **Disconnect**, **Edit…**, **Duplicate…**, **Delete…**.
- Spaces by key: **Cmd+Option+→** and **Cmd+Option+←** move one space, and stop at the first and the last. They work with the sidebar hidden.
- The buttons above the list: **Close Tabs**, **Open Config File**, **Reload**, **New Connection**. **Cmd+Shift+R** does what **Reload** does.
- The search field: a click on it, or **Cmd+Shift+F**, which shows a hidden sidebar first.
- The keys of the spaces and of the history do nothing while the keyboard is in a text field that is not an editor, as the search field or the find bar. A key of the tabs pressed there gives the keyboard to the editor of the tab that comes to the front.
- The menu of a PostgreSQL or CockroachDB materialized view has **Refresh Materialized View** after **Dump Table…**. A table, a view and the other kinds of database do not have the item.
- The folders of a schema after its tables: **Routines**, **Sequences**, **Triggers**. Each shows only in a schema that has some, and is closed until it is clicked.
- The folder **Other Databases** of a PostgreSQL or CockroachDB connection, after its schemas and before **Roles**, closed until it is clicked. A database in it opens on a session of its own, and its menu has **New Query**, **Run SQL File…** and **Refresh**.

## How to get to it (user POV)

1. Click the space the connection is in.
2. Click the connection. Its dot turns green.
3. Click a schema to open it, and a table to see its rows.

## Driving it with dev/verify

```
click Shop
click shop
see shop: Connected
click audit
click public
see customers
```

`see <name>: Connected` is the proof that it connected: the text is the label of the dot.

### Groups

```
click Connections
see Distributed SQL
click Distributed SQL
gone ledger:
shot folded The group is folded, and notes still shows
relaunch
click Connections
gone ledger:
keep groups.json
click Search connections, databases and tables
type led
see ledger: Not connected
```

- `click <group>` folds the group, and the same step again unfolds it. The proof of a fold is `gone <connection>:`, the start of the label of that connection's dot, as the name alone may be a part of another text.
- `relaunch` quits the app and starts it again on the files of the run, which is the next launch: the groups folded before it are folded after it, and no tab comes back, as a run keeps none. `keep groups.json` copies the file the app wrote as it quit, which is not there while no group is folded.
- **Reload** is `click Reload`: a folded group stays folded after it. To change the groups themselves, write a config file beside the script, then `config <path>` and `click Reload`.
- The dev config has one group, in one space. Two spaces with a group of the same name, several groups and their order need a config file of the script's own, with the connections of `dev/pixelrow/config.toml` it uses and a `group` on each.
- A search unfolds a group only while the field holds text: `key cmd+a` then `key backspace` in the field empties it, and the group is folded again.
- The field **Group** suggests the groups of the space that the field **Space** names, once a letter of one is typed: `click Group`, `type D`, then a `shot`, as what a field holds is no text of the window. The suggestions are texts: `see Distributed SQL` finds the row of the sidebar too, so prove them with the picture.
- To prove that a folded group closes no connection, open a connection of the group and a table of it first, fold the group, and `see` the tab still showing its rows. Unfold it: the dot still reads `<name>: Connected`.

### Triggers

A trigger is reached through the folder **Triggers** of its schema, and opens in a query tab that holds its `CREATE TRIGGER` statement:

```
size 1280 1100
click Shop
click shop
see shop: Connected
click audit
click showcase
see Triggers
click Triggers
see announce on serials
click Announce Mixed Case
see Close shop Announce Mixed Case
shot quoted The tab holds CREATE TRIGGER "Announce Mixed Case"
click announce on serials
see Close shop announce
shot serials The tab holds the trigger on showcase.serials
```

| Connection | Schema | Triggers |
| --- | --- | --- |
| `shop` | `audit` | `events_announce`, on the partitioned table `events`: listed once, not for each partition |
| `shop` | `showcase` | `Announce Mixed Case`, whose name needs quoting, and two named `announce`, listed as `announce on empty_table` and `announce on serials` |
| `shop` | `public` | none, though its tables have foreign keys: the schema shows no folder |
| `blog` | `hr` | `salaries_amount` |
| `blog` | `showcase` | `Mixed Case Trigger` |
| `helpdesk` | `helpdesk` | `satisfaction_ratings_solved` |
| `notes` | `main` | `notes_touch` |

### Materialized views

**Refresh Materialized View** fills a view again. The proof is a row the view did not have before: write to a table the view reads, refresh, and reload the tab of the view.

```
click Shop
click shop
see shop: Connected
click audit
click public
rightclick product_sales
items
menu Refresh Materialized View
```

| Connection | Schema | Materialized view | What it reads |
| --- | --- | --- | --- |
| `shop` | `public` | `product_sales` | `products` and `order_items` |
| `warehouse`, read-only | `reports` | `monthly_sales` | |
| `ledger` | `public` | `daily_volume` | the `transfers` whose status is `posted` |

- The refresh of these views ends within a frame or two, so the spinner is rarely in a picture. What stays to `see` is the error of a refresh that failed, under the view.
- On `warehouse` the item is there and disabled: `refused menu Refresh Materialized View`, then `closemenu`.
- For a refresh that fails, make the query of a view fail on the rows it reads now, such as a division by a column that a later `UPDATE` sets to 0.
- `rightclick orders`, then `items`, shows that a table has no such item.

### Other databases

Another database of a server is reached through the folder **Other Databases** of its connection, and a click on the database, which connects to it:

```
size 1280 1100
click Shop
click shop
see shop: Connected
click audit
see Other Databases
gone shop_archive
click Other Databases
see shop_archive
click shop_archive
see delivered_orders
click orders
see 5 rows ·
see /shop_archive
shot archive The rows are the five orders of shop_archive, and the toolbar names it
rightclick shop_archive
menu New Query
type SELECT current_database()
key cmd+enter
see 1 row ·
texts current The one cell of the result is shop_archive
```

| Connection | Other databases | What they hold |
| --- | --- | --- |
| `shop` | `postgres`, `shop_archive` | `shop_archive` has `public` with `customers` (3 rows), `orders` (5 rows, other columns than the `orders` of `shop`, which has 5,000) and the view `delivered_orders`; `postgres` has an empty `public` |
| `warehouse`, read-only | `postgres` | an empty `public` |
| `ledger` | `defaultdb`, `postgres` | nothing of the seed. `system` is not listed |
| `blog`, `helpdesk`, `rides`, `notes`, `cache` | no folder | |

- `click postgres` and `rightclick postgres` go to the row of the connection, which shows its kind as a text, not to the database `postgres`. Take the place of the database with `where Other Databases`, which says where the folder is, and `clickat` or `rightclickat` one row of 28 points below it: `clickat 110 326` on `shop` with `audit` closed.
- The first schema of a database opens by itself, as that of a connection does. With `public` of `shop` closed, `click orders` goes to the `orders` of `shop_archive`, and with both open to the one of `shop`, which is above it. `click public` always goes to the one of `shop`.
- The proof that a tab is on another database is the address of its toolbar, `see /shop_archive`, and rows only that database has: `see 5 rows ·` for `orders`, where `shop` shows `100+ rows ·`. For a query it is `SELECT current_database()`.
- For two tabs of one name, open `public` of `shop` and `click orders` after the steps above: the bar then has two tabs `shop orders`, told apart by their rows and their address.
- Nothing connects to a database before the click on it. The proof is `SELECT datname, count(*) FROM pg_stat_activity WHERE datname IS NOT NULL GROUP BY 1` in a query of `shop` before and after `click Other Databases` and a search for `archive`: no row for `shop_archive` until the database is clicked. The result does not change by itself: `click Run` runs the query again, with its tab in front. **Activity** of `shop` lists the sessions of every database too.
- `rightclick shop_archive` before the database was opened has **Refresh** disabled: `refused menu Refresh`, then `closemenu`.
- The menu of a schema and of a table under a database is that under the connection: `rightclick delivered_orders` and `menu Dump Table…` opens the dialog of `dumps.md`, whose second line ends in `/shop_archive`, and `rightclick public` reaches the `public` of `shop`, so take the place of the other with `where customers`, its first table, and `rightclickat` one row above it.
- **Run SQL File…** on a database: `choose <file>`, `rightclick shop_archive`, `menu Run SQL File…`. The dialog reads `Runs on` with an address that ends in `/shop_archive`. On `warehouse` the item is disabled: `rightclickat` the database `postgres`, then `refused menu Run SQL File…`.
- Read-only: on `warehouse`, `click Other Databases`, `rightclickat` the database `postgres`, `menu New Query`, `type CREATE TABLE t (id int)`, `key cmd+enter`, then `see read-only transaction`.
- A database that refuses the session: no database of the seed does, as the connections are of a superuser. Open the folder, drop the database from a query of another one (`DROP DATABASE shop_archive`, in a query of `shop`), then click it: `see does not exist`, the error is under its name, and the schemas of `shop` above it stay. **Refresh** of `shop` then takes the database out of the folder. The statement fails while a session is on the database, so drop it before it is opened. The next `docker compose up -d --wait` brings the database back.
- `ledger` is in the space **Connections**, in the group **Distributed SQL**: its folder lists `defaultdb` and `postgres`, and `gone system` after `click Other Databases` holds as long as no tab shows that word.
- **Disconnect** on the connection folds its tree, so the databases are `gone` with it. That their sessions closed shows in `pg_stat_activity`, read from another connection to the same server, which the dev config does not have: write a config file beside the script with the lines of `shop` again under another name and the database `postgres`, then `config <path>` and `click Reload`. That connection has a folder **Other Databases** of its own, so `gone delivered_orders` is the proof of the fold, not `gone Other Databases`. The sessions close off the UI thread: run the query a few times before the `see 1 row ·` that ends the proof.
- `relaunch` brings back no tab, as a run keeps none, so a tab coming back on its database is stated by its test alone. The dev servers have no SSH server either, so neither is the tunnel driven.

### Password files

A connection of the dev config has its password in that file, so a password file is driven with a config file of the script's own, which leaves the password out. Write it and the password file beside the script:

```
# pgpass:   127.0.0.1:55432:shop:postgres:postgres
# config:   the connection shop of dev/pixelrow/config.toml, without its password
home .pgpass build/evidence/<name>/pgpass
config build/evidence/<name>/config.toml
click Reload
click shop
see shop: Connected
```

- `home <name> <path>` puts the file in the home folder of the run with permissions `0600`. The app reads it when the connection opens, so the step comes before the click on the connection, not before the launch.
- For a file the connection names, write `password_file = "~/named"` in the config file and `home named <path>`.
- The proof that the file gave the password is `see <name>: Connected` on a connection whose config has none, and for a wrong password the error under the connection, which ends with the path of the file.
- A dump and **Run SQL File…** on that connection prove that the programs got the same password. A dump is driven as `dumps.md` says, and a SQL file with `choose <file>`, `rightclick <connection>`, `menu Run SQL File…`, `click Run`, then `see Ran <file> on <connection>`.
- The kind of the form is no menu: `click postgres`, then `key down` and `key enter` choose the next one.
- The servers of `rides` and `ledger` ask nobody for a password, so they prove nothing of a password file.
- `home` always writes `0600`. For the error of a file that others can read, name a file by its whole path in `password_file`, and run `chmod 644` on it before the run. The error shows that path in the picture, so put the file where the path names no one, as under `/tmp`.
- `blog` (MySQL) and `helpdesk` (MariaDB) take `home .my.cnf <path>`, with `[client]` and `password=…` in the file.

## Gotchas

- An item of the tree below the window cannot be clicked: `is at (8, 814), outside the window`. Close an open schema above it, or give the window more room with `size 1280 1100`. A point taken for `clickat` at one size is not the same at another.
- A tab belongs to the space it was opened in. After a click on another space the window shows `No query open`, and the tab is back with its space.
- A config file with an error when the run starts lists no connection, and one reloaded with an error keeps the connections already listed. The sidebar reads `The config file could not be read: …`, with what to write instead.
- To drive a key of the config file, write the file beside the script, with the connections it needs, and start the script with `config <path>` and `click Reload`. The same two steps later in a script show what **Reload** does to open tabs.
- `click Triggers` goes to the first folder of that name in the window, so open one schema with triggers at a time.
- The statement of a trigger is in the editor of its tab, which `see` does not read: prove it with a `shot`. The tab has the trigger's name alone as its title, so two of one name on two tables are told apart by the statement.
- The schema `audit` of `shop` opens by itself and has a folder **Triggers** too. Close it before the click, as the steps above do.
- The table `notes` of the connection `notes` has its name: `where notebooks`, then `clickat` one row of 28 points below it.

- The window holds the texts of every space, so `see` finds a connection of a space that is not in view, but `click` fails on it with `has no visible area`. Click the space first.
- The first schema of a connection opens by itself. On `shop` that is `audit`. Its tables push the other schemas down but hide none, so closing it with `click audit` is only to keep the tree short in a picture.
- On `blog`, the schema has the connection's name. `click blog` is the connection. The schema is at `rightclickat 80 156` once the connection is the first of its space and open.
