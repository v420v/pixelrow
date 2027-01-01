# Dumps

**Dump Schema…** and **Dump Table…** write a schema or a table to a SQL file with the database's own program.

## Sub-features

- **Dump Table…** in the menu of a table, **Dump Schema…** in the menu of a schema.
- The dialog: the path of the program, **Structure and data**, **Structure only**, **Data only**, **Drop each object before creating it**, and the options of the kind of database, as **Triggers** on MySQL.
- A schema's dialog also lists its **Tables**, with **All** and **None**.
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

## Gotchas

- Without `saveas` before `click Dump…`, the dialog is canceled and nothing is written.
- The dump runs the program of this machine: `mysqldump` for MySQL and MariaDB, `sqlite3` for SQLite, `pg_dump` for PostgreSQL. Where one is missing the step fails, and that kind of database is not driven: say so.
- Two dumps by `mysqldump` differ in their last line, `-- Dump completed on …`. Two by `sqlite3` are the same byte for byte.
- A dump of a table of many rows is megabytes in the evidence. `tags` of `blog` is small.
- **Run SQL File…** is not mapped yet. `choose <path>` answers its dialog.
