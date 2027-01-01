---
title: Keyboard shortcuts
description: Every keyboard shortcut in PixelRow.
---

On Windows and Linux, press <kbd>Ctrl</kbd> where this page shows <kbd>⌘</kbd>.

The keys on this page are the defaults.
To change the key of an action, set it in the [`[keys]`](../config-file/#keys) table of the config file. That section lists the actions you can change.

## Anywhere

| Keys | What it does |
| --- | --- |
| <kbd>⌘</kbd><kbd>T</kbd> | Opens a new query on the connection selected in the sidebar |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>T</kbd> | [Reopens the tab closed last](../queries/#reopen-a-closed-tab) |
| <kbd>⌘</kbd><kbd>W</kbd> | Closes the tab in front. A [pinned tab](../queries/#pin-a-tab) stays open |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>]</kbd>, or <kbd>Ctrl</kbd><kbd>Tab</kbd> | Shows the next tab in the pane, and goes from the last tab to the first |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>[</kbd>, or <kbd>Ctrl</kbd><kbd>Shift</kbd><kbd>Tab</kbd> | Shows the previous tab in the pane, and goes from the first tab to the last |
| <kbd>⌘</kbd><kbd>Option</kbd><kbd>→</kbd> | Moves to the next [space](../spaces/) |
| <kbd>⌘</kbd><kbd>Option</kbd><kbd>←</kbd> | Moves to the previous space |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>F</kbd> | Puts the keyboard in the sidebar's [search field](../connections/#search), and shows the sidebar if it is hidden |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>R</kbd> | Reads the config file again, as **Reload** does |

When tabs show [side by side](../queries/#show-tabs-side-by-side), the shortcuts for tabs, for a query, and for a table act on the pane with the focus.

While a text field other than an editor has the keyboard, such as the sidebar's search field, the find bar, or a cell you are editing, the keys for spaces and for **History** go to the field. Click outside the field first.

On macOS, <kbd>⌘</kbd><kbd>Shift</kbd><kbd>W</kbd> closes the window.
On Windows and Linux, <kbd>Option</kbd> is <kbd>Alt</kbd>.

## In a query

| Keys | What it does |
| --- | --- |
| <kbd>⌘</kbd><kbd>Enter</kbd> | Runs the selection, or the statement at the caret |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>Enter</kbd> | Runs every statement in the editor |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>Y</kbd> | Opens or closes [**History**](../queries/#history) |
| <kbd>⌘</kbd><kbd>F</kbd> | Opens the [find bar](../queries/#find-and-replace) |
| <kbd>⌘</kbd><kbd>Option</kbd><kbd>F</kbd>, or <kbd>Ctrl</kbd><kbd>H</kbd> on Windows and Linux | Opens the find bar with the replacement field |
| <kbd>⌘</kbd><kbd>G</kbd>, or <kbd>F3</kbd> on Windows and Linux | Goes to the next match |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>G</kbd>, or <kbd>Shift</kbd><kbd>F3</kbd> on Windows and Linux | Goes to the previous match |

## In a table

| Keys | What it does |
| --- | --- |
| <kbd>⌘</kbd><kbd>Enter</kbd> | Reloads the rows from the beginning |
| <kbd>⌘</kbd><kbd>Enter</kbd>, while the value panel edits a JSON cell | Applies the panel's text to the cell |
| <kbd>Enter</kbd>, in the filter field | Applies the filter |
| <kbd>Shift</kbd><kbd>Enter</kbd>, in the filter field | Starts a new line |
| <kbd>Enter</kbd>, on a cell | Edits the cell |
| <kbd>Enter</kbd>, while editing | Confirms the new value. In the value panel, it starts a new line |
| <kbd>Esc</kbd>, while editing | Cancels the edit. With a calendar open, it closes the calendar first |
| <kbd>⌘</kbd><kbd>S</kbd> | Commits the changes to the table |

## Keys the editor gives up

A key of an action does the action while the keyboard is in an editor, and the editor's own command on that key doesn't run.
With the default keys, the editor gives up these commands:

| Keys | The editor's command |
| --- | --- |
| <kbd>⌘</kbd><kbd>Enter</kbd> | Opens a line below |
| <kbd>⌘</kbd><kbd>Shift</kbd><kbd>Enter</kbd> | Opens a line above |
| <kbd>Ctrl</kbd><kbd>Shift</kbd><kbd>[</kbd> and <kbd>Ctrl</kbd><kbd>Shift</kbd><kbd>]</kbd>, on Windows and Linux | Fold and unfold the lines at the caret |

When you give an action another key in [`[keys]`](../config-file/#keys), the editor gives up its command on that key, and has back the command on the key the action had.

## In any result

| Keys | What it does |
| --- | --- |
| <kbd>⌘</kbd><kbd>C</kbd> | Copies the selected cells |

## Gestures

Swipe the sidebar sideways with two fingers to move to the next or previous [space](../spaces/).
In a [diagram](../diagrams/), scroll with two fingers to pan, and pinch to zoom.
