---
name: verify-pixelrow
description: Drive PixelRow as a user would, against the databases of compose.yaml, and keep pictures and files as evidence that a change works. Use after implementing a change that a user sees, before it is called done, and to write the "How it was checked" of a pull request.
---

# Verify PixelRow

`dev/verify` runs a script of steps against the app's own view, drawn in memory, with real databases behind it.
It opens no window, so several can run at once and none takes the screen.
It reads `dev/pixelrow/config.toml` alone: never the user's own connections, tabs or keychain.

Verify a change you did not write where you can. The one who wrote it tends to drive the path that works.

## Launch

```sh
docker compose up -d --wait
```

This drops what the servers hold and fills them again from `dev/db`, so every run starts from the same data.
It is ready when the command returns: `--wait` waits for the seeds too.
There is no app to start: each run of `dev/verify` starts its own and ends it.

## Doctor

```sh
docker compose ps --format '{{.Service}} {{.Status}}'
go build ./... && go run ./dev/verify -out build/evidence/doctor .agents/skills/verify-pixelrow/journeys/table.steps
```

Every server is `Up`, the seeds have exited, and the run ends with `wrote build/evidence/doctor/report.md` and exit status 0.
If the run fails on a step that waits, the databases are not up.
The compose project is named `pixelrow` in every checkout, so a second checkout shares these containers: `up` there fills them again, and `down` there stops them for both. Look at `docker compose ps` before `up`, to know whether they were yours to stop.

## Drive

Write the steps of a journey to a file, one on a line, and run it. Keep the file in the folder of its evidence, so that a reader has both:

```sh
go run ./dev/verify -out build/evidence/<branch>/<journey> build/evidence/<branch>/<journey>/journey.steps
```

A run removes what an earlier run wrote to its folder, and leaves what else is kept there, as the script.

`go run ./dev/verify -h` lists the steps. The ones used most:

| Step | What it does |
| --- | --- |
| `click <text>`, `rightclick <text>` | Clicks what shows that text or has it as its label, such as **Export** |
| `menu <item>` | Chooses an item of the open menu, spelled as the English catalog spells it, `…` included |
| `type <text>`, `key cmd+enter` | Types into what has the focus, and presses keys |
| `see <part>`, `gone <part>`, `wait <text>` | Waits up to 20 seconds for the window to show it, and fails if it does not |
| `shot <name>`, `texts <name>`, `clipboard <name>` | Writes the window, its texts, or what was copied, to the evidence |
| `items <name>` | Writes the items of the open menu. A `shot` does not show a menu |
| `refused <step>` | Passes only if the app refuses a `click`, `rightclick` or `menu`: an item that is disabled, or a menu that a disabled button did not open |
| `forget` | Empties the clipboard, so that the next `clipboard` is what one action copied |
| `saveas <name>` | Makes the next save dialog answer with that file of the evidence |
| `choose <path>` | Makes the next dialog that opens a file answer with that file |

- Name things by their text. A button with an icon alone is named by its tooltip, as `locales/en.json` has it.
- End every action with a `see` of what it should cause. A `shot` right after a `click` may be of the window before the database answered.
- `see` a text that only the new state has. With a second tab or an open tree, `see tables ·` is true already from the one before: write the whole of it, as `see 9 tables · 0 relations`.
- The window has the texts of the tab in front alone, so a click on a button of a tab goes to that tab.
- `click` goes to the first thing with that text. Where two share it, as the schema `blog` of the connection `blog`, use `where <text>` on something beside it to find the place, then `clickat <x> <y>`. Say why in a `#` line.
- A connection is in its space. Click the space first: `click Shop`, `click Content`, or `click Connections` for those that name none.
- A line that starts with `#` goes into the report as prose. Write what the steps under it prove, as a sentence a user would agree to.
- When a step fails, the run stops, and `failed.png`, `failed.txt` and the error say what the window showed and what the menu had. Read them before changing the script.

The journeys in `journeys/` run as they are, and are where to copy the first steps of a new one from.

## Evidence

A run writes to its `-out` folder, under `build/evidence/`, which git ignores:

- `report.md`: every step and what it wrote, with the pictures in place. This is what a person reads.
- a `.png` for each `shot`, a `.txt` for each `texts` and `clipboard`, and the files of `saveas`.

What counts as proof:

- **The user's path.** Reach the feature as a user does, through the tree, a menu or a key. A test that calls the function is not this.
- **The action and its result.** A `shot` before and one after, or a `see` of the text that only the result shows.
- **The side effect, not only the screen.** After an export, read the file. After an edit is committed, ask the database, with a query in the app or with `docker compose exec`. After a copy, read the `clipboard` file.
- **What must not happen.** For a read-only connection, or a disabled item, show that the action is refused: `refused` for a click or a menu that must not go through, and `forget` then `clipboard` for a copy that must not happen. In an open menu, `refused` fails on an item that is not there, so a misspelled one is not read as a refusal. Where a disabled button opened no menu, any item is refused, so say in a `#` line which button it was, and add a `shot` that shows it dimmed. Never end a script with a step meant to fail, as its status would read as a failure.
- **Both states where looks changed.** Run once with `dark` as the first step.

Look at every picture yourself with the Read tool before reporting. A run that passed says the texts were there, not that the screen looks right.

For a pull request, put in **How it was checked**: each journey's sentence, whether it passed, and the pictures that show the change.
State what was not driven, and why.

## Cleanup

```sh
docker compose down
```

Stop only what you started. If the databases were up before you came, leave them up.
`dev/verify` removes its own temporary folder and ends its own app.
Never delete `build/evidence/`: it is what the run was for.

## Limits

- The window is drawn in memory. The real window, the system's dialogs, the keychain and the menu bar are not driven. A change to those needs the app itself: `XDG_CONFIG_HOME="$PWD/dev" XDG_DATA_HOME="$PWD/dev" go tool mygo dev`.
- The dialogs of the system are answered by `saveas` and `choose`, and canceled without them. **Open Config File** opens nothing: the report says which file the app asked to open.
- A name given to `shot`, `texts`, `clipboard`, `items` or `saveas` is a file of the evidence, and each is written once in a run.
- The programs the app runs (`pg_dump`, `mysqldump`, `psql`, `mysql`, `sqlite3`, `ssh`) are the ones of this machine. One that is missing fails the step that needs it.
- macOS alone was tried.

## The feature map

`features/` has a file for each feature: how a user reaches it, how to drive it, and what proves it.
Read the file of the feature before driving it, and drive every way in that it lists, not the handiest one.
When a change adds a way in, a button or a gotcha, change the file in the same change.
