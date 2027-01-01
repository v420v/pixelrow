# Editing rows

A table's rows are changed in its tab, and nothing is written until **Commit**.

## Sub-features

- Typing into a cell: <kbd>Enter</kbd> on it, the new value, <kbd>Enter</kbd> again.
- A list of values, for a boolean or an enum: <kbd>Enter</kbd> on the cell, the arrows or the first letters of a value, <kbd>Enter</kbd> again. <kbd>Esc</kbd> leaves the cell as it was.
- A calendar, for a cell whose text starts with a date, or an empty one that is no time alone: <kbd>Enter</kbd> on the cell, **Choose a Date** at the end of the field, a day. The field keeps the time and the zone, and <kbd>Enter</kbd> ends the edit.
- The value panel, for JSON: <kbd>Enter</kbd> on the cell, the text, then **Apply** or <kbd>⌘</kbd><kbd>Enter</kbd>. **Cancel** and <kbd>Esc</kbd> leave the cell as it was, and text that is not JSON stays in the panel with `Not JSON at line …, column …`.
- The menu of a cell: **Edit**, **Set NULL**, **Add Row**, **Delete Row**. The menu of a row's number has the last two.
- The bar under the rows: `1 change`, **Discard**, **Commit**. An error of the database shows there, and the changes stay.
- A new row shows `DEFAULT` in every cell left to the database.
- A table without a primary key, and any table of a read-only connection, has none of these items.

## How to get to it (user POV)

1. Open a table.
2. Click a cell and press Enter, or right-click it for the menu.
3. Type the value and press Enter.
4. Click **Commit**, or **Discard**.

## Driving it with dev/verify

```
click 126 Cedar Street
key enter
key cmd+a
type 1 Verified Lane
key enter
see 1 change
click Commit
gone 1 change
```

The editors of a cell, on `showcase.data_types` of `shop`, whose first row has `happy`, `2024-02-29` and JSON.
The table is wide, so the window is made wide enough to show the cells first:

```
size 6400 900
click Shop
click shop
see shop: Connected
click showcase
click data_types
see 5 rows ·

# A list: the cell is not a text field, and the values are texts of the window while it is open.
click happy
key enter
see sad
key up
key enter
see 1 change

# A calendar: a day is named by its whole date, as the calendar's own label has it.
click 2024-02-29
key enter
click Choose a Date
see February 2024
click February 10, 2024
key enter
see 2 changes

# The value panel: what its editor holds is not a text of the window, so prove it with a shot.
click {"a": 1, "b": [true, null]}
key enter
see Apply
key cmd+a
type x
key cmd+enter
see Not JSON at line 1, column 1
key cmd+a
type [1, 2]
key cmd+enter
see 3 changes
```

A window that wide gives pictures too wide to read. For pictures, keep the window as it is and go to the column with the keys, which scroll the rows with them: `click ordinary values`, then `key right` 8 times for `a_boolean`, 5 more for `a_date`, 4 more for `a_timestamptz`, 3 more for `a_json`, 6 more for `an_enum`.

| Editor | Where |
| --- | --- |
| A list of a boolean | `a_boolean` of `showcase.data_types` of `shop` (`t`, `f`), `a_boolean` of `data_types` of `notes` (`1`, `0`), `is_active` of `customers` of `shop` |
| A list of an enum | `an_enum` of `showcase.data_types` of `shop` and of `blog`, `status` of `orders` of `shop`, `role` of `users` of `blog`, `kind` of `accounts` of `ledger`, `status` of `tickets` of `helpdesk` and of `trips` of `rides` |
| A value that is not in its list | `a_boolean` of the last row of `data_types` of `notes`, which holds `yes` |
| A calendar, and a time and a zone to keep | `a_date` and `a_timestamptz` of `showcase.data_types` of `shop`, `a_date` and `a_datetime` of `blog`, `a_date` and `a_timestamptz` of `data_types` of `notes`, which holds `2026-03-04 05:06:07+09:00` |
| No calendar | `a_time` and `a_timetz` of `showcase.data_types` of `shop`, and the row `extremes` there, whose `a_timestamptz` is `infinity`. The last row of `data_types` of `notes` has `someday`, `noon` and `0000-00-00 00:00:00` |
| The value panel | `a_json` and `a_jsonb` of `showcase.data_types` of `shop`, `a_json` of `blog` and of `data_types` of `notes` |
| Text all the same | `a_bool` (`tinyint(1)`) and `a_set` of `showcase.data_types` of `blog`, `custom_fields` of `tickets` of `helpdesk`, a `JSON` that MariaDB keeps as `longtext`, and `a_text` of `data_types` of `notes`, which holds JSON |

Prove the commit in the database, not on the screen: a query in a new tab, or from outside:

