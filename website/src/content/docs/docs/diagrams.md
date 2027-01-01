---
title: ER diagrams
description: Draw the tables of a schema and the foreign keys between them.
---

Right-click a schema in the sidebar and choose **ER Diagram**.
The diagram is built from the schema's foreign keys: each table is a box, and each key is a line between two boxes.
A table is placed to the left of the tables it references.

![The ER diagram of a schema with seven tables, with a line for each foreign key](../../../../public/shots/diagram.png)

## Move around

- Scroll with two fingers to pan.
- Pinch, or turn the mouse wheel, to zoom.
- **Zoom In**, **Zoom Out**, and **Fit Diagram** are in the toolbar. **Fit Diagram** fits the whole diagram in the window.
- **Find table** takes a name and brings that table into view.

A diagram of thousands of tables stays fast, because the app draws only what is in view.
As you zoom out, the boxes drop their columns and then their names, since text too small to read is not drawn.

## Columns

By default, a table shows only its key columns, with a count of the columns it hides.
**All Columns** shows every column of every table.

## Copy a diagram as text

To use a diagram in a document or in another tool, click **Export** in the toolbar:

- **Copy as Mermaid** copies the diagram as a [Mermaid](https://mermaid.js.org) `erDiagram`.
- **Copy as DBML** copies it as [DBML](https://dbml.dbdiagram.io).

The text has every column of every table, with its type and its primary key, whatever **All Columns** shows.
Each foreign key is a relation from its table to the table it references.
A foreign key to a table in another schema is left out, as it has no line in the diagram.

Mermaid reads a column's name and type as one word of ASCII letters, digits and a few signs.
PixelRow writes any other character as `_`, so `timestamp with time zone` becomes `timestamp_with_time_zone`.
DBML keeps names and types as they are, in quotes where it needs them.
DBML can't describe a table without columns, so **Copy as DBML** leaves such a table out.

## Summary

The summary of the diagram counts its tables and its relations.
A foreign key to a table in another schema has no line, and is counted separately as **to other schemas**.

**Reload Diagram** reads the schema again, lays the tables out again, and fits the diagram in the window.

Redis has no tables or foreign keys to draw, so its diagram is empty.
