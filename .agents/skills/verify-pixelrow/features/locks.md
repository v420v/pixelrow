# Locks: the lock waits of a server

The **Locks** tab lists the sessions on a connection's server that wait for a lock, each with the session that holds it, and stops the blocking one from the menu of its row.

## Sub-features

- The columns: **Waiting ID**, **Waiting User**, **Waiting Statement**, **Waited**, **Table**, **Lock**, **Blocking ID**, **Blocking User**, **Blocking Statement**. `PixelRow` beside an ID marks a session the app opened.
- **Blocking Statement** shows the state of a session that runs nothing: `idle in transaction` on PostgreSQL, `Sleep` on MySQL and MariaDB.
- **Reload Locks**, the button of the tab's bar, reads the list again. Nothing else does, but choosing **Locks** again.
- The menu of a row: **Cancel Query**, **Terminate Session**, which act on the blocking session. Each opens the dialog of Activity, with **Cancel** and a button of the item's name.
- `No session is waiting for a lock.` in place of the list when nothing waits.
- The line under the list: `1 lock wait`, or the database's error.
- A read-only connection: both items disabled, and `This connection is read-only, so it can't stop a session.` in the bar.

## How to get to it (user POV)

1. Click the connection, so that it connects.
2. Right-click the connection and choose **Locks**, which is below **Activity**.

`shop` and `warehouse` (PostgreSQL), `blog` (MySQL) and `helpdesk` (MariaDB) have the item. `ledger`, `rides`, `notes` and `cache` do not.

## Driving it with dev/verify

A wait is made in two tabs of a query: the first holds a row in a transaction it leaves open, the second updates that row.
**Run All** (`key cmd+shift+enter`) runs both statements of the first tab. `key cmd+enter` would run the one the caret is in, without the `BEGIN`.

```
click Shop
click shop
see shop: Connected
rightclick shop
menu New Query
type BEGIN; UPDATE customers SET notes = notes WHERE id = 1
key cmd+shift+enter
see UPDATE 1
rightclick shop
menu New Query
type UPDATE customers SET notes = notes WHERE id = 1
key cmd+enter
see Running
rightclick shop
menu Locks
see idle in transaction
rightclick idle in transaction
menu Terminate Session
see Terminate session
click Terminate Session
see No session is waiting for a lock.
click Query 2
see UPDATE 1
```

`journeys/locks.steps` runs this way from a fresh window.

On `blog` the row is `UPDATE posts SET id = id WHERE id = 1`, and on `helpdesk` the same of `tickets`. On `blog` the first tab then shows `Query OK, 0 rows affected` and not `UPDATE 1`, the kind is `RECORD X,REC_NOT_GAP`, and the blocking session shows `Sleep`.
A third tab with `ALTER TABLE posts COMMENT = ''` waits for a metadata lock on `blog`, behind both other tabs: `see metadata EXCLUSIVE`. On `helpdesk` that statement waits too, and the tab lists no row for it.

What proves it:

- Listed: `see` the table (`public.customers`), the kind (`transactionid ShareLock`, `RECORD X`) and `idle in transaction` or `Sleep`, which only the tab of Locks has as texts. The statement of the waiting session shows cut to its column, so `see` its start: `see UPDATE customers SET`.
- The wait ended: `see No session is waiting for a lock.`, then `click Query 2` and `see` what the statement that waited ended with.
- Terminated: the first tab, `click Query 1`, then runs nothing more on its session: on `blog`, run its text again and `see invalid connection`.
- **Cancel Query** on a blocking session that runs nothing stops nothing, and the wait stays: the database answers without an error, and the row is still there after the list is read again, so end with `see 1 lock wait`.
- **Cancel** in the dialog: `click Cancel`, `gone Terminate session`, and the row still `see`n after `click Reload Locks`.
- **Reload Locks**: end the wait from the first tab (`click Query 1`, replace its text with `ROLLBACK`, run it), come back with `click Locks`, where the row still shows, then `click Reload Locks` and `see No session is waiting for a lock.`
- Sorted: make two waits some seconds apart, on two rows with two pairs of tabs, and read `texts`: the wait with the longer **Waited** is first.
- Read-only: hold the wait from outside, as `warehouse` writes nothing itself (`docker compose exec -T warehouse psql -U postgres -d warehouse`, with a `BEGIN; UPDATE …;` and a second session that updates the same row). Then `see This connection is read-only`, `rightclick idle in transaction`, `refused menu Cancel Query`, `refused menu Terminate Session`, `closemenu`.
- No item: `rightclick ledger`, `items <name>`, `closemenu`, and read the file. `refused menu Locks` fails there, as it does on an item that is not in the menu.
- Refused by the database: on MySQL, connect as a user without the privilege to read `sys.innodb_lock_waits`. `dev/pixelrow/config.toml` has none, so make the user from outside and give the run a config file with a connection of it (`config <path>`, `click Reload`). The error shows in the line under the list.

## Gotchas

- The menu of a connection has **Locks** only once the connection is open: `see <name>: Connected` first.
- `click Locks` goes to the tab once it is open, and `menu Locks` to the item of the menu. `click Reload Locks` is the button of the tab.
- A row has the two ids as its label, which change with every run. Name a row by a text of it: `rightclick idle in transaction`, `rightclick public.customers`.
- The second tab must be `see Running` before **Locks** is chosen, or the list is read before the wait is there.
- Leave no transaction open at the end of a run: terminate the blocking session, or run `ROLLBACK` in its tab. The run's sessions close with it, which rolls back what they left, but a wait made from outside stays until its sessions end.
- Update a row to the value it has (`SET notes = notes`), so that a run that commits by mistake changes no data of `dev/db`.
- `shop` has `lock_timeout` unset, so a wait lasts until it is ended. `warehouse` ends a statement after 30 seconds (`statement_timeout`), and a wait made from the app with it.
- The databases are shared by every checkout. Stop only the sessions the run opened, which are those marked `PixelRow`.
