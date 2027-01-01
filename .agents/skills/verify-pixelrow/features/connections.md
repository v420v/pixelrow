# Connections and the tree

The sidebar lists the connections of the space in view. Clicking one connects it and opens its tree of schemas and tables.

## Sub-features

- Spaces: the dots at the bottom of the sidebar, **Connections**, **Shop**, **Content**.
- The menu of a connection: **New Query**, **Run SQL File…**, **Refresh**, **Disconnect**, **Edit…**, **Delete…**.
- The buttons above the list: **Close Tabs**, **Open Config File**, **Reload**, **New Connection**.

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

- The window holds the texts of every space, so `see` finds a connection of a space that is not in view, but `click` fails on it with `has no visible area`. Click the space first.
- The first schema of a connection opens by itself. On `shop` that is `audit`. Its tables push the other schemas down but hide none, so closing it with `click audit` is only to keep the tree short in a picture.
- On `blog`, the schema has the connection's name. `click blog` is the connection. The schema is at `rightclickat 80 156` once the connection is the first of its space and open.
