# Activity: the sessions of a server

The **Activity** tab lists the sessions on a connection's server, and stops one from the menu of its row.

## Sub-features

- The columns: **ID**, **User**, **Database**, **State**, **Time**, **Statement**. `PixelRow` beside an ID marks a session the app opened.
- **Reload Activity**, the button of the tab's bar, reads the list again. Nothing else does, but choosing **Activity** again.
- The menu of a row: **Cancel Query**, **Terminate Session**. Each opens a dialog with **Cancel** and a button of the item's name.
- The line under the list: `3 sessions`, or the database's error after it refused.
- A read-only connection: both items disabled, and `This connection is read-only, so it can't stop a session.` in the bar.

## How to get to it (user POV)

1. Click the connection, so that it connects.
2. Right-click the connection and choose **Activity**.

`shop` and `warehouse` (PostgreSQL), `blog` (MySQL) and `helpdesk` (MariaDB) have the item. `ledger`, `rides`, `notes` and `cache` do not.

## Driving it with dev/verify

A statement that runs long in another tab is what there is to list and to stop:

```
click Shop
click shop
see shop: Connected
rightclick shop
menu New Query
type SELECT pg_sleep(45)
key cmd+enter
see Running
rightclick shop
menu Activity
see SELECT pg_sleep(45)
rightclick SELECT pg_sleep(45)
menu Cancel Query
see Cancel the query of session
click Cancel Query
gone SELECT pg_sleep(45)
click Query 1
see canceling statement due to user request
```

`journeys/activity.steps` runs this way from a fresh window.

What proves it:

- Listed: `see` the text of the statement, which only the tab of Activity has as a text. The editor of the query tab holds it too, but what a field holds is no text of the window.
- Canceled: the statement `gone` from the list, then `click Query 1` and `see` the database's error there. Run the query again in that tab with `key cmd+enter` and `see Running` to show that its session stayed.
- Terminated: the same, with `menu Terminate Session` and `click Terminate Session`. The tab of the query then shows `terminating connection due to administrator command` on PostgreSQL, and `invalid connection` on MySQL and MariaDB.
- **Cancel** in the dialog: `click Cancel`, `gone Cancel the query of session`, and the statement still `see`n after `click Reload Activity`.
- Read-only: on `warehouse`, `see This connection is read-only`, then `rightclick active`, `refused menu Cancel Query`, `refused menu Terminate Session`, `closemenu`.
- No item: `rightclick ledger`, `items <name>`, `closemenu`, and read the file. `refused menu Activity` fails there, as it does on an item that is not in the menu.
- Refused by the database: connect as a user without the privilege. `dev/pixelrow/config.toml` has none, so make the role from outside and give the run a config file with a connection of it (`config <path>`, `click Reload`). The error shows in the line under the list: `ERROR: permission denied to terminate process`.

## Gotchas

- The menu of a connection has **Activity** only once the connection is open: `see <name>: Connected` first.
- `click Cancel Query` and `click Terminate Session` are the buttons of the dialog. The items of the menu are chosen with `menu`.
- `click Reload` is the button above the sidebar, which reads the config file. The tab's is `click Reload Activity`.
- `rightclick postgres` does not find a row: name the statement, or a state as `active`, which the session that reads the list always has on PostgreSQL.
- The session that reads the list is in the list, with its own statement (`SELECT pid, usename, …` or `SELECT ID, USER, …`) and the time `0:00`. So `gone 0:` never passes, and the count is one more than the sessions opened otherwise.
- On PostgreSQL a session that waits keeps its last statement in the list. The tab of a query whose statement was canceled shows `-- ping` there, the app's own check that the session is alive.
- MySQL ends `SELECT SLEEP(45)` without an error when it is stopped: the tab shows a row with `1`. `SELECT 1 FROM posts WHERE SLEEP(45)` ends with `Query execution was interrupted`. MariaDB gives the error for both.
- The list is read again about a third of a second after a session was stopped. End the action with `gone <statement>`, not with a `shot`.
- The ids change with every run, so `see` the texts around them: `see Cancel the query of session`.
- The databases are shared by every checkout. Stop only the sessions the run opened, which are those marked `PixelRow`.
