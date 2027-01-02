# Dumps

**Dump Schema…** and **Dump Table…** write a schema or a table to a SQL file with the database's own program, or on PostgreSQL to an archive for `pg_restore`.

## Sub-features

- **Dump Table…** in the menu of a table, **Dump Schema…** in the menu of a schema.
- The dialog: the path of the program, **Structure and data**, **Structure only**, **Data only**, **Drop each object before creating it**, and the options of the kind of database, as **Triggers** on MySQL.
- A schema's dialog also lists its **Tables**, with **All** and **None**.
- On PostgreSQL alone, **Format**: **SQL**, the default, and **Custom (for pg_restore)**, which takes **Drop each object before creating it**, **Owners and privileges** and **Compress with gzip** out of the dialog.
- **Run SQL File…** in the menu of a connection restores such an archive with `pg_restore`, whatever the file is named. Its dialog then names `pg_restore` in place of `psql`, and has **Drop each object before creating it** and **Owners and privileges** under the two options of a SQL file.
- The message once it is done: `Dumped blog.tags to tags.sql`, with the size of the file.
- Several dumps, SQL files and exports run at once, each in a row of its own at the foot of the sidebar, with its own **Cancel** and, once it ended, its own **Dismiss**.
- A dump to a file that a running dump or export still writes does not start: the dialog stays and says `A running dump or export is already writing <file>.`

## How to get to it (user POV)

1. Connect, and open the schema.
2. Right-click a table and choose **Dump Table…**, or a schema and choose **Dump Schema…**.
3. Choose what the dump holds.
4. Click **Dump…** and choose where to save the file.

## Driving it with dev/verify

```
rightclick tags
menu Dump Table…
see Dump blog.tags
saveas tags.sql
click Dump…
see Dumped blog.tags to tags.sql
```

The file is in the evidence folder. Read it: it starts with the header of the program, as `-- MySQL dump`.
The report says the name the app suggested to the dialog, as `blog-blog.tags.sql`.
For a schema, `rightclick showcase`, then `menu Dump Schema…`.

`journeys/dump.steps` runs the whole way from a fresh window.

For an archive, on a table of the connection shop:

```
rightclick categories
menu Dump Table…
click Custom (for pg_restore)
saveas categories.dump
click Dump…
see Dumped public.categories to categories.dump
```

The file starts with the five bytes `PGDMP`, and `pg_restore --list` on it names what it holds.
The report says the name the app suggested, which ends in `.dump`.

To restore it, answer the dialog of the file with `choose`, on a connection to a database made for it:

```
choose <path>/categories.dump
rightclick <connection>
menu Run SQL File…
see pg_restore
click Drop each object before creating it
click Run
see Ran categories.dump on <connection>
```

The same `choose` and **Run SQL File…** on blog, helpdesk, notes or ledger shows the refusal, which names a PostgreSQL connection, and a dimmed **Run**:

```
see is an archive of pg_dump and not a SQL file
click Run
gone Running
see is an archive of pg_dump and not a SQL file
```

`refused click Run` does not pass there: the click on the dimmed button goes through and starts nothing, so prove it by the dialog that stays and a `shot`.
On a read-only connection **Run SQL File…** is in the menu and disabled: `refused menu Run SQL File…`.

To see several rows at once, start a task that lasts: a SQL file that only sleeps, which changes nothing. On MySQL, a file with `DO SLEEP(12);` runs for 12 seconds. Then start a dump while it runs:

```
choose build/evidence/<name>/slow.sql
rightclick blog
menu Run SQL File…
see slow.sql
click Run
see Running slow.sql
rightclick tags
menu Dump Table…
saveas tags.sql
click Dump…
see Dumped blog.tags to tags.sql
see Running slow.sql
shot two-rows The dump ended in its own row while the SQL file still runs in its row
see Ran slow.sql on blog
shot two-outcomes Each of the two has its own outcome and its own Dismiss
```

`choose` comes before the menu, as **Run SQL File…** asks for the file first.
A dump or an export of the tables of `dev/db` ends within the step that started it, so it is never seen running on its own: see [files.md](files.md) for how to make an export wait, and for the refusal of a file that a running task writes.

## Gotchas

- `click Cancel` and `click Dismiss` go to the first row that has one. For another row, `where <text of the row>` and then `clickat` on the button at its right end.
- Without `saveas` before `click Dump…`, the dialog is canceled and nothing is written.
- The dump runs the program of this machine: `mysqldump` for MySQL and MariaDB, `sqlite3` for SQLite, `pg_dump` for PostgreSQL, and `pg_restore` for an archive. Where one is missing the step fails, and that kind of database is not driven: say so.
- Two dumps by `mysqldump` differ in their last line, `-- Dump completed on …`. Two by `sqlite3` are the same byte for byte.
- A dump of a table of many rows is megabytes in the evidence. `tags` of `blog` is small.
- A dump that ran for `notify_after` seconds writes a line to `report.md` as it ends, ``the app sent the notification `blog`: `Dump finished: tags.sql` ``, as a query does: see [queries.md](queries.md) for how to lower the limit. No dump of the data of `dev/db` reliably lasts past a limit of 1 second, so the lack of that line proves nothing about a dump.
- A run of a SQL file writes that line too, as `SQL file finished`.
- **Run SQL File…** of a SQL file is not mapped yet. `choose <path>` answers its dialog.
- A restore changes the database it runs on, and shop is what the other journeys read. Restore into a database made for it (`CREATE DATABASE` on the server of shop, and a connection to it in a config file of the run), and drop it after.
- An archive of all of `public` creates the schema, which a new database already has: without **Keep going after a statement fails** the restore stops there, as `pg_restore` says. With it the rest is restored, and the message is still `Running public.dump failed: … schema "public" already exists`, so `see` a table of the tree and not `Ran`. An archive of a table, or of the schema `showcase`, restores into a new database as it is.
- **Drop each object before creating it** ends with `Ran …` over a whole copy of what the archive holds. Over a database that has only some of `public` it stops at `type "public.order_status" does not exist`, as `pg_restore` makes a view of that type before it drops it.
- A failure stays at the foot of the sidebar as `Running <file> failed: …`, which `gone Running <file>` never sees go: `click Dismiss` first.
- `notes` needs `dev/pixelrow/notes.db`, which `docker compose up` writes in the checkout it ran in. A worktree has none until it is copied there.
- `pg_dump` and `pg_restore` must be at least the version of the server, which is PostgreSQL 17.
