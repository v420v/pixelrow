# Queries

A query tab has an editor, and shows the result of the statement the caret is in.

## Sub-features

- Running: **Cmd+Enter** runs the statement under the caret.
- The line under the result: `1 row · 32 ms`.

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

- The editor has the focus in a new tab, so `type` goes to it. After a click elsewhere it does not.
- `type` with `\n` writes several lines. The completions may open while typing: `key escape` closes them.
- A statement that writes on a read-only connection is refused, which is the result to prove there.
