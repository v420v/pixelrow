# Editing rows

A table's rows are changed in its tab, and nothing is written until **Commit**.

## Sub-features

- Typing into a cell: <kbd>Enter</kbd> on it, the new value, <kbd>Enter</kbd> again.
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
- `click <cell>` chooses the cell. `shiftclick <cell>` chooses from the last click to it, `cmdclick <cell>` adds one, and `key shift+down` takes the row below. `key cmd+a` with no cell being edited chooses every cell that is loaded.
- `key cmd+a` inside a cell being edited chooses its text, which `type` then replaces.
- `click DEFAULT` goes to the first `DEFAULT` of the window, which is the first column of the newest row. Another cell of a new row is clicked by its place: `where` on a cell above it, then `clickat`.
- After **Commit** the rows are read again from the first, so a new row with a high key is not in the window. `gone 1 change` is the wait, and a query is the proof.
- Where an item must not be there, as on `warehouse` or `showcase.no_primary_key`, it is absent and not disabled, so `refused` fails. Write the menu with `items`, then `closemenu`.
- Non-ASCII text needs `--default-character-set=utf8mb4` in the `mysql` client, which prints `?` without it.
- Columns that must be unique: `categories` and `customers` of `shop`, `slug` of `posts` of `blog`. `addresses` of `shop` and `comments` of `blog` have none.
