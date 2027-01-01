# Find and replace

The editor of a query has a bar that finds a text and replaces it.

## Sub-features

- **Cmd+F** opens the bar over the top right corner of the editor, with the focus in its field. The matches are tinted, and the bar counts them: `1 of 2`, or `No results`.
- **Enter** goes to the next match, **Shift+Enter** to the one before, as the buttons **Next Match** and **Previous Match** do.
- The toggles in the field: **Match Case** (`Aa`), **Match Whole Word** (`ab`), **Use Regular Expression** (`.*`), **Find in Selection** (`[ ]`).
- **Cmd+Option+F** opens the bar with the field of the replacement, which **Toggle Replace** shows and hides. **Replace** changes the match selected, **Replace All** every match.
- **Escape** in a field closes the bar, and the focus is the editor's again.
- The filter field of a table has no bar.

## How to get to it (user POV)

1. Open a query and type a text.
2. Press Cmd+F and type what to find.
3. Press Cmd+Option+F, click the second field, type the replacement, and click **Replace All**.

## Driving it with dev/verify

```
rightclick shop
menu New Query
type SELECT id, name FROM customers;\nSELECT name FROM products
key escape
key cmd+f
type name
see 1 of 2
key enter
see 2 of 2
key escape
key cmd+alt+f
click Replace with
type email
click Replace All
see No results
shot replaced Both names are email now
```

`journeys/find.steps` runs the whole way from a fresh window.

## Gotchas

- What the editor holds is not a text of the window, so a replacement is proved by a `shot`, or by running the text and reading the result.
- The keys open the bar only while the editor has the focus. With the focus in a field of the bar, **Cmd+Option+F** does nothing: press `key escape` first, or `click Toggle Replace`.
- `click Replace with` puts the focus in the field of the replacement. The bar itself is also labelled `Find`, so `click Find` lands on the bar and not in the field of the query: go back to it with `clickat` on the field.
- After `key escape` the last match stays selected, so `key cmd+enter` runs that selection alone. Press `key end` first to run the statement.
- `key cmd+enter` in a field of the bar runs the query. It does not replace every match.
- An editor narrower than 560 points shows no count, and one narrower than 360 only the fields, **Toggle Replace** and **Close**: `size 1280 800` or wider keeps the whole bar beside the sidebar.
- An expression that is not valid reads `Invalid` where the count is, and the field has a red border.
- `click Replace` is the button that replaces one match, as the toggle is named **Toggle Replace**.
- `key tab` in the field of the query goes to the toggles, not to the field of the replacement.
- After **Replace All** the bar counts `No results`, unless the replacement holds what was looked for.
- `key cmd+z` after the bar is closed undoes every replacement of **Replace All** at once.
