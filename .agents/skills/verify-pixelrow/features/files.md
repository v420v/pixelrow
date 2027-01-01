# Export and files

**Export**, under a result, writes its rows to a file.

## Sub-features

- **Export as CSV…**, **Export as JSON…**.
- The message once it is done: `Exported 500 rows to customers.csv`.

## How to get to it (user POV)

1. Open a table or run a query.
2. Click **Export** and choose a format.
3. Choose where to save the file.

## Driving it with dev/verify

```
saveas customers.csv
click Export
menu Export as CSV…
see Exported 500 rows to customers.csv
```

The file is in the evidence folder. Read it: the first line is the names of the columns.

## Gotchas

- Without `saveas` before it, the dialog is canceled and nothing is written.
- An export reads every row of the table, not only the page in view, so the count is the table's.
- The dumps and **Run SQL File…** run the databases' own programs, and are not mapped yet.
