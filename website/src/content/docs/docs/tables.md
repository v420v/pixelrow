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
Right-click a cell for **Set NULL**, **Add Row**, **Duplicate Row**, **Delete Row**, and **Restore Row**.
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

### Follow a foreign key

A foreign-key cell links to the row it references.
Hover over the cell and click the arrow at its end, or right-click and choose **Open Referenced Row**. A `NULL` key has nothing to open.
The referenced table opens with the key's condition in the filter field, where you can edit it.

## Structure

This view shows the table's columns with their types, defaults, and keys, along with its indexes, its foreign keys, and the DDL that creates it, when the database provides it.

To read a view's definition, click the view in the sidebar and open **Structure**. Its DDL is the statement that defines the view.

## Relations

This view is a small diagram of the tables this one references and the tables that reference it. Click a table's name to open that table's **Relations** view.
For all the tables in a schema at once, see [ER diagrams](../diagrams/).
