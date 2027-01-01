# ER diagrams

A diagram draws the tables of a schema as boxes, and its foreign keys as lines.

## Sub-features

- The summary: `7 tables · 8 relations`, with a third part for keys that leave the schema: `3 tables · 1 relation · 7 to other schemas`.
- **Reload Diagram**, **Find table**, **All Columns**, **Zoom Out**, **Zoom In**, **Fit Diagram**.

## How to get to it (user POV)

1. Connect and find the schema in the tree.
2. Right-click the schema.
3. Choose **ER Diagram**.

## Driving it with dev/verify

```
rightclickat 80 156
menu ER Diagram
see 7 tables · 8 relations
shot diagram
click All Columns
shot all-columns
```

`journeys/diagram.steps` runs the whole way from a fresh window.

## Gotchas

- The relations of the summary are the lines drawn. A foreign key of a table to itself has no line and is not counted, so `blog` has 9 foreign keys and 8 relations.
- A diagram with a key to another schema is `fact` of `warehouse`. An empty one is `db0` of `cache`: `rightclick db0`, `menu ER Diagram`, `see 0 tables · 0 relations`.

- The diagram is painted, so the names of its tables and columns are not texts of the window: `see posts` waits for nothing the diagram draws. The proof of what it draws is the picture, so look at it.
- The summary is a text, and is there once the diagram is read: wait for it before the first `shot`.
- The schema `blog` is clicked by its place: see [connections.md](connections.md). Every other schema is clicked by its name, as `rightclick showcase`.
