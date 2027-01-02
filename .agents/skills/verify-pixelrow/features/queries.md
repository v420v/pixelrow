# Queries

A query tab has an editor, and shows the result of the statement the caret is in.

## Sub-features

- Running: **Cmd+Enter** runs the statement under the caret.
- The line under the result: `1 row · 32 ms`.
- The results of **Run All**: a tab for each, **Result 1**, **Result 2**, whose line has the time of its own statement, or on PostgreSQL and CockroachDB that of the whole run. In a run of several statements, the one that failed has its time beside its error, and a statement run alone has its error alone. **History** has the time of the whole run.
- An error: the result shows what the database said, and the editor underlines the word where the database placed it.
- **History**: the button of the toolbar, or **Cmd+Shift+Y**, which opens and closes it.
- **Saved**: the button of the toolbar beside **History**, which lists the queries saved by name for the connection. **Save Query…** at its top asks for a name, and the menu of a row has **Rename…** and **Delete…**.
- The tabs: **Cmd+W** closes the tab in front unless it is pinned, and **Cmd+Shift+]** and **Cmd+Shift+[**, or **Ctrl+Tab** and **Ctrl+Shift+Tab**, go to the next and the previous tab of the pane.
- A notification: a query that ran for `notify_after` seconds, 10 unless the config file says another number, is told to the system as it ends while the app is not in front.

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

A query saved, chosen in another tab, renamed and deleted:

```
rightclick shop
menu New Query
type SELECT count(*) AS n FROM orders
key escape
click Saved
click Save Query…
type Order count
click Save
click Saved
see Order count
shot saved The query is in Saved under its name, with its first line
keep queries.json
click Saved
rightclick shop
menu New Query
click Saved
click Order count
shot chosen The second tab of shop has the text of the saved query, and no result
click Saved
rightclick Order count
menu Rename…
key cmd+a
type Orders in May
click Rename
click Saved
see Orders in May
shot renamed The saved query has its new name
rightclick Orders in May
menu Delete…
see Delete Orders in May?
shot asking The app asks before it deletes
click Delete
click Saved
see No query is saved for this connection yet
shot deleted The list is empty again
```

## Gotchas

- `dev/verify` has no system to notify and is never in front: `report.md` has a line for each notification the app sent, ``the app sent the notification `shop`: `Query finished in 2 s` ``, and none where it sent none. Lower the limit with a `config` step, of a file with `notify_after = 1` above the connections, and a `click Reload`, rather than wait ten seconds. A `see` waits 20 seconds at most, so keep `pg_sleep` under that.
- The notification as the system shows it, that none shows while the app is in front, and the click that brings the tab back are seen in the built app alone.
- `SELECT pg_sleep(2), 1/0` fails before it sleeps, so it is no query that fails late. One that sleeps and then fails is a block: `DO $$ BEGIN PERFORM pg_sleep(2); RAISE EXCEPTION 'late'; END $$`.
- The underline of an error is painted, so no text of the window says it is there: a `shot` is the proof, and one after an edit or a run that succeeds shows it gone.
- PostgreSQL places most errors, CockroachDB (`ledger`) syntax errors alone, and MySQL, MariaDB, TiDB and SQLite none. `SELECT 1/0` has no place anywhere.
- **Run** sends the statement the caret is in. After `type` the caret is at the end, in the last statement: `key up` moves it to a line above. `key cmd+shift+enter` runs every statement.
- The times of a run differ from one run to the next, so `see` cannot name one whole. On `blog`, give each statement a sleep of its own length, as `SELECT SLEEP(1); SELECT SLEEP(2)`, and `see 1 row · 1.` and `see 1 row · 2.` in the tab of each: a time of a second or more shows as `1.04 s`. Write the times down with `texts`, to add them up against the one of **History**.
- PostgreSQL answers a text of several statements once it has run the last, so on `shop` every result of `SELECT pg_sleep(1); SELECT pg_sleep(2)` shows about `3.0`.

- A count of a thousand or more has a separator: `see 2,500 rows ·`.
- A result keeps 1,000 rows, and says `Showing first 1,000 of 5,000 rows` past that. `SELECT * FROM orders` on `shop` returns 5,000.
- `key escape` before `key cmd+enter` closes the completions, which would otherwise be in the picture.

- The editor has the focus in a new tab, so `type` goes to it. After a click elsewhere it does not.
- The keys of the tabs are `key cmd+w`, `key cmd+shift+]`, `key cmd+shift+[`, `key ctrl+tab` and `key ctrl+shift+tab`. A tab that left the front is `gone` by a text only it has, as its result: the titles of the tabs in the bar all stay in the window.
- `key cmd+shift+y` opens the history, which shows `No query has run on this connection yet` or the queries run. The same key closes it.
- `click Saved` opens the list and the same step closes it. Saving, choosing a query, and choosing an item of a row's menu close it, so a `see` of the list needs a `click Saved` before it. The list is drawn in the window, so a `shot` shows it, and a row's menu is the system's, so `items <name>` writes it.
- The field of the name has the keyboard as its dialog opens, with the caret after the name it suggests: `type` adds to that name, without the spaces a step ends or starts with. `key cmd+a` before `type` replaces it.
- The buttons of the dialogs are `click Save`, `click Replace`, `click Rename`, `click Delete` and `click Cancel`. A saved query named as one of them, or as another text of the window, would take the click: give it a name nothing else shows.
- **Save Query…** is disabled in a new tab, whose editor is empty. `dev/verify` does not refuse a click on a disabled button: the click goes through and opens nothing. The proof is a `shot` after it, with the button dimmed and no dialog.
- `relaunch` keeps the saved queries, and no tab: open a query on the connection again, then `click Saved`. `keep queries.json` copies the file, which is not there before the first save.
- After `click Saved` closes the list, the editor does not have the keyboard: `clickat 700 300` in the editor before the next `type`.
- **Cancel** in the dialog that asks to replace closes the dialog and the list.
- `keep queries.json` is written once in a run, so a state before the last is proved by the first line the list shows under a name.
- After **Edit…** renames a connection it is disconnected, and a tab opened before keeps the old name. Its **Saved** says `The connection <old name> is no longer in the config file`, with **Save Query…** dimmed. Click the connection and open a new query to see the queries that followed it.
- A `queries.json` that is not valid JSON cannot be put in the folder of a run: no step writes that file. The tests of `internal/app` state that rule.
- `type` with `\n` writes several lines. The completions may open while typing: `key escape` closes them.
- A statement that writes on a read-only connection is refused, which is the result to prove there.