```sh
docker compose exec -T shop psql -U postgres -d shop -c '…'
docker compose exec -T blog mysql -uroot -pmysql --default-character-set=utf8mb4 blog -e '…'
```

For SQLite, `keep notes.db` at the end of the script, then `sqlite3 -readonly <evidence>/notes.db '…'`.
Prove that nothing is written before **Commit** with a query in a new tab while the change waits. Click the table in the tree to come back to its tab.

`journeys/editing.steps` runs the whole way from a fresh window.

## Gotchas

- A journey that commits changes the servers until the next `docker compose up -d --wait`. `journeys/editing.steps` fails on a second run, as the address it edits is no longer there. The SQLite file is a copy of the run's own, so it starts the same each time.
- While a list is open it covers the window: a `click` or `rightclick` on anything but its values fails, as that thing is not what the press goes to. `key escape` closes the list first, which leaves the cell as it was.
- `see` finds the values of an open list and the days of an open calendar, but not what a text field or the editor of the value panel holds: prove those with a `shot`.
- The calendar stays open on **Previous month** and **Next month**, and on a click on the day the field already has. It closes on another day, which it writes, and for `key enter` or `key space` on the day it shows, which stays.
- On an empty, `NULL` or `DEFAULT` cell, `click Choose a Date` shows today in the field and leaves the calendar open. `key enter` takes today, and a click on another day takes that one. `key escape`, a second click on the button or a press outside empties the field again, and the cell is then left as it was when the edit ends, with no change counted.
- The keys of the calendar stay on its days: `key pagedown` and `key pageup` show another month, and `key tab` does not take them to **Previous month** or **Next month**, which are for the pointer.
- A press outside the calendar closes it and leaves the field open, with the keyboard in it.
- **Set NULL** is in the menu of a cell of every editor.
- After a refusal of text that is not JSON, by `click Apply` as by `key cmd+enter`, the keyboard is in the editor of the panel, with the caret where the text stops being JSON: `type` goes on there, and `key escape` or `click Cancel` leaves.
- While the panel holds typed text that is not JSON, `key enter` on another cell, **Set NULL** on another cell, **Add Row**, **Duplicate Row**, **Delete Row**, **Restore Row** and a click on a header do nothing but show `Not JSON at`. With typed text that is JSON they apply it first, so `see 1 change` follows. **Set NULL** on the cell the panel edits drops the text.
- A click on **Value** in the bar under the rows closes the panel and drops its text, as **Close Value** does.
- A read of the rows that starts ends an edit of the panel in which nothing was typed, and leaves the keyboard where it is, as in the filter field after `key enter` there. **Reload** is disabled once something was typed.
- After the panel's text is applied, by **Apply** as by **Set NULL** on another cell, **Add Row**, **Duplicate Row**, **Delete Row** or a click on a header, the keyboard is in the rows: `key up` and `key down` move the cell chosen.
- **Apply** on text that was not typed in ends the edit without a change and without a check, also on a value that is not JSON, as `{not json` of `notes`. Type into it first to see `Not JSON at`.
- In a list, `key down` on the last value and `key up` on the first stay there, and `key enter` then takes the value the cell has, which is no change.
- A tab of `notes` shows the path of the run's copy of the database, under the temporary folder of this machine. Run with `TMPDIR=/tmp` for pictures that are posted.
- Two `click` steps are not a double click: open an editor with `key enter`, or with `rightclick` and `menu Edit`.
- The value panel opens narrower than the rows: a cell far to the right may no longer show once it is open.
- The first row of `showcase.data_types` shows a timestamp in the zone of the session, so `a_timestamptz` of `shop` reads `2024-02-29 04:45:10+00`.
- `click <cell>` chooses the cell. `shiftclick <cell>` chooses from the last click to it, `cmdclick <cell>` adds one, and `key shift+down` takes the row below. `key cmd+a` with no cell being edited chooses every cell that is loaded.
- `key cmd+a` inside a cell being edited chooses its text, which `type` then replaces.
- `click DEFAULT` goes to the first `DEFAULT` of the window, which is the first column of the newest row. Another cell of a new row is clicked by its place: `where` on a cell above it, then `clickat`.
- After **Commit** the rows are read again from the first, so a new row with a high key is not in the window. `gone 1 change` is the wait, and a query is the proof.
- Where an item must not be there, as on `warehouse` or `showcase.no_primary_key`, it is absent and not disabled, so `refused` fails. Write the menu with `items`, then `closemenu`.
- Non-ASCII text needs `--default-character-set=utf8mb4` in the `mysql` client, which prints `?` without it.
- Columns that must be unique: `categories` and `customers` of `shop`, `slug` of `posts` of `blog`. `addresses` of `shop` and `comments` of `blog` have none.
