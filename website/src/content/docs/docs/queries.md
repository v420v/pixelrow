---
title: Running queries
description: Write SQL with completion, run one statement or all of them, read a plan as a tree, read, sort, and copy the results, show tabs side by side, and reopen a closed tab.
---

Right-click a connection and choose **New Query**, or press <kbd>⌘</kbd><kbd>T</kbd> (<kbd>Ctrl</kbd><kbd>T</kbd> on Windows and Linux) to open a query on the connection selected in the sidebar.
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

### Notifications

PixelRow shows a system notification when a query ends while another app is in front.
It does so for a query that **Run** or **Run All** started and that ran for at least 10 seconds.

- The title is the connection's name.
- The text says how long the query took, such as `Query finished in 42 s`, or that it failed, with the first line of the error.
- To go to the query's tab, click the notification. PixelRow comes to the front and shows the tab, in its space.

PixelRow shows no notification while it is in front, or for a query you canceled.
Opening a table and loading its next rows show none.

To change the number of seconds, or to turn notifications off, set [`notify_after`](../config-file/#notify_after) in the config file.

> **Note:** If you refuse notifications from PixelRow, or your system doesn't support them, PixelRow shows none and reports no error.

## Completion

The editor completes names as you type, using the connection's schemas:

- Tables after `FROM`, `JOIN`, `INTO`, and `UPDATE`.
- The columns of the tables named in the statement, even when the tables come after the caret.
- The columns of an alias after its dot, and the tables of a schema after its dot.

A name that needs quoting, such as a keyword or a name with uppercase letters or a space, is inserted with its quotes.

## Find and replace

To find text in the editor, press <kbd>⌘</kbd><kbd>F</kbd> and type. The editor highlights every match, and the bar shows which one is selected, such as `1 of 2`.

- <kbd>Enter</kbd> goes to the next match, and <kbd>Shift</kbd><kbd>Enter</kbd> to the previous one. The arrows in the bar do the same.
- The toggles in the field narrow the search: **Match Case**, **Match Whole Word**, **Use Regular Expression**, and **Find in Selection**.
- <kbd>Esc</kbd> closes the bar.

To replace text, press <kbd>⌘</kbd><kbd>Option</kbd><kbd>F</kbd>, or <kbd>Ctrl</kbd><kbd>H</kbd> on Windows and Linux. You can also click **Toggle Replace** in the bar.

- **Replace**, or <kbd>Enter</kbd> in the replacement field, replaces the selected match.
- **Replace All** replaces every match. One undo brings the text back.

In a narrow editor, the bar leaves out the count, then the toggles and the buttons beside the fields.

> **Note:** <kbd>⌘</kbd><kbd>Enter</kbd> runs the query while the bar is open. After you close the bar, the last match stays selected, so **Run** runs that selection alone. Click in the editor first to run the whole statement.

A table's filter field has no find bar.

## Results

The status line shows how many rows were read and how long the query took, or what the statement did, such as `UPDATE 3`.

- Running several statements gives one tab per result: **Result 1**, **Result 2**, and so on.
- On MySQL, MariaDB, TiDB, SQLite and Redis, each result shows the time of its own statement. PixelRow measures that time from the end of the result before it, or from the start of the run for the first result.
- On MySQL, MariaDB and TiDB, a statement that returns no rows has no result. PixelRow counts its time in the next result, or in the last one when none follows.
- PostgreSQL and CockroachDB return a run's results together, so each result shows the time of the whole run.
- If a statement fails in a run of several, its result shows its time after the error.
- The app keeps the first 1,000 rows of a result, and tells you if the query returned more: **Showing first 1,000 of 52,340 rows**. To keep more or fewer, set [`max_rows`](../config-file/#results) in the config file.
- A database error is shown as the database reported it, with its detail and hint when it provides them.
- When the database reports where an error is, the editor underlines the word there. Hover over it to read the message. The underline goes away when you edit the text or run again. PostgreSQL reports the place of most errors, and CockroachDB of syntax errors. MySQL, MariaDB, TiDB and SQLite report none.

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
- A plan of more rows than a result keeps, which is 1,000 unless you set `max_rows`.

## Row numbers

Each row of the results starts with its number, counted from 1 in the order the rows are shown.
The number is the row's place in the results, not a value from the database. After you sort, the first row shown is still 1.

- To select a whole row, click its number. To select the rows between two numbers, click one, then hold <kbd>Shift</kbd> and click the other.
- To select every row, click the corner above the numbers.
- Right-click a number to copy its row, with every column. If the row is one of several selected rows, the menu copies all of them.
- Double-clicking a number doesn't edit a cell.
- The numbers scroll sideways with the columns. They don't stay in view in a wide result.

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
| **Copy as Markdown** | The cells as a Markdown table, under a line of column names |
| **Copy as INSERT** | An `INSERT` statement for each row, with the columns of the cells |

**Copy as INSERT** works on the rows of a table, not on a query's result, which names no table to insert into.
It is disabled when the cells include a binary column.

A single cell is copied as just its value.
To write every row to a file, use **Export**: see [Exports, dumps, and SQL files](../files/).

## History

**History** lists the queries run on the connection since the app started, newest first, each with its outcome.
For a run of several statements, the outcome is the last statement's, with the time of the whole run.
To open or close it from the keyboard, press <kbd>⌘</kbd><kbd>Shift</kbd><kbd>Y</kbd>. The keys don't work while the keyboard is in the find bar.
Choosing one puts it in the editor without running it.

The history is shared by the tabs of a connection, and holds the last 200 queries.
It is kept in memory until the app quits and is never written to disk, since a query can contain sensitive values.

## Save a query

**Saved** lists the queries you saved by name for the connection, ordered by name, each with the first line of its text.
Every query tab of the connection shows the same list. A table's tab has no **Saved**.

To save the query in the editor:

1. Click **Saved** in the query's toolbar.
2. Click **Save Query…**.
3. Type a name and click **Save**.

PixelRow saves the editor's whole text, not the selection. **Save Query…** is disabled while the editor is empty.
The dialog suggests the name of the saved query the tab last used, so you can save a changed text under the same name.
Names are unique within a connection. If the name is taken, PixelRow asks first, and **Replace** replaces the saved text.

To use a saved query, click it in the list. PixelRow puts its text in the editor without running it.
PixelRow never runs a saved query on its own.

To rename or delete a saved query, right-click it and choose **Rename…** or **Delete…**.
**Delete…** asks you to confirm, because you can't bring a deleted saved query back.

Saved queries differ from [**History**](#history) in two ways:

- **History** fills as you run queries and is gone when you quit. PixelRow saves a query only when you ask, and keeps it until you delete it.
- **History** is never written to disk. Saved queries are.

PixelRow writes the saved queries to `queries.json`, in the folder of [`connections.toml`](../connections/#where-they-are-saved), with permissions `0600`.
It writes the file each time you save, rename or delete one.
The file holds each query's text as you wrote it, so a value typed into a saved query is written to disk along with it.
[`restore_tabs = false`](../config-file/#restore_tabs) does not remove the file.

If PixelRow can't read `queries.json`, **Saved** shows the error with the file's path, and nothing can be saved until you fix the file.
PixelRow doesn't overwrite a file it couldn't read.

A saved query belongs to its connection's name: see [what renaming and deleting a connection do](../connections/#add-edit-and-delete-a-connection).
A tab that was open before you renamed or deleted its connection can't save a query. Open a new query on the connection to save there.

## Show tabs side by side

To see two tabs at once, drag a tab down from the tab bar and drop it on the tab that is showing.
While you drag, PixelRow shows the tab's content small beside the pointer.
The panes move to open the room the tab will take. Over a tab bar, the tabs move to open the tab's place.

| Drop the tab | Result |
| --- | --- |
| Within a quarter of a pane's width or height from its left, right, top, or bottom edge | A new pane on that side, which takes half the pane's room |
| In the middle of another pane | The tab joins that pane's tabs |
| On another pane's tab bar | The tab joins that pane's tabs, at that place |

You can also right-click a tab and choose **Split Right** or **Split Down**.
The menu has these items when the pane has other tabs to keep.

- Each pane has its own tab bar and shows one of its tabs. You can split a pane again to show more.
- If a tab is the only one in its pane, dropping it near an edge of that pane leaves it where it is.
- One pane has the focus. PixelRow dims the tab that each other pane shows. Click a pane to give it the focus.
- A tab you open from the sidebar opens in the pane with the focus. <kbd>⌘</kbd><kbd>Enter</kbd>, <kbd>⌘</kbd><kbd>S</kbd>, and <kbd>⌘</kbd><kbd>W</kbd> act on the tab that pane shows.
- <kbd>⌘</kbd><kbd>Shift</kbd><kbd>]</kbd> and <kbd>⌘</kbd><kbd>Shift</kbd><kbd>[</kbd> show the next and the previous tab of that pane. They never move to another pane.
- PixelRow leaves a gap between two panes. To resize them, drag the gap.
- PixelRow closes a pane when you close its last tab or drag it away. The pane next to it takes its room.
- A tab keeps its text, its results, and its database session when it moves to another pane.
- Each [space](../spaces/) has its own panes.

## Pin a tab

Pin a tab to keep it at the start of its tab bar.
To pin a tab, right-click it and choose **Pin Tab**.

- A pinned tab shows a pin in place of its close button.
- Pinned tabs come first in the tab bar. You can drag a pinned tab to another place among the pinned tabs. Dropping a tab on a tab of the other kind doesn't change the order. If that tab is in another pane, the dropped tab still joins that pane.
- **Close Tabs** leaves pinned tabs open.
- <kbd>⌘</kbd><kbd>W</kbd> leaves a pinned tab open.
- To close a pinned tab, right-click it and choose **Close Tab**.

To unpin a tab, click its pin, or right-click the tab and choose **Unpin Tab**.

## Reopen a closed tab

To bring back the tab you closed last, press <kbd>⌘</kbd><kbd>Shift</kbd><kbd>T</kbd> (<kbd>Ctrl</kbd><kbd>Shift</kbd><kbd>T</kbd> on Windows and Linux).
You can also right-click a tab or the tab bar and choose **Reopen Closed Tab**.
Use it again to bring back the tab closed before that one.

- The tab comes back in its connection's [space](../spaces/), in the pane and at the place it was closed from, in front. A pinned tab comes back pinned. If its pane is gone, the tab opens in the pane with the focus.
- A query comes back with its title and the text of its editor. Its results do not.
- A tab on one of a server's [other databases](../connections/#other-databases) comes back on that database.
- A table comes back with its condition and the view that was showing, and a diagram with its schema. If the connection is open in the sidebar, the tab reads from the database again. If it isn't, the tab shows **Not connected** until you click **Connect**.
- Edits that were not committed don't come back, and neither does the order a table was sorted in.
- Tabs closed with **Close Tabs** come back one at a time, the last one closed first.
- If a connection is no longer in the config file, its queries still come back, with their text. PixelRow skips its tables and diagrams and brings back the tab closed before them.
- An [**Activity**](../connections/#activity) or [**Locks**](../connections/#locks) tab doesn't come back. To open it again, choose **Activity** or **Locks** in the connection's menu.
- In a space with no open tab, right-click the empty area to find **Reopen Closed Tab**.

PixelRow remembers the last 20 tabs you closed since it started.
It keeps them in memory and never writes them to `tabs.json`, so they are gone after you quit.
**Reopen Closed Tab** is disabled when no closed tab can come back.

## Tabs on the next launch

When the app quits, it saves the open tabs, and the next launch opens them again: in the same order and the same panes, with the same tab showing in each pane and the same tabs pinned.

- A query comes back with the text of its editor. Its results do not, and nothing runs until you run it.
- A table comes back with its condition and the view that was showing, and a diagram with its schema. Both show **Not connected** at first, because the app connects to a database only when you ask it to. Click **Connect** to show one again. Once the connection is open in the sidebar, each of its tabs shows again as you come to it.
- Edits that were not committed are not saved, and neither is the order a table was sorted in.
- A table or a diagram whose connection is gone does not come back. A query does, so that its text is not lost.

The tabs are saved to `tabs.json`, in the folder of [`connections.toml`](../connections/#where-they-are-saved), with permissions `0600`.
The file holds the text of every open query, so a value typed into one is written to disk along with it.
To save no tabs, set [`restore_tabs = false`](../config-file/#restore_tabs) in the config file.
If the config file cannot be read when the app quits, `tabs.json` is left as it was.
