# Keys: changing the keyboard shortcuts

The `[keys]` table of the config file gives an action of the app another key, several, or none.
The page of the website is `config-file.md`, section `[keys]`, and `shortcuts.md` lists the keys the actions have by themselves.

## Sub-features

- The actions: `new_query`, `reopen_tab`, `close_tab`, `next_tab`, `previous_tab`, `next_space`, `previous_space`, `search`, `reload`, `run`, `run_all`, `commit` and `history`. The one list of them is `actions` in `internal/app/keys.go`.
- A value: one key in quotes, an array of keys, or `[]` for no key. It replaces the keys the action had.
- **Reload** applies a changed table to the tabs that are open too.
- An error in the table leaves the whole file unapplied, and shows in red above the tree as every error of the file does. The tree stays, with the connections of the file before.
- A key of an action is taken from the editors: the editor's own command on it no longer runs.
- **Reopen Closed Tab** shows the first key of `reopen_tab`. A `shot` does not show a menu and `items` lists labels alone, so the key beside the item is seen in the app itself.

## How to get to it (user POV)

1. Click **Open Config File** above the sidebar.
2. Add a `[keys]` table, as `run = "cmd+r"`, and save.
3. Click **Reload**.
4. Press the new key.

## Driving it with dev/verify

The `config` step replaces the whole config file of the run, so the file it names holds the connections too.
Copy `dev/pixelrow/config.toml` beside the script and add the table at its end:

```sh
mkdir -p build/evidence/keys
cp dev/pixelrow/config.toml build/evidence/keys/config.toml
printf '\n[keys]\nrun = "cmd+r"\nhistory = "cmd+d"\n' >>build/evidence/keys/config.toml
```

Then change the key with `config` and **Reload**, and press it with `key`, which reads a key as the table writes one:

```
click Shop
click shop
see shop: Connected
rightclick shop
menu New Query
type SELECT count(*) AS n FROM orders
config build/evidence/keys/config.toml
click Reload
click SQL
key cmd+enter
gone 1 row ·
key cmd+r
see 1 row ·
shot ran The statement ran on cmd+r, and the line cmd+enter opened is under it
key cmd+d
see SELECT count(*) AS n FROM orders
```

`click Reload` leaves the keyboard on the button, so `click SQL` puts it back in the editor before a key is pressed there.

## Gotchas

- A key the table gives an action is one the `key` step can press: the modifiers `cmd`, `shift`, `alt` and `ctrl`, and the keys the section `[keys]` of `config-file.md` lists. `key` also presses a key without a modifier, as `key enter`, which the table refuses.
- The app of a run is built for this system: on macOS `cmd` and `ctrl` are two keys, and on Windows and Linux one.
- What does not happen is proved by what the editor does in its place. With `run = "cmd+r"`, `key cmd+enter` opens a line under the caret, which a `shot` shows, and `gone 1 row ·` holds.
- A key the editor has back: set `history = "cmd+d"`, then a file with `history = "cmd+alt+y"`, **Reload**, `type ab`, `key cmd+d`, `type x`. The editor holds `x`, as ⌘D selected the word. Prove it with a `shot`.
- An error: give the run a file with `history = "cmd+c"`, `click Reload`, and `see cannot have the key`. The keys of the file before still work.
- A key of the menu bar of macOS, as `cmd+q`, is refused by the file. The menu bar itself is not driven.
- What an editor holds is not a text of the window, so a `see` of the query that ran finds it in **History** alone. With no query run yet, **History** says `No query has run on this connection yet.`
