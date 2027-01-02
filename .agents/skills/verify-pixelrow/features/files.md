# Export and files

**Export**, under a result, writes its rows to a file.

## Sub-features

- **Export as CSV…**, **Export as JSON…**.
- The message once it is done: `Exported 500 rows to customers.csv`.
- **Export** stays enabled while a dump, a SQL file or another export runs, and each has a row of its own at the foot of the sidebar.
- An export to a file that a running dump or export still writes does not start, and shows as a row in red: `A running dump or export is already writing <file>.`

## How to get to it (user POV)

1. Open a table or run a query.
2. Click **Export** and choose a format.
3. Choose where to save the file.

## Driving it with dev/verify

```
saveas customers.csv
click Export
menu Export as CSV…
see Exported 500 rows to customers.csv
```

The file is in the evidence folder. Read it: the first line is the names of the columns.

An export of `showcase.many_rows`, the largest table, ends within the step that started it. To see one running, lock its table in a query tab of the app first, and unlock it to let the export end. On blog (MySQL):

```
click showcase
click many_rows
see 100+ rows ·
rightclick blog
menu New Query
type LOCK TABLES showcase.many_rows WRITE
key cmd+enter
see 0 rows
key cmd+shift+[
saveas many.csv
click Export
menu Export as CSV…
see Exporting to many.csv
```

While it waits, a second task to the same file is refused. `saveas` takes a name once in a run, so name the file again with `saveagain`:

```
saveagain many.csv
click Export
menu Export as JSON…
see A running dump or export is already writing many.csv
shot export-refused The second export shows as a failed row while the first still runs
key cmd+shift+]
key cmd+a
type UNLOCK TABLES
key cmd+enter
see Exported 200,000 rows to many.csv
```

The table must be open before the lock, as opening it reads it. For a dump to that file, `saveagain many.csv` before `click Dump…`: the dialog stays, with the same sentence.
With a dump or a SQL file as the other task, the steps are in [dumps.md](dumps.md).
To see the rows scroll, make the window small (`size 1100 560`) and end seven tasks: the foot keeps to a third of the sidebar.

## Gotchas

- The rows are at the foot of the sidebar, whichever tab is in front. `click Cancel` and `click Dismiss` go to the first row that has one.
- Without `saveas` before it, the dialog is canceled and nothing is written.
- An export reads every row of the table, not only the page in view, so the count is the table's.
- The report says the name the app suggested to the save dialog, as `shop-customers.csv`, which is how to show the extension of a format.
- An export of a table of many rows is tens of megabytes in the evidence. One format of one such table shows that every row is written.
- An export sends no notification. A dump and a run of a SQL file that ran for `notify_after` seconds do, which `report.md` has as a line: see [dumps.md](dumps.md).
- The dumps are in [dumps.md](dumps.md), with the restore of an archive by **Run SQL File…**. **Run SQL File…** of a SQL file is not mapped yet.
