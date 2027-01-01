# Connections and the tree

The sidebar lists the connections of the space in view. Clicking one connects it and opens its tree of schemas and tables.

## Sub-features

- Spaces: the dots at the bottom of the sidebar, **Connections**, **Shop**, **Content**.
- The menu of a connection: **New Query**, **Run SQL File…**, **Refresh**, **Disconnect**, **Edit…**, **Delete…**.
- Spaces by key: **Cmd+Option+→** and **Cmd+Option+←** move one space, and stop at the first and the last. They work with the sidebar hidden.
- The buttons above the list: **Close Tabs**, **Open Config File**, **Reload**, **New Connection**. **Cmd+Shift+R** does what **Reload** does.
- The search field: a click on it, or **Cmd+Shift+F**, which shows a hidden sidebar first.
- The keys of the spaces and of the history do nothing while the keyboard is in a text field that is not an editor, as the search field or the find bar. A key of the tabs pressed there gives the keyboard to the editor of the tab that comes to the front.

## How to get to it (user POV)

1. Click the space the connection is in.
2. Click the connection. Its dot turns green.
3. Click a schema to open it, and a table to see its rows.

## Driving it with dev/verify

```
click Shop
click shop
see shop: Connected
click audit
click public
see customers
```

`see <name>: Connected` is the proof that it connected: the text is the label of the dot.

## Gotchas

- An item of the tree below the window cannot be clicked: `is at (8, 814), outside the window`. Close an open schema above it, or give the window more room with `size 1280 1100`. A point taken for `clickat` at one size is not the same at another.
- A tab belongs to the space it was opened in. After a click on another space the window shows `No query open`, and the tab is back with its space.
- A config file with an error when the run starts lists no connection, and one reloaded with an error keeps the connections already listed. The sidebar reads `The config file could not be read: …`, with what to write instead.
- To drive a key of the config file, write the file beside the script, with the connections it needs, and start the script with `config <path>` and `click Reload`. The same two steps later in a script show what **Reload** does to open tabs.
- The table `notes` of the connection `notes` has its name: `where notebooks`, then `clickat` one row of 28 points below it.

- The window holds the texts of every space, so `see` finds a connection of a space that is not in view, but `click` fails on it with `has no visible area`. Click the space first.
- The first schema of a connection opens by itself. On `shop` that is `audit`. Its tables push the other schemas down but hide none, so closing it with `click audit` is only to keep the tree short in a picture.
- On `blog`, the schema has the connection's name. `click blog` is the connection. The schema is at `rightclickat 80 156` once the connection is the first of its space and open.
