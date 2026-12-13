# Writing

How to write the text a user reads: the README, the website, the documents, and the messages in the app.
The model is [Zed's documentation](https://zed.dev/docs): short, direct sentences that tell the reader what to do.

This guide does not cover code comments or `AGENTS.md`. For those, see the [coding conventions](coding-conventions.md).

## Rules

- **Address the reader as "you".** Write instructions as commands: "Click **Reload**."
- **Make PixelRow the subject of a fact.** "PixelRow creates the file on first launch."
- **Open a page with one plain sentence that says what the thing is or does.**
- **Use the active voice.** Say who does what.
- **Keep one idea per sentence.** Most sentences have 8 to 20 words. Split a sentence that needs a second "which" or "and".
- **Use the everyday word.** Write "use", "open", "save", "change" and "run". Use possessives and compounds instead of chains of "of": "the table's rows", not "the rows of the table".
- **Put the goal before the action.** "To add a connection, click **+**."
- **Use contractions where they sound natural.** "You can't edit a read-only connection."
- **State limits plainly.** Say what does not work yet, without softening it.
- **Skip the hype.** No "powerful", "seamless", "blazing" or "simply". No exclamation marks.

## Formatting

- **Bold the names of buttons and menu items**, spelled as the English catalog spells them: **Open Config File**, **Reload**. Join menu levels with `>`.
- **Put keys, values, paths, commands and SQL in backticks.** Write `true`, `NULL` and `readonly = true` as code, never as prose.
- **Write shortcuts with `<kbd>`**, macOS first.
- **Introduce an example with a sentence that ends in a colon**, then the code block.
- **Write headings in sentence case.** A heading for a task starts with a verb: "Add a connection".
- **Write steps as a numbered list**, one action per item.
- **Describe a setting in a table**: key, type, meaning. The meaning is a short fragment, with the default at its end.
- **Mark a note as a blockquote** that starts with **Note:** or **Warning:**.

## Before and after

| Before | After |
| --- | --- |
| Connections made there are saved apart from the config file. | PixelRow saves these connections in a separate file. |
| A font your system does not have is not an error: the editors stay in the system's monospaced font. | If the font isn't installed, the editors use the system's monospaced font. |
| Or write one in `config.toml`, which PixelRow creates on first launch with example configurations, and click Reload. | You can also add connections to `config.toml`. PixelRow creates this file on first launch. After you edit it, click **Reload**. |
| Tabs that are already open change when the file is reloaded. | Open tabs update when you click **Reload**. |

## What stays the same

- **Facts.** A rewrite changes how a page reads, not what it says. Every statement still has code or a test behind it.
- **Names.** A button has the name the English catalog gives it.
- **Error messages.** They follow the [coding conventions](coding-conventions.md#errors): lower case, no period, what is wrong and what to do.
- **`README.ja.md`.** It says what `README.md` says, section for section.
