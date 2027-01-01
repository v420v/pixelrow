# Queries

A query tab has an editor, and shows the result of the statement the caret is in.

## Sub-features

- Running: **Cmd+Enter** runs the statement under the caret.
- The line under the result: `1 row · 32 ms`.
- An error: the result shows what the database said, and the editor underlines the word where the database placed it.

## How to get to it (user POV)

1. Right-click a connection.
2. Choose **New Query**.
3. Type a statement and press Cmd+Enter.

## Driving it with dev/verify

```
rightclick shop
menu New Query
type SELECT count(*) AS n FROM orders
key cmd+enter
see 1 row ·
```

`texts <name>` after it writes the cells of the result, to read the values from.

## Gotchas

- The underline of an error is painted, so no text of the window says it is there: a `shot` is the proof, and one after an edit or a run that succeeds shows it gone.
- PostgreSQL places most errors, CockroachDB (`ledger`) syntax errors alone, and MySQL, MariaDB, TiDB and SQLite none. `SELECT 1/0` has no place anywhere.
- **Run** sends the statement the caret is in. After `type` the caret is at the end, in the last statement: `key up` moves it to a line above. `key cmd+shift+enter` runs every statement.

- A count of a thousand or more has a separator: `see 2,500 rows ·`.
- A result keeps 1,000 rows, and says `Showing first 1,000 of 5,000 rows` past that. `SELECT * FROM orders` on `shop` returns 5,000.
- `key escape` before `key cmd+enter` closes the completions, which would otherwise be in the picture.

- The editor has the focus in a new tab, so `type` goes to it. After a click elsewhere it does not.
- `type` with `\n` writes several lines. The completions may open while typing: `key escape` closes them.
- A statement that writes on a read-only connection is refused, which is the result to prove there.
