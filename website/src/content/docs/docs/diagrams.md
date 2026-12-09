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

## Summary

The summary of the diagram counts its tables and its relations.
A foreign key to a table in another schema has no line, and is counted separately as **to other schemas**.

**Reload Diagram** reads the schema again, lays the tables out again, and fits the diagram in the window.

Redis has no tables or foreign keys to draw, so its diagram is empty.
