---
title: Running queries
description: Write SQL with completion, run one statement or all of them, read a plan as a tree, and read, sort, and copy the results.
---

Right-click a connection and choose **New Query**, or press <kbd>⌘</kbd><kbd>T</kbd> to open a query on the connection selected in the sidebar.
The tab has an editor, with the results shown below it.

![A query in the editor, with its rows below](../../../../public/shots/query.png)

## Run

| Button | Keys | Runs |
| --- | --- | --- |
| **Run** | <kbd>⌘</kbd><kbd>Enter</kbd> | The selection, or the statement at the caret |
| **Run All** | <kbd>⌘</kbd><kbd>Shift</kbd><kbd>Enter</kbd> | Every statement in the editor, in order |

Statements are separated by semicolons, so you can keep several in one editor and run them one at a time.
While a query runs, **Cancel** stops it on the server.

Each tab has its own database session, so a slow query in one tab does not block another.

To change the font and the text size of the editor, set [`[editor]`](../config-file/#editor) in the config file.

## Completion

The editor completes names as you type, using the connection's schemas:

- Tables after `FROM`, `JOIN`, `INTO`, and `UPDATE`.
- The columns of the tables named in the statement, even when the tables come after the caret.
- The columns of an alias after its dot, and the tables of a schema after its dot.

A name that needs quoting, such as a keyword or a name with uppercase letters or a space, is inserted with its quotes.

## Results

The status line shows how many rows were read and how long the query took, or what the statement did, such as `UPDATE 3`.

- Running several statements gives one tab per result: **Result 1**, **Result 2**, and so on.
- The app keeps the first 1,000 rows of a result, and tells you if the query returned more: **Showing first 1,000 of 52,340 rows**.
- A database error is shown as the database reported it, with its detail and hint when it provides them.

Click a header to sort the rows by that column, and click again to sort descending. `NULL` comes after every value, or before every value when descending.
To sort by more than one column, hold <kbd>Shift</kbd> or <kbd>⌘</kbd> and click another header.

The rows of a query cannot be edited. To change rows, open the table: see [Browsing and editing rows](../tables/).

## Read a plan

To see how the database runs a query, run it with `EXPLAIN`.
PixelRow shows the plan as a tree, with each step under the step that reads from it.

- The first column shows what a step does, and the table or index it reads.
- The other columns show the step's expected cost and rows. If the statement ran the query, as `EXPLAIN ANALYZE` does, they also show its actual time, rows, and loops.
- **Details** shows the rest of what the database reports for the step, such as its filter.
- PixelRow leaves out a column when no step has a value for it.
- Lines about the whole plan, such as its execution time, appear under the tree.

Click a step's arrow to hide or show the steps under it.
The status line shows how many steps the plan has.

To see the rows as the database returned them, click **Plan**. Click it again to go back to the tree.

PixelRow shows these plans as a tree:

| Database | Statements |
| --- | --- |
| PostgreSQL | `EXPLAIN` and `EXPLAIN ANALYZE`, in the text format |
| CockroachDB | `EXPLAIN` and `EXPLAIN ANALYZE` |
| MySQL | `EXPLAIN FORMAT=TREE` and `EXPLAIN ANALYZE` |
| TiDB | `EXPLAIN` and `EXPLAIN ANALYZE` |
| SQLite | `EXPLAIN QUERY PLAN` |

PixelRow shows every other plan as rows:

- A plan in JSON, XML, or YAML.
- The table that `EXPLAIN` returns in MySQL and MariaDB.
- The plans that `EXPLAIN (OPT)` and `EXPLAIN (VEC)` return in CockroachDB.
- The instructions that `EXPLAIN` returns in SQLite.
- A plan of more than 1,000 rows.

## Read a whole value

A cell shows only the beginning of a long value.
Click **Value**, or right-click a cell and choose **View Value**, to open a panel with the full value of the selected cell.
JSON is formatted across multiple lines, and the panel shows how many characters and lines the value has.

## Copy

Select cells and press <kbd>⌘</kbd><kbd>C</kbd>, or right-click for more:

| Item | Copies |
| --- | --- |
| **Copy** | The cells, one line per row, with tabs between the columns |
| **Copy with Headers** | The same, under a line of column names |
| **Copy as CSV** | The cells as CSV, under a line of column names |
| **Copy as JSON** | The cells as an array with one object per row, keyed by column name |

A single cell is copied as just its value.
To write every row to a file, use **Export**: see [Exports, dumps, and SQL files](../files/).

## History

**History** lists the queries run on the connection since the app started, newest first, each with its outcome.
Choosing one puts it in the editor without running it.

The history is shared by the tabs of a connection, and holds the last 200 queries.
It is kept in memory until the app quits and is never written to disk, since a query can contain sensitive values.

## Tabs on the next launch

When the app quits, it saves the open tabs, and the next launch opens them again: in the same order, with the same tab in front of each space.

- A query comes back with the text of its editor. Its results do not, and nothing runs until you run it.
- A table comes back with its condition and the view that was showing, and a diagram with its schema. Both show **Not connected** at first, because the app connects to a database only when you ask it to. Click **Connect** to show one again. Once the connection is open in the sidebar, each of its tabs shows again as you come to it.
- Edits that were not committed are not saved, and neither is the order a table was sorted in.
- A table or a diagram whose connection is gone does not come back. A query does, so that its text is not lost.

The tabs are saved to `tabs.json`, in the folder of [`connections.toml`](../connections/#where-they-are-saved), with permissions `0600`.
The file holds the text of every open query, so a value typed into one is written to disk along with it.
To save no tabs, set [`restore_tabs = false`](../config-file/#restore_tabs) in the config file.
If the config file cannot be read when the app quits, `tabs.json` is left as it was.
