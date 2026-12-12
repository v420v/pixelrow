---
title: Introduction
description: What PixelRow is, and where to find documentation for each part of it.
---

PixelRow is a desktop database client inspired by Spaces in the Arc browser.
Each project gets its own space, which keeps its database connections and tabs together.
Swipe the sidebar to move between projects, and the connections, tabs, and colors change to match.

![PixelRow running a SQL query against a PostgreSQL database](../../../../public/shots/query.png)

It connects to PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQLite, and Redis.

## Where to start

- [Getting started](getting-started/) shows how to build the app and open your first connection.
- [Spaces](spaces/) groups connections by project.
- [Connections](connections/) explains the sidebar and the settings a connection can have.

## What the app does

| To | Read |
| --- | --- |
| Write SQL and read its results | [Running queries](queries/) |
| Browse, filter, and edit the rows of a table | [Browsing and editing rows](tables/) |
| See how the tables in a schema relate to one another | [ER diagrams](diagrams/) |
| Write rows to a file, dump a schema, or run a SQL file | [Exports, dumps, and SQL files](files/) |
| Keep the app from writing to a database | [Read-only connections](read-only/) |
| Reach a database behind a bastion | [SSH tunnels](ssh-tunnels/) |

## Reference

- [Config file](config-file/) lists every key the file accepts.
- [Databases](databases/) explains what differs from one kind of database to another.
- [Keyboard shortcuts](shortcuts/) lists every shortcut.
