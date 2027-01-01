# Rows of a table

Clicking a table in the tree opens a tab with its rows, a page at a time.

## Sub-features

- The line under the rows: how many there are and how long they took, as `100+ rows · 53 ms`. The `+` says there are more to scroll to.
- **Export**, and the panel of a cell's value, at the right of that line.

## How to get to it (user POV)

1. Connect and open the schema.
2. Click the table.

## Driving it with dev/verify

```
click customers
see 100+ rows ·
shot table
```

`journeys/table.steps` runs the whole way from a fresh window.

## Gotchas

- The next page loads once a row within 20 of the last is in view: `scroll 4000 <a cell's text>`, then `see 200+ rows ·`. `key pagedown` after a click on a cell moves about 25 rows.
- With a second tab open, `see 100+ rows ·` is true already from the one before. `see Close <connection> <table>`, the label of the new tab's close button, waits for the tab itself.
- `click` names the whole of a text, so the line under the rows is not clicked by `100+ rows ·`.

- The rows are there once the line shows `rows ·`. Before that a `shot` is of an empty tab.
- A table of 100 rows or fewer shows its count without the `+`.
- The time in the line changes from run to run, so `see` the part before it.
