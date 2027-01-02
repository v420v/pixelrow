# Rows of a table

Clicking a table in the tree opens a tab with its rows, a page at a time.

## Sub-features

- The line under the rows: how many there are and how long they took, as `100+ rows · 53 ms`. The `+` says there are more to scroll to.
- **Export**, and the panel of a cell's value, at the right of that line.
- **Structure**, the second of the three views of the tab: the columns, the indexes, the foreign keys and the DDL of the table.
- **Size**, the first section of **Structure** on PostgreSQL, MySQL, MariaDB and TiDB: **Rows**, **Data**, **Indexes** and **Total**, and a column **Size** in the list of indexes.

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

**Structure** is the button labeled `Structure` at the right of the bar of the tab, and **Reload Structure** the one at its left once the view shows:

```
click many_rows
see 100+ rows ·
click Structure
see SIZE
see ~250,000
shot structure
click Reload Structure
see ~250,000
```

What to look for, and where:

| Case | Where | Shows |
| --- | --- | --- |
| The four figures and a size for each index | `showcase.many_rows` of `shop` | **Rows** `~250,000`, and **Total** the sum of **Data** and **Indexes**: about 16.3 MB, 7.1 MB and 23.4 MB |
| A partitioned table | `audit.events` of `shop` | the sums of its partitions, about 1.4 MB in all, and not `0 B` |
| Rows that are not known | `showcase.never_analyzed` of `shop`, made after the seed's `ANALYZE` | **Rows** `—`, and the three sizes |
| A view and a materialized view | `order_totals` and `product_sales` of `shop` | no **Size** for the first, one for the second |
| The primary key of MySQL and MariaDB | `showcase.many_rows` of `blog`, `tickets` of `helpdesk` | `—` in the column **Size** of the primary key, a size for the other indexes |
| No size of an index | `driver_pings` of `rides` | the four figures, and `—` for each index |
| No sizes at all | any table of `ledger`, `notes` and `cache` | no **Size**, and no column **Size** in the list of indexes |
| A read-only connection | any table of `warehouse` | the four figures |

## Gotchas

- The next page loads once a row within 20 of the last is in view: `scroll 4000 <a cell's text>`, then `see 200+ rows ·`. `key pagedown` after a click on a cell moves about 25 rows.
- With a second tab open, `see 100+ rows ·` is true already from the one before. `see Close <connection> <table>`, the label of the new tab's close button, waits for the tab itself.
- `click` names the whole of a text, so the line under the rows is not clicked by `100+ rows ·`.

- The rows are there once the line shows `rows ·`. Before that a `shot` is of an empty tab.
- A table of 100 rows or fewer shows its count without the `+`.
- The time in the line changes from run to run, so `see` the part before it.
- The sizes are what the server has at that moment, and the app runs no `ANALYZE`. For a minute or two after `docker compose up -d --wait`, MySQL gives 16.0 KB for the data and for the indexes of `showcase.many_rows` of `blog`, and TiDB `0 B` and `~0` for every table of `rides`, until each has gathered its statistics. Wait, then **Reload Structure**.
- The heading of the section is the text `SIZE`, and the title of the column `Size`. In **Structure** the text `Data` is both the figure and, before it, the button of the view of the rows, which is the one `click Data` goes to.
- To see the figures grow, add rows from outside the app and commit, then **Reload Structure**: `docker compose exec shop psql -U postgres -d shop -c "INSERT INTO showcase.never_analyzed SELECT n, 'note' FROM generate_series(1000, 90000) n"`. The next `docker compose up -d --wait` puts the table back.
- A MySQL user who may not read `mysql.innodb_index_stats` is made from outside, with `SELECT` on `showcase.*` alone, and needs a connection of its own in a config file of the run: it sees the figures of the table and `—` for each index.
