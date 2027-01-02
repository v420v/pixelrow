---
title: Browsing and editing rows
description: Open a table, filter and sort its rows, edit them and commit, and follow foreign keys.
---

Click a table in the sidebar to open it in a tab. The tab has three views: **Data**, **Structure**, and **Relations**.
The tab is still there on the [next launch](../queries/#tabs-on-the-next-launch).

![The rows of a table](../../../../public/shots/table.png)

## Data

Rows are loaded 100 at a time, ordered by primary key. The next 100 load when you scroll to the end.
To load more or fewer at a time, set [`page_rows`](../config-file/#results) in the config file.
As long as the table may have more rows, the status line shows a count such as **100+ rows**.

**Reload**, or <kbd>⌘</kbd><kbd>Enter</kbd> (<kbd>Ctrl</kbd><kbd>Enter</kbd> on Windows and Linux), reloads the rows from the beginning.

### Filter

The field above the rows takes a condition in the database's own SQL:

```sql
WHERE status = 'paid' AND total > 100
```

Press <kbd>Enter</kbd> to apply it. The word `WHERE` is optional.
The field completes the columns of the table, and <kbd>Shift</kbd><kbd>Enter</kbd> starts a new line for a long condition.

**Query**, at the end of the field, shows the full query used to load the rows, so that you can copy it.

### Sort

Click a header to sort by that column, and click again to sort descending.

To sort by more than one column, hold <kbd>Shift</kbd> or <kbd>⌘</kbd> and click another header.
The first column sorts the rows, and the next one sorts the rows that are equal in the first.
While you sort by more than one column, a number in each header shows its place in the order.
<kbd>Shift</kbd>-click that header again to sort it descending, and a third time to remove it from the order.
A click without a key sorts by that column alone again.

The database does the sorting, so the order applies to the whole table, not just the rows already loaded.
While there are uncommitted edits, only the loaded rows are sorted, so that no edit is lost.

### Edit

Double-click a cell, or press <kbd>Enter</kbd> on it, to edit it. <kbd>Enter</kbd> confirms the new value and <kbd>Esc</kbd> cancels.
Right-click a cell for **Edit**, **Set NULL**, **Add Row**, **Duplicate Row**, **Delete Row**, and **Restore Row**.
Right-click a row's number for **Add Row**, **Duplicate Row**, **Delete Row**, and **Restore Row**.

Nothing is written until you commit. The bar below the rows shows the number of pending changes:

- **Commit**, or <kbd>⌘</kbd><kbd>S</kbd>, writes them to the table in a single transaction: either all of them are applied, or none.
- **Discard** throws them away.

A new row uses the default for every column you leave untouched, shown as `DEFAULT`.

**Duplicate Row** adds a new row with the values of the row you clicked, or one for each selected row.
PixelRow leaves the primary key at `DEFAULT`, so a key the database generates gets a new value. It also leaves the columns that can't be edited at `DEFAULT`.
A binary value is left at `DEFAULT` too, wherever it is: in SQLite, any column can hold one.
If the key has no default, fill it in before you commit.

Some data cannot be edited:

- Tables without a primary key, because the app uses the key to find the row to change.
- Binary columns.
- Columns the database computes, such as a generated column.
- Any table on a [read-only connection](../read-only/).

### Editors

The editor depends on the column:

| Column | Editor |
| --- | --- |
| A boolean or an enum | A list of the column's values |
| A date or a timestamp | A text field, with a calendar for the date |
| JSON | The value panel |
| Anything else | A text field |

A new row's cells get the same editors.

These columns get a text field:

- A MySQL `SET` column, which takes several values at once.
- A MySQL `tinyint(1)` column, which is a number.
- A MariaDB `JSON` column, which MariaDB stores and reports as text.
- A text column that holds JSON.

#### Choose from a list

A boolean cell lists its two values, and an enum cell lists the labels of its type, in the type's order.
The list opens on the cell's current value.

1. Press the arrow keys to move, or type the first letters of a value.
2. Press <kbd>Enter</kbd>, or click a value, to take it.

<kbd>Esc</kbd> closes the list and leaves the cell as it was.

The list shows the values as the database writes them: `t` and `f` in PostgreSQL and CockroachDB, and `1` and `0` in a SQLite column declared as a boolean.
A SQLite column can hold a value that isn't in its list. The cell shows that value until you choose another.

#### Choose a date

A date or timestamp cell is a text field, so you can type any value the database accepts, such as `infinity` or a time zone.

To change the day alone, click **Choose a Date** at the end of the field and choose a day in the calendar.
PixelRow replaces the date at the start of the text and keeps the rest: `2026-03-04 05:06:07+09` becomes `2026-03-17 05:06:07+09`.
Choosing a day closes the calendar.

In the calendar, the arrow keys move by days, and <kbd>Page Up</kbd> and <kbd>Page Down</kbd> by months. <kbd>Enter</kbd> or <kbd>Space</kbd> chooses the day the keys are on.
Clicking the day the field already has changes nothing. To close the calendar without choosing, press <kbd>Esc</kbd> or click outside it.

In an empty cell, the calendar opens on today and shows today's date in the field.
To take today, press <kbd>Enter</kbd>. To take another day, choose it.
If you close the calendar without choosing, the field is empty again, and a cell that was `NULL` or `DEFAULT` stays as it was.

The button shows when the field is empty, or when its text starts with a date written as `YYYY-MM-DD`.
A `time` column, and a value such as `infinity` or `0000-00-00`, has no calendar.

#### Edit JSON

Editing a JSON cell opens the [value panel](../queries/#read-a-whole-value) with the value formatted across multiple lines.

- **Apply**, or <kbd>⌘</kbd><kbd>Enter</kbd>, makes the text the cell's pending value, as you typed it.
- **Cancel**, or <kbd>Esc</kbd>, leaves the cell as it was. So does closing the panel.

If the text isn't JSON, PixelRow doesn't apply it. The panel stays open and shows the line and column where the text stops being JSON.

Editing another cell, changing a row or sorting the rows applies the panel's text first.
While the text isn't JSON, PixelRow does none of these, and **Commit** writes nothing: fix the text, or click **Cancel**.

Reloading the rows ends an edit in the panel when you haven't typed in it.
Once you have, **Reload** is disabled until you apply or cancel the text.

### Follow a foreign key

A foreign-key cell links to the row it references.
Hover over the cell and click the arrow at its end, or right-click and choose **Open Referenced Row**. A `NULL` key has nothing to open.
The referenced table opens with the key's condition in the filter field, where you can edit it.

## Structure

This view shows the table's columns with their types, defaults, and keys, along with its indexes, its foreign keys, and the DDL that creates it, when the database provides it.

To read a view's definition, click the view in the sidebar and open **Structure**. Its DDL is the statement that defines the view.

### Size

On PostgreSQL, MySQL, MariaDB, and TiDB, the view starts with **Size**, which has four figures:

| Figure | Meaning |
| --- | --- |
| **Rows** | The database's estimate of the row count, written with `~`, such as `~250,000` |
| **Data** | The bytes the table's rows use |
| **Indexes** | The bytes the table's indexes use |
| **Total** | **Data** plus **Indexes** |

The list of indexes has a **Size** column with the size of each index.

- **Rows** is an estimate. PixelRow doesn't count the rows, and it doesn't run `ANALYZE` to update the figures.
- A figure the database doesn't have shows `—`. PostgreSQL has no row estimate for a table that was never analyzed.
- PixelRow reads the sizes when it reads the structure. To read them again, click **Reload Structure**.
- If the sizes can't be read, **Size** shows the error, and the rest of the view is unchanged.
- A view stores no rows, so it has no **Size**. A materialized view has one.
- A [read-only](../read-only/) connection shows the sizes too.

What each database reports is on the [Databases](../databases/) page.

## Relations

This view is a small diagram of the tables this one references and the tables that reference it. Click a table's name to open that table's **Relations** view.
For all the tables in a schema at once, see [ER diagrams](../diagrams/).
