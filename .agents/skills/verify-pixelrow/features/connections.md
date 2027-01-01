# Connections and the tree

The sidebar lists the connections of the space in view. Clicking one connects it and opens its tree of schemas and tables.

## Sub-features

- Spaces: the dots at the bottom of the sidebar, **Connections**, **Shop**, **Content**.
- Groups: a row with a folder and the group's name, after the connections of the space that name no group, with its own connections under it. The space **Connections** has the group **Distributed SQL**, of `rides` and `ledger`, after `notes`.
- The form of a connection (**+**, or **Edit…** and **Duplicate…** in the menu of a connection) has the field **Group** beside **Space**.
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

### Groups

```
click Connections
see Distributed SQL
click Distributed SQL
gone ledger:
shot folded The group is folded, and notes still shows
relaunch
click Connections
gone ledger:
keep groups.json
click Search connections, databases and tables
type led
see ledger: Not connected
```

- `click <group>` folds the group, and the same step again unfolds it. The proof of a fold is `gone <connection>:`, the start of the label of that connection's dot, as the name alone may be a part of another text.
- `relaunch` quits the app and starts it again on the files of the run, which is the next launch: the groups folded before it are folded after it, and no tab comes back, as a run keeps none. `keep groups.json` copies the file the app wrote as it quit, which is not there while no group is folded.
- **Reload** is `click Reload`: a folded group stays folded after it. To change the groups themselves, write a config file beside the script, then `config <path>` and `click Reload`.
- The dev config has one group, in one space. Two spaces with a group of the same name, several groups and their order need a config file of the script's own, with the connections of `dev/pixelrow/config.toml` it uses and a `group` on each.
- A search unfolds a group only while the field holds text: `key cmd+a` then `key backspace` in the field empties it, and the group is folded again.
- The field **Group** suggests the groups of the space that the field **Space** names, once a letter of one is typed: `click Group`, `type D`, then a `shot`, as what a field holds is no text of the window. The suggestions are texts: `see Distributed SQL` finds the row of the sidebar too, so prove them with the picture.
- To prove that a folded group closes no connection, open a connection of the group and a table of it first, fold the group, and `see` the tab still showing its rows. Unfold it: the dot still reads `<name>: Connected`.

## Gotchas

- An item of the tree below the window cannot be clicked: `is at (8, 814), outside the window`. Close an open schema above it, or give the window more room with `size 1280 1100`. A point taken for `clickat` at one size is not the same at another.
- A tab belongs to the space it was opened in. After a click on another space the window shows `No query open`, and the tab is back with its space.
- A config file with an error when the run starts lists no connection, and one reloaded with an error keeps the connections already listed. The sidebar reads `The config file could not be read: …`, with what to write instead.
- To drive a key of the config file, write the file beside the script, with the connections it needs, and start the script with `config <path>` and `click Reload`. The same two steps later in a script show what **Reload** does to open tabs.
- The table `notes` of the connection `notes` has its name: `where notebooks`, then `clickat` one row of 28 points below it.

- The window holds the texts of every space, so `see` finds a connection of a space that is not in view, but `click` fails on it with `has no visible area`. Click the space first.
- The first schema of a connection opens by itself. On `shop` that is `audit`. Its tables push the other schemas down but hide none, so closing it with `click audit` is only to keep the tree short in a picture.
- On `blog`, the schema has the connection's name. `click blog` is the connection. The schema is at `rightclickat 80 156` once the connection is the first of its space and open.
