# Dumps

**Dump Schema…** and **Dump Table…** write a schema or a table to a SQL file with the database's own program, or on PostgreSQL to an archive for `pg_restore`.

## Sub-features

- **Dump Table…** in the menu of a table, **Dump Schema…** in the menu of a schema.
- The dialog: the path of the program, **Structure and data**, **Structure only**, **Data only**, **Drop each object before creating it**, and the options of the kind of database, as **Triggers** on MySQL.
- A schema's dialog also lists its **Tables**, with **All** and **None**.
- On PostgreSQL alone, **Format**: **SQL**, the default, and **Custom (for pg_restore)**, which takes **Drop each object before creating it**, **Owners and privileges** and **Compress with gzip** out of the dialog.
- **Run SQL File…** in the menu of a connection restores such an archive with `pg_restore`, whatever the file is named. Its dialog then names `pg_restore` in place of `psql`, and has **Drop each object before creating it** and **Owners and privileges** under the two options of a SQL file.
- The message once it is done: `Dumped blog.tags to tags.sql`, with the size of the file.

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

The same `choose` and **Run SQL File…** on blog or notes shows the refusal, which names a PostgreSQL connection, and a **Run** that cannot be clicked.

## Gotchas

- Without `saveas` before `click Dump…`, the dialog is canceled and nothing is written.
- The dump runs the program of this machine: `mysqldump` for MySQL and MariaDB, `sqlite3` for SQLite, `pg_dump` for PostgreSQL, and `pg_restore` for an archive. Where one is missing the step fails, and that kind of database is not driven: say so.
- Two dumps by `mysqldump` differ in their last line, `-- Dump completed on …`. Two by `sqlite3` are the same byte for byte.
- A dump of a table of many rows is megabytes in the evidence. `tags` of `blog` is small.
- **Run SQL File…** of a SQL file is not mapped yet. `choose <path>` answers its dialog.
- A restore changes the database it runs on, and shop is what the other journeys read. Restore into a database made for it (`CREATE DATABASE` on the server of shop, and a connection to it in a config file of the run), and drop it after.
- An archive of all of `public` creates the schema, which a new database already has: without **Keep going after a statement fails** the restore stops there, as `pg_restore` says. An archive of a table, or of the schema `showcase`, restores into a new database as it is.
- `pg_dump` and `pg_restore` must be at least the version of the server, which is PostgreSQL 17.
