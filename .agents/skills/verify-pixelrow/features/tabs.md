# Tabs: closing and reopening

A tab that was closed comes back with **Reopen Closed Tab**, the last one closed first, up to the last 20 of a run.

## Sub-features

- Closing: the close button of a tab, **Close Tab** in its menu, and **Close Tabs**, the broom above the tree, which closes the tabs of the space in view.
- Reopening: **Reopen Closed Tab**, in the menu of a tab, of the tab bar, and of the room of a space with no tab open, and on Cmd+Shift+T.
- What comes back: a query with its title and text; a table with its condition and view; a diagram with its schema; the pane, the place in the bar and the pin.
- What does not: results, uncommitted edits, the sort order.

## How to get to it (user POV)

1. Close a tab: right-click it and choose **Close Tab**.
2. Press Cmd+Shift+T, or right-click a tab or the tab bar and choose **Reopen Closed Tab**.

## Driving it with dev/verify

```
rightclick shop
menu New Query
type SELECT 1
rightclick shop
menu New Query
rightclick Query 1
menu Close Tab
gone Query 1
key cmd+shift+t
see Query 1
```

From the menu of a tab:

```
rightclick Query 2
menu Reopen Closed Tab
```

The close button of a tab is named `Close <connection> <title>`: `click Close shop Query 1`.

## Gotchas

- The tab bar has no text of its own. Find a tab with `where <title>`, then `rightclickat` a point in the same line, well to the right of the last tab.
- With no closed tab left the item is disabled: `rightclick Query 1`, `refused menu Reopen Closed Tab`, `closemenu`. The shortcut then does nothing: prove it with a `texts` before and after.
- A space with no tab open has no bar: `rightclick No query open`, then `menu Reopen Closed Tab`.
- What an editor holds is not a text of the window. Prove the text of a query that came back with a `shot`.
- A table or a diagram reads again as it comes back only while its connection is open in the tree. To see **Not connected** with **Connect**, right-click the connection and choose **Disconnect** before reopening.
- The tab comes back in its own space: `see` the name of a connection of that space in the tree after reopening from another space.
- **Close Tabs** leaves pinned tabs and tabs with uncommitted edits open, so they are not among what comes back.
- The closed tabs are of one run, and each run of `dev/verify` starts its own app: nothing closed in one run comes back in the next.
