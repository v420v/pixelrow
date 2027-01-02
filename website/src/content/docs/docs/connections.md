---
title: Connections
description: Add, edit, duplicate, import, group and delete connections, password files, the sidebar, the tree of a connection, its server's sessions and lock waits, and the settings a connection can have.
---

A connection is made in the app, or written as a `[connections.<name>]` table in the [config file](../config-file/).
The sidebar lists the connections in the current space, in file order. Connections that name a [group](#group-connections) come after the others, under their group.

## Add, edit and delete a connection

Click **+** (**New Connection**) above the sidebar. The form has these fields:

- **Name**, **Kind**, **Host**, **Port**, **User**, **Password** and **Database**. For SQLite, **File** takes the place of the host and the rest.
- **Password file**, for the kinds that read one: see [Password files](#password-files).
- **Space**, **Group**, **Color** and **Read-only**.
- **SSH tunnel** and **Options**, which fold away until you open them.

**Test** connects with what the form holds and says whether it worked. **Save** never connects: the app connects only when you open the connection.

Right-click a connection and choose **Edit…** or **Delete…**. When you edit, leave **Password** empty to keep the saved one, or click the trash button (**Remove**) beside it to remove it on save. Click it again to keep it after all. Deleting asks you to confirm.

[Saved queries](../queries/#save-a-query) belong to a connection's name:

- When you rename a connection in the form, its saved queries move to the new name.
- When you delete a connection, PixelRow deletes its saved queries too. The dialog says how many.
- A copy made with **Duplicate…** starts with no saved queries.
- PixelRow keeps the saved queries of a connection you remove from `config.toml`. They show again for a connection with that name.

### Duplicate a connection

To make a connection like one you already have, right-click it and choose **Duplicate…**.
The form of a new connection opens with the same settings, under the same name with a number: `shop (2)`.
The copy starts in the same space and the same group.

- PixelRow copies the password, the SSH passphrase and the SSH password. To save the copy without one, click the trash button (**Remove**) beside its field.
- Nothing is saved until you click **Save**. Saving never connects.
- You can duplicate a connection of `config.toml` too. PixelRow saves the copy like any connection made in the app.

### Import connections from another app

PixelRow reads the connections that DBeaver, Sequel Ace and TablePlus have saved on this computer.

1. Click **Import Connections** above the sidebar.
2. Click the app to import from. The dialog shows only the apps that have saved connections on this computer.
3. Uncheck the connections you don't want.
4. Click the button that says how many connections it imports: **Import 2 connections**.

PixelRow saves the checked connections as if you had made them with **+**, in the current space. Importing never connects to a database.

| App | What PixelRow imports | Passwords |
| --- | --- | --- |
| DBeaver | Host, port, user, database, SQLite file, SSH tunnel and the read-only setting, from every project of the default workspace | Imported, unless DBeaver encrypts them with a master password |
| Sequel Ace | Host, port, user, database and SSH tunnel, as MySQL connections | Not imported |
| TablePlus | Host, port, user, database, SQLite file and SSH tunnel | Not imported |

- Sequel Ace and TablePlus keep passwords in the macOS keychain, which PixelRow doesn't read. A connection listed with **No password** is imported without one. To add it, right-click the connection and choose **Edit…**.
- A connection to a database PixelRow has no driver for, such as Oracle or SQL Server, is listed but can't be checked.
- A connection that the other app reaches through an SSH tunnel is listed but can't be checked when the app's file doesn't name the SSH server.
- If a connection's name is already taken, PixelRow adds a number to it: `shop (2)`.
- Colors, folders and TLS settings aren't imported.
- An SSH key that TablePlus keeps in its own folder isn't imported. Choose the key again in **Edit…**.

### Where they are saved

Connections made in the app are saved to `~/.local/share/pixelrow/connections.toml`, or `$XDG_DATA_HOME/pixelrow/connections.toml` when that variable is set. The file always has permissions `0600`.

Their passwords, SSH passphrases and SSH passwords go to your system's password store:

| System | Store |
| --- | --- |
| macOS | The keychain, under the service `PixelRow` |
| Windows | The Credential Manager, which has not been tested yet |
| Linux | Your desktop's keyring, as items with the attribute `service` set to `PixelRow` |

When `XDG_DATA_HOME` points elsewhere than `~/.local/share`, they go under the service `PixelRow (<path of connections.toml>)` instead, so that a second copy of the app, such as one run for development, keeps its secrets apart.
On other systems they are written into `connections.toml`.
On macOS, Windows and Linux, a password written by hand into `connections.toml` is not used, and the next save drops it.

PixelRow keeps three more files in the same folder, each with permissions `0600`:

| File | Holds |
| --- | --- |
| `tabs.json` | The [open tabs](../queries/#tabs-on-the-next-launch) and the text of their queries |
| `groups.json` | The [folded groups](#group-connections) of the sidebar |
| `queries.json` | The [saved queries](../queries/#save-a-query) of every connection, by the connection's name |

### The keyring on Linux

PixelRow reaches the keyring through `secret-tool`, so it works with a keyring that speaks the Secret Service, such as GNOME Keyring. Only GNOME Keyring has been tested.

The `.deb` and `.rpm` packages install `secret-tool`, and the Nix package includes its own. On another system, install the package `libsecret-tools` on Debian and Ubuntu, or `libsecret` on Fedora and Arch. The Nix package always uses its own `secret-tool`. Otherwise, PixelRow looks in the system's folders first, then on your `PATH`.

If the keyring is locked, your desktop asks you to unlock it. If you cancel, PixelRow shows an error and changes nothing.

> **Note:** Without a keyring or without `secret-tool`, you can't save or open a connection made in the app. Add the connection to `config.toml` instead.

### Connections in the config file

A `[connections]` table in `config.toml` still works, but the app cannot edit it: **Edit…** and **Delete…** are disabled for those connections, and their tooltip tells you to edit the file.
A name that is in both files is an error. Rename one of them.

To stop keeping a password of `config.toml` in plain text, delete that connection from the file, and make it again with **+**.

## Password files

A connection saved without a password takes it from its database's password file.

| Kind | File | What PixelRow reads |
| --- | --- | --- |
| PostgreSQL, CockroachDB | `~/.pgpass` | The password of the first line that matches the connection |
| MySQL, MariaDB, TiDB | `~/.my.cnf` | `password` under `[client]` |

SQLite and Redis connections read no password file.

- A saved password always wins. PixelRow reads the file only when the connection has no password.
- PixelRow reads the file each time it opens a tab's connection, starts a dump, or runs a SQL file. It doesn't read the file at launch or when you click **Reload**.
- A tab, a dump, and a SQL file of one connection get the same password.
- PixelRow never writes to the file, and never saves the file's password.
- If the file isn't there, or has no password for the connection, PixelRow connects without a password.
- If the database returns an error while a tab connects with a password from a file, the error names the file.

### Name another file

To read another file, set `password_file` on the connection:

```toml
[connections.shop]
host = "db.example.com"
user = "app"
database = "shop"
password_file = "~/work/.pgpass"
```

For a connection made in the app, type the path in the form's **Password file** field, or click the folder button (**Choose…**) beside it.
Leave the field empty to read `~/.pgpass` or `~/.my.cnf`.

- The file has the format of the connection's kind: the lines of `.pgpass`, or the `[client]` group of `.my.cnf`.
- A path that starts with `~/` is relative to your home folder. Any other relative path is relative to the folder that contains the config file.
- If the file you name isn't there, connecting fails with an error.
- PixelRow saves the path in full, so the form shows `~/work/.pgpass` as a path from the root once saved.
- `password_file` on a SQLite or Redis connection is an error.

### Permissions

PixelRow takes a password from a file only if no one but you has access to the file:

```sh
chmod 600 ~/.pgpass
```

If the group or others have any access to a file that holds the connection's password, connecting fails, and the error tells you which command to run.
A file that holds no password for the connection doesn't stop it from connecting.
Windows has no such check.

### `.pgpass`

Each line is `host:port:database:user:password`. PixelRow uses the first line that matches the connection.

- `*` matches anything. `\:` is a colon and `\\` is a backslash. A line that starts with `#` is a comment.
- PixelRow matches the connection's own host and port, also when the connection goes through an [SSH tunnel](../ssh-tunnels/).
- A connection without a port matches `5432`, or `26257` for CockroachDB.
- A connection without a database matches the database named like its user.

PixelRow reads one file, the first that is set of these:

1. `password_file` on the connection.
2. `passfile` in the connection's `options`.
3. The `PGPASSFILE` environment variable.
4. `~/.pgpass`, or `%APPDATA%\postgresql\pgpass.conf` on Windows.

If that file has no line for the connection, PixelRow doesn't read the next one, and `psql` and `pg_dump` don't either when PixelRow runs them.

### `.my.cnf`

PixelRow reads only `password` under `[client]`:

```ini
[client]
user = app
password = "secret"
```

- The user, the host, the port and everything else stay as the connection sets them.
- If `[client]` names a `user` or a `host`, only a connection with that user and that host gets the password.
- The value can be in single or double quotes. A line that starts with `#` or `;` is a comment.
- PixelRow doesn't read other groups such as `[mysql]` and `[mysqldump]`, files named by `!include` and `!includedir`, `/etc/my.cnf`, or `~/.mylogin.cnf`.
- On Windows, PixelRow reads an option file only when `password_file` names it.

The `mysql` and `mysqldump` tools [read no option file](../files/#option-files) when PixelRow runs them.

## Group connections

A group keeps some of a space's connections together in the sidebar, under a row with the group's name.
To put a connection in a group, set `group` on it. PixelRow creates a group as soon as a connection names it:

```toml
[connections.shop-dev]
space = "Storefront"
group = "Development"
host = "127.0.0.1"
database = "shop"

[connections.shop-prod]
space = "Storefront"
group = "Production"
host = "db.example.com"
database = "shop"
readonly = true
```

For a connection made in the app, type the name in the form's **Group** field, beside **Space**. The field suggests the groups of that space.

- A group belongs to the space of its connections. Two spaces can each have a group of the same name.
- Connections without a group come first. The groups follow in the order in which they first appear in the file, each with its connections in file order.
- To fold or unfold a group, click its row. A folded group hides its connections and their trees. It disconnects none of them, and their tabs stay open.
- PixelRow keeps a group folded when you click **Reload**, and the next time you launch the app.
- A group changes only the sidebar. Tabs, colors, the search field and **Close Tabs** still follow the [space](../spaces/).

A group can't hold another group, and it has no color. You can't drag a connection into a group: change its `group`, or its **Group** field.

PixelRow saves which groups are folded to `groups.json`, in the folder of [`connections.toml`](#where-they-are-saved), with permissions `0600`. The file holds the names of those groups and of their spaces. PixelRow writes the file when you quit, and removes it when no group is folded.

## The buttons above the sidebar

| Button | What it does |
| --- | --- |
| **+** (**New Connection**) | Opens the form of a new connection |
| **Import Connections** | Opens the dialog that imports connections from another app |
| **Close Tabs** (the broom) | Closes the tabs of the current space, except pinned tabs |
| **Open Config File** | Opens the config file in your system's default editor |
| **Reload** | Reads the config file again |

The app reads the config file when it starts, and again only when you click **Reload** or press <kbd>⌘</kbd><kbd>Shift</kbd><kbd>R</kbd>.
If the file has an error, the sidebar shows what is wrong, with the line number for a syntax error. Connections that were already loaded stay as they were.

## Hide the sidebar

To give the tabs the whole window, click **Hide Sidebar**.
The button is at the window's top left, after the window's own buttons on macOS, and stays there while the sidebar is hidden.
To bring the sidebar back, click the same button, now **Show Sidebar**. The sidebar slides in from the left.

## The tree of a connection

Click a connection to connect. PixelRow connects only to the connections you open. It never connects on its own.

Under a connection are its schemas, and under a schema its tables and views.
A schema that has functions or procedures lists them after its tables, in a folder named **Routines**.
A schema that has sequences lists them after that, in a folder named **Sequences**.
A schema that has triggers lists them last, in a folder named **Triggers**.
After the schemas, a folder named **Other Databases** lists the server's other databases, for PostgreSQL and CockroachDB: see [Other databases](#other-databases).
After that, a folder named **Roles** lists the roles and users of the server.
The dot at the end of a connection's row shows its state: not connected, connecting, connected, or failed to connect.

Right-click an item in the tree for more:

| Right-click | Menu items |
| --- | --- |
| A connection | **New Query**, **Run SQL File…**, **Activity**, **Locks**, **Refresh**, **Disconnect**, **Edit…**, **Duplicate…**, **Delete…** |
| A schema | **ER Diagram**, **Dump Schema…**, and, for MySQL, MariaDB, and TiDB, **Run SQL File…** |
| A database in **Other Databases** | **New Query**, **Run SQL File…**, **Refresh** |
| A table | **Open**, **Dump Table…** |
| A PostgreSQL or CockroachDB materialized view | **Open**, **Dump Table…**, **Refresh Materialized View** |
| A function or a procedure | **Open** |
| A sequence | **Open** |
| A trigger | **Open** |
| A role | **Open** |

An item the database does not support, such as a dump for Redis, is shown but disabled.
**Activity** and **Locks** are different: the menu has each only for an open connection to a database that supports it.

**Refresh** reloads the connection's schemas and tables, for when something else has changed them.
It also reloads the names in **Other Databases**.

### Other databases

A PostgreSQL or CockroachDB session reads one database: the one the connection's `database` names.
To work in another database of the same server, open the folder **Other Databases** and click the database.
You don't need a second connection.

The folder lists the server's other databases by name. It leaves out the connection's own database, templates, databases that allow no connections, and CockroachDB's `system`.
A server with no other database has no folder.

- PixelRow connects to a database only when you open it in the folder. Loading the tree and searching the sidebar connect to none.
- A session on another database uses the connection's host, user, password, options and SSH tunnel. Only the database differs.
- An open database lists its schemas, with their tables, views, routines, sequences and triggers. Their menus have the same items as under the connection.
- A click on a table opens its rows in a tab. **Structure**, **Relations**, **ER Diagram** and completion read the tab's database.
- **Dump Schema…**, **Dump Table…** and **Refresh Materialized View** act on the database they are under.
- A tab's toolbar shows its database in the address, such as `postgres@127.0.0.1:5432/shop_archive`.
- Two databases can each have a table of the same name. Each table opens in its own tab.
- If a database refuses the session, the tree shows the database's error under its name. To try again, close the database and open it.
- The sidebar's search finds another database by its name. It finds the tables of the databases you have opened.
- **Disconnect** closes the sessions of the other databases too.

The menu of a database has three items:

| Item | What it does |
| --- | --- |
| **New Query** | Opens a query tab on that database |
| **Run SQL File…** | Runs a SQL file on that database |
| **Refresh** | Reloads the database's schemas and tables. Disabled until you open the database |

**Roles**, [**Activity**](#activity) and [**Locks**](#locks) belong to the server, so they stay with the connection. The [history](../queries/#history) is one for the connection, whichever database a query ran on.

You can't create, rename or drop a database from the tree, run one query across two databases, or change the database of a query tab that is already open.

### Materialized views

A materialized view keeps the rows its query read when the view was last filled.
To fill it again, right-click the view and choose **Refresh Materialized View**.

PixelRow runs `REFRESH MATERIALIZED VIEW` on the view. A spinner takes the place of the view's icon until the database is done.

- The statement runs without `CONCURRENTLY`, so on PostgreSQL the view can't be read while it refreshes.
- An open tab of the view keeps the rows it read. Reload the tab to see the new rows.
- If the refresh fails, the tree shows the database's error under the view.
- PixelRow sets no time limit on a refresh. To stop one, right-click the connection and choose **Disconnect**.
- The connection's tree reads nothing else until the refresh ends.
- On a read-only connection, the item is disabled.

### Functions and procedures

Click a function or a procedure to open it in a query tab, which holds the statement that creates it, as the database writes it.
The tab is an ordinary query tab, so you can edit and copy the text. Clicking the function again returns to that tab.

- Functions that share a name are told apart by their arguments, where the database allows more than one.
- For PostgreSQL and CockroachDB, the app leaves out the server's built-in functions, the functions that an extension installed, and aggregates.
- MySQL and MariaDB list a routine to a user they do not show its body to. The tab then says so, and which privilege shows it.
- If the routines of a schema cannot be read, the folder says why, and the tables are listed as usual.
- TiDB, SQLite, and Redis have none to list.

### Sequences

Click a sequence to open it in a query tab, which holds the statement that creates it.
If the sequence has given a value, and the database shows it to you, a second statement follows that sets the sequence to where it stands:

```sql
CREATE SEQUENCE public.invoice_numbers AS bigint START WITH 1 INCREMENT BY 1 MINVALUE 1 MAXVALUE 9223372036854775807 CACHE 1;
SELECT setval('public.invoice_numbers', 5000, true);
```

The tab is an ordinary query tab. To move a sequence, change the number in the second statement and run that statement alone.
MariaDB only moves a sequence forward this way.

- For PostgreSQL, the app writes the first statement from the sequence's settings. `OWNED BY` names the column that owns the sequence, as a `serial` column does.
- PostgreSQL creates the sequence of an identity column with the column. A comment above the statement then names the column.
- CockroachDB, MariaDB, and TiDB write the first statement themselves.
- For MariaDB, the number in the second statement is the next value the sequence gives that is not in its cache.
- For TiDB, the tab holds the first statement only.
- For MariaDB and TiDB, PixelRow lists a sequence in the folder, not among the tables. The tables to choose from in a MariaDB dump still include the sequences.
- If the sequences of a schema cannot be read, the folder says why, and the tables are listed as usual.
- MySQL, SQLite, and Redis have none to list.

### Triggers

Click a trigger to open it in a query tab, which holds the statement that creates it, as the database writes it.
The tab is an ordinary query tab, so you can edit and copy the text. Clicking the trigger again returns to that tab.

Hover over a trigger to see the table it is on.

- PixelRow lists triggers for PostgreSQL, MySQL, MariaDB, and SQLite.
- PostgreSQL allows triggers on different tables to share a name. The tree then adds the table to each: `announce on serials`.
- For PostgreSQL, the app leaves out the triggers the server makes itself, such as those that enforce a foreign key, and the copies of a partitioned table's trigger in its partitions.
- MySQL and MariaDB show a trigger only to a user with the `TRIGGER` privilege on its table. If the server refuses to show the statement, the tab says so.
- If the triggers of a schema cannot be read, the folder says why, and the tables are listed as usual.
- PixelRow doesn't list CockroachDB's triggers yet. TiDB and Redis have none to list.

### Roles

Click a role to open it in a query tab, which holds statements that say what the role may do. Clicking the role again returns to that tab.
The app only reads roles: it has nothing that creates one or changes what one may do, other than a query you write.

| Kind | What is listed | What the tab holds |
| --- | --- | --- |
| PostgreSQL, CockroachDB | The roles of the server, without the built-in ones whose names start with `pg_` | A `CREATE ROLE` statement with the role's attributes, a `GRANT` for each role it is a member of, and a `GRANT` for what it was granted on each table of the connection's database |
| MySQL, MariaDB, TiDB | The users of the server, each with the host it connects from, and its roles | What `SHOW GRANTS` gives for it |
| SQLite, Redis | Nothing | |

- For PostgreSQL and CockroachDB, the server has no statement that writes a role, so the app writes one from what it reads. It leaves out what a role may do in other databases and on anything that is not a table, and whether the role may grant what it was granted to others. On PostgreSQL it also leaves out the tables the role owns.
- A MySQL, MariaDB, or TiDB user that may not read the server's list of users sees only itself.
- MariaDB writes the hash of a user's password into its grants. The app leaves it out.
- If the roles cannot be read, the folder says why, and the schemas are listed as usual.

## Activity

The **Activity** tab lists the sessions on a connection's server, and stops one when you ask.

1. Click the connection to connect.
2. Right-click the connection and choose **Activity**.

PostgreSQL, MySQL, and MariaDB have **Activity**. CockroachDB, TiDB, SQLite, and Redis don't.

| Column | What it shows |
| --- | --- |
| **ID** | The number the server gives the session. **PixelRow** beside it marks a session that this app opened, such as the tab's own |
| **User** | The database user of the session |
| **Database** | The database the session is in |
| **State** | What the session does, in the database's own words, such as `active`, `idle` or `Sleep` |
| **Time** | How long the current statement has run, as `1:05`. Empty for a session that runs no statement |
| **Statement** | The statement's text. PostgreSQL keeps the last statement of a session that waits |

- The list is sorted by **Time**, longest first. Sessions that run no statement come last.
- PixelRow reads the list when the tab opens. To read it again, click **Reload Activity**, or choose **Activity** in the connection's menu again.
- The list doesn't refresh by itself.
- The server decides which sessions your user sees, and what it shows of them.
- PixelRow doesn't keep the tab for the next launch, and **Reopen Closed Tab** doesn't bring it back.

### Stop a session

Right-click a session:

| Menu item | What it does |
| --- | --- |
| **Cancel Query** | Stops the statement the session runs. The session stays connected |
| **Terminate Session** | Closes the session |

1. Choose **Cancel Query** or **Terminate Session**. A dialog names the session's ID and its user.
2. Click the button with the same name to confirm, or **Cancel** to leave the session as it is.

PixelRow then reads the list again.
A tab whose statement you stop shows the database's error.
MySQL ends a statement that only calls `SLEEP()` without an error, so its tab shows a result instead.

- You can stop the app's own sessions too.
- If the database refuses, the line under the list shows the database's error, and the list stays. A database refuses when your user may not stop another user's session.
- A server can take a moment to stop a session. If the session still shows, click **Reload Activity**.
- On a [read-only connection](../read-only/), both items are disabled.

## Locks

The **Locks** tab lists the lock waits on a connection's server: each session that waits for a lock, with the session that holds it.
Use it to find out why a statement doesn't finish.

1. Click the connection to connect.
2. Right-click the connection and choose **Locks**.

PostgreSQL, MySQL, and MariaDB have **Locks**. CockroachDB, TiDB, SQLite, and Redis don't.

Each row is one waiting session and one session that blocks it.
A session that waits for two others has two rows.

| Column | What it shows |
| --- | --- |
| **Waiting ID** | The number the server gives the waiting session. **PixelRow** beside it marks a session that this app opened |
| **Waiting User** | The database user of the waiting session |
| **Waiting Statement** | The statement that waits. PostgreSQL shows the whole text the session sent, which can hold other statements before it |
| **Waited** | How long the statement has waited, as `1:05`. Empty on a PostgreSQL server older than 14 |
| **Table** | The table the lock is on, after its schema or database |
| **Lock** | The kind of lock, in the database's own words, such as `transactionid ShareLock` or `RECORD X` |
| **Blocking ID** | The number the server gives the blocking session, marked the same way |
| **Blocking User** | The database user of the blocking session |
| **Blocking Statement** | The statement the blocking session runs. If it runs none, its state, such as `idle in transaction` or `Sleep` |

- The list is sorted by **Waited**, longest first.
- PixelRow reads the list when the tab opens. To read it again, click **Reload Locks**, or choose **Locks** in the connection's menu again.
- The list doesn't refresh by itself.
- If no session waits, the tab says **No session is waiting for a lock.**
- The tab doesn't list a lock that no session waits for.
- If the database refuses to list the waits, the line under the list shows the database's error.
- PixelRow doesn't keep the tab for the next launch, and **Reopen Closed Tab** doesn't bring it back.

What each database lists:

- PostgreSQL lists every lock wait on the server. It names the table only for a lock in the connection's database.
- MySQL lists the waits for an InnoDB lock, and the waits for a metadata lock, such as an `ALTER TABLE` behind an open transaction.
- MariaDB lists the waits for an InnoDB lock. It doesn't list the waits for a metadata lock.

### Stop the blocking session

Right-click a row to stop the session that blocks:

| Menu item | What it does |
| --- | --- |
| **Cancel Query** | Stops the statement the blocking session runs. The session stays connected |
| **Terminate Session** | Closes the blocking session |

1. Choose **Cancel Query** or **Terminate Session**. A dialog names the blocking session's ID and its user.
2. Click the button with the same name to confirm, or **Cancel** to leave the session as it is.

PixelRow then reads the list again. The row is gone once the waiting statement has the lock.

- A blocking session that runs no statement has nothing for **Cancel Query** to stop, so the wait stays. To end the wait, choose **Terminate Session**.
- If the database refuses, the line under the list shows the database's error, and the list stays.
- On a [read-only connection](../read-only/), both items are disabled.

## Search

The field at the top of the sidebar searches connections, databases, tables, functions, procedures, and roles. It matches any part of a name and ignores case.
Tables, functions, procedures, and roles are searched only in open connections, since the app does not connect to the others just to search.
To put the keyboard in the field, press <kbd>⌘</kbd><kbd>Shift</kbd><kbd>F</kbd>. If the sidebar is hidden, the keys show it first.
While the field holds text, a match in a folded [group](#group-connections) shows under its group, and a group without a match is hidden. The group is folded again when you clear the field.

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
| MySQL, MariaDB, TiDB | The parameters of their Go driver (`tls`, `charset`, `timeout`, …), as well as `ssl-ca`, `ssl-cert`, and `ssl-key` for certificate files |
| SQLite | Its PRAGMAs (`foreign_keys`, `busy_timeout`, …) |
| Redis | `tls`: `"true"`, or `"skip-verify"` to encrypt without checking the certificate |

A value that starts with `~/` is relative to your home folder.
An option cannot set the host, the port, the user, the password, or the database. Set those on the connection itself.
