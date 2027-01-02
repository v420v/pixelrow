# AGENTS.md

Guidance for coding agents working in this repository.

PixelRow is a desktop database client written in Go on [MyGo](https://github.com/egoist/mygo), a native UI toolkit. The README says what it is for. The documents that describe what it does for its users are pages of the website, under `website/src/content/docs/docs`.

## Commands

```sh
go tool mygo dev            # run the app, reloading as the code changes
go tool mygo build          # package the app into build/
nix build                   # the same app as a package of the flake, in result/
go build ./... && go vet ./...
go tool mygo generate       # write locales/catalog_gen.go again, after a change to a catalog
gofmt -l .                  # must print nothing
go run gotest.tools/gotestsum@latest --format testdox ./...  # read the tests as the specification
docker compose up -d --wait # databases to connect to, put back to the data of dev/db
go run ./dev/screenshots    # draw the pictures of the README and of the website again, from those databases
go run ./dev/verify -out build/evidence/<name> <steps>  # drive the app through a script of steps against those databases, and keep pictures and files as evidence
dev/evidence/post.sh <number> build/evidence/<name>  # post that evidence to the pull request's one comment of evidence, with its pictures
dev/bench/bench.sh <apps>   # measure how PixelRow and other database clients start, for the benchmarks of the README (macOS)
go run ./dev/bench/chart <dev/bench/results.tsv  # draw docs/benchmarks.svg and its dark one from what bench.sh printed
dev/bench/result.sh <pid>   # measure an app that shows the result of a query, run in it by hand: its memory, and the processor time of scrolling it
npm --prefix website ci             # once, and after a change to its package-lock.json
npm --prefix website run dev        # read the website and the documents at localhost:4321, redrawn as they change
npm --prefix website run check      # the types of its scripts and pages
npm --prefix website run build      # write the site to website/dist, as CI does
```

`flake.nix` names the modules of `go.sum` by their hash, so a change to `go.sum` needs a new one: set `vendorHash` to `lib.fakeHash`, run `nix build`, and write the hash it prints. Its version is that of `mygo.json`.

`dev/pixelrow/config.toml` has the connections to those databases. To use it, run `chmod 600` on the file, then start the app with `XDG_CONFIG_HOME="$PWD/dev" XDG_DATA_HOME="$PWD/dev"`, so that connections made in the app land in `dev/pixelrow/connections.toml`. Their passwords go to the keychain under a service of their own, `PixelRow (<that path>)`, so a dev run never touches the secrets of the user's connections.

Every `docker compose up -d` drops what the servers hold and fills them again from `dev/db`, so anything done to them by hand is gone after the next one. The data must be the same on every run, so write it without `random()`, `now()` or anything else that changes. The schema `showcase` of the connection shop, and the database `showcase` of the connection blog, hold what is awkward to show: every type, NULLs, long values, names that need quoting, a table without a key, an empty one, a wide one and one of many rows. Add a case there when a change is about one.

The app reads its connections from `$XDG_CONFIG_HOME/pixelrow/config.toml`, or `~/.config/pixelrow/config.toml`, and from `$XDG_DATA_HOME/pixelrow/connections.toml`, or `~/.local/share/pixelrow/connections.toml`, where it saves those made in the app. The passwords of the latter are in the macOS keychain, the Windows Credential Manager, or the keyring of a Linux desktop, as items of the service `PixelRow`. Beside `connections.toml` is `tabs.json`, where the app keeps the open tabs and the text of their queries as it quits, `groups.json`, where it keeps which groups of the sidebar are folded, and `queries.json`, where it writes the queries the user saved by name. These files and items are the user's own and hold real passwords, so do not edit them or print what they hold, and do not run `security` or `secret-tool` on those items. The same goes for `~/.pgpass` and `~/.my.cnf`, which a connection without a password reads: a test sets `HOME` to a folder of its own, and a run of `dev/verify` has one. A dev run of the app itself reads them as the app does, for `rides` and `ledger`, which have no password.

## Rules of this repository

How the code itself is written, its names, comments, errors, goroutines and tests, is in the coding conventions. Read them before writing code: @docs/coding-conventions.md

- **Rules that can be checked automatically are written as tests.** They live in `internal/rules`. Today they check which packages may import which, where the code may run or exit a program, that every catalog has all the messages of the English one, that both READMEs have the same headings, and that the variables `flake.nix` links values into are in the code. If a test could have caught a mistake, add a case for it there, with a failure message that says what to write instead. CI (`.github/workflows/ci.yml`) runs these tests on every pull request, along with the build, `go vet`, `gofmt`, the race detector, and a check that `catalog_gen.go` is up to date.
- **Tests need no database.** The `_test.go` files of the repository run on what they build themselves, so `go test ./...` works without one. Check a change against the databases of `compose.yaml` with a temporary test (`go test ./internal/<pkg>/ -run <Name>`), then delete the file before finishing.
- **Comments state intent.** Write a comment for what the code cannot say: a reason, a contract with the caller, a threading rule, what a zero value means. Do not restate a name or a body ("load loads the tables"). English, concise, one sentence per line.
- **A change a user sees is verified before it is called done.** An agent that did not write the change drives the app through it as a user would, with `dev/verify` against the databases of `compose.yaml`, and looks at the pictures it wrote. How to launch, drive and what counts as proof is in `.agents/skills/verify-pixelrow/SKILL.md`, and how each feature is reached in its `features`: read both first, and change the file of a feature in the change that alters how it is reached. The pull request says under "How it was checked" what was driven, what it showed and what was not driven. Its pictures are posted to the pull request as a comment with `dev/evidence`, to a bucket anyone can read, whose keys are in `~/.config/pixelrow-dev/.env`: that file is the user's, so do not read it or print what it holds. A person reads that evidence first, and the diff where the evidence leaves a doubt.
- **A change is reviewed before it is called done.** Once the checks pass, have an agent that did not write the change review the diff alone (`/code-review` in Claude Code), fix what is plainly a mistake, and report the rest as a list for the user to decide. The review reads the comments of the diff too, and judges each by the test in the coding conventions. A comment that fails it is a plain mistake, so delete it or cut it down to the sentence that passes.
- **An issue says what to build and when it is done, before work on it starts.** Its body has the area, then `Already there`, `Design` and `Done when`, and the label `ready` once a person has read them. The pull request that closes it answers its done-when list item by item under "How it was checked". Read how each section is written before writing or changing an issue: `docs/issues.md`
- **Branches start from `main`.** One branch per piece of work, named `feat/…`, `fix/…`, `docs/…`. Never stack a branch on another that is not merged.
- **Commit messages follow `.gitmessage`**: `<prefix>: <what the commit does>` in lower case within 72 characters, then bullets when one line is not enough. Commit and push only when asked.
- **A release is a tag.** Set `version` in `mygo.json`, merge that, and push the tag `v<version>` of the commit. `.github/workflows/release.yml` then builds the app for macOS, Windows and Linux and puts the files in a draft of a GitHub release, which a person reads and publishes. A tag that is not the version of `mygo.json` fails the run. The app is signed ad hoc and not notarized, so the workflow starts the notes of a release with how to open it.
- **Text the user reads is written in English**, in the app, the README and error messages. `README.ja.md` is the README in Japanese, and the one file that is not. An error says what is wrong and what to do about it. How that text is written, its voice, its words and its formatting, is in the writing guide: read it before writing or changing any: @docs/writing.md
- **The documents say what the app does now.** A change to what a user sees or writes, such as a key of the config file, a menu, a shortcut or a limit, changes the page of `website/src/content/docs/docs` that describes it, in the same change. A page names a button as the English catalog does, and says nothing the code or a test does not bear out.
- **What a screen says comes from the catalogs**, not from a string in the code. Add the message to `locales/en.json` with a description for translators, its translation to every other catalog there, run `go tool mygo generate`, and say it with the function that writes (`locales.SidebarReload()`). Commit `catalog_gen.go` with the catalogs. A count is a plural of the catalog (`{count, plural, one {# row} other {# rows}}`), not a word with an s put to it in the code. The errors made with `fmt.Errorf` and `errors.New`, in `internal/app` as in `internal/config`, `internal/driver` and `internal/tools`, stay in English, as do the words of SQL the screens show (`NULL`, `DEFAULT`, `DDL`).
- **The README is the introduction** for someone who has not used the app, so it stays short. Update it when what the app is for changes, or something it names does, such as the kinds of database. A detail of a feature or of the config file does not go in it, but in the documents of the website. Its pictures, `docs/query.png` and `docs/spaces.png`, are drawn by `dev/screenshots`, never by hand. The second is an animated one. Run it when a change shows in them. It draws the app's own view in memory and clicks through it, so it opens no window, and what it does is in its `main.go`. Its benchmarks are what `dev/bench/bench.sh` printed, kept in `dev/bench/results.tsv`, and for an open result what `dev/bench/result.sh` printed, kept in `dev/bench/results-query.tsv` with the rows each app read, with the machine, the versions and the day it ran, never numbers written by hand: run it again when a release changes how the app starts, and draw `docs/benchmarks.svg` again with `dev/bench/chart`, which also writes the copies the website serves. The website reads the two files of results as it is built, in `website/src/scripts/benchmarks.ts`, which also holds the machine and the day: change that line with the one of the README. Make the same change to `README.ja.md`, section for section, so that the two say the same.

## Architecture

```
cmd/pixelrow      main: wires the drivers, the dialogs and the window to app.New
dev               the tools of the repository: the data of the test databases, the pictures, the benchmarks, verify, which drives the app from a script, and evidence, which posts what verify kept
internal/app      every screen, and the state behind them
internal/config   reads and checks the config file, and reads and writes connections.toml
internal/driver   the interface a database is used through, with postgres/ (CockroachDB too), mysql/ (MariaDB and TiDB too), sqlite/ and redis/ implementing it, and sqltext/ reading the text of a query for those that speak SQL
internal/tools    the programs the app runs: pg_dump, pg_restore, mysqldump, psql, mysql, sqlite3 and ssh, and the credential stores (security on macOS, advapi32 on Windows, secret-tool on Linux)
internal/migrate  reads the connections other database clients saved (DBeaver, Sequel Ace, TablePlus), for the screens to import
internal/rules    the rules of this file that a program can check, as tests of the repository itself
locales           what the screens say, a JSON catalog per language, and the Go functions generated from them
```

`internal/app` knows a database only as `driver.Driver` and `driver.Conn`. What differs between one database and another belongs in the driver, behind that interface, not in a `switch` on the kind in the screens. A new kind of database is a new package under `internal/driver`, an entry in the map in `main.go`, and where they apply a logo in `internal/app/logos` and its tools in `internal/tools`.

### The UI

MyGo is an immediate-mode toolkit. `App.View` runs on the main thread for every frame and builds the whole window from the state in the structs. Nothing is kept between frames but that state.

- Whatever blocks (a query, a connection, a program) runs in a goroutine, and hands its result back through the `update` function passed down from `main.go`, which runs it on the main thread and redraws. State the views read is written nowhere else. `connections.mu` guards the few fields that goroutines read directly.
- Each thing that talks to a database has a session of its own, so that none waits for another. The tree of a connection (`browser`) has one, and so does each tab (`QueryPane`).
- `App` owns the tabs and passes callbacks (`onTable`, `onDump`, …) to the sidebar, which knows nothing of tabs.
- Looks come from `theme.go` (colors, shared sizes) and `icons.go`. Use the theme's colors, so that light and dark both work.
- The diagrams are painted, not built from elements, and draw only what is in view, so that a schema of thousands of tables stays fast. Keep that property when changing them.

Before using a MyGo API, read it in the pinned source: `go list -m -f '{{.Dir}}' github.com/egoist/mygo`. `.agents/skills/mygo-maintenance/SKILL.md` holds the rules of the toolkit on lifetimes, identity and threads; read it before a change to the UI that is more than a small one.

### The icon

`resources/icon.png` is the icon of the app. It is rendered from the SVG beside it, never edited by hand: `magick -background none resources/icon.svg resources/icon.png`. Everything in `resources` ships with the app.

### The website

`website` is the home page of the app and its documents, built with [Astro](https://astro.build) and [Starlight](https://starlight.astro.build) into `website/dist`: static files with nothing fetched from elsewhere, so that any static host serves that folder as it is. Its text is in English, and says only what the app does. Node is needed for the website alone, never to build or test the app.

- `src/pages/index.astro` is the home page, with `src/styles/home.css` and `src/scripts/home.ts`. It names its files by relative paths, so that it also works under a folder of a host. Its buttons to download link to the files of the release of `version` in `mygo.json`, so a site built between a change of that version and the release being published links to files that are not there yet. Its blocks show parts of `shots/query.png`, `colors-1.png` and `diagram.png`, placed by the numbers in their `style`, and its strips the sidebars of `shots/colors-*.png` with the lines of `SpaceColors.astro`: look at them again when `dev/screenshots` draws those pictures differently.
- `src/content/docs/docs` holds the documents, a Markdown file for each page, served under `/docs/`. Their order in the sidebar is in `astro.config.mjs`, and their colors, which are those of the home page, in `src/styles/docs.css`. A page links to another by a relative path (`../spaces/`), and shows a picture of `public/shots` by its path from the file. A page that shows a component of `src/components` is an `.mdx` file: the page of the spaces shows `SpaceSwipe.astro`, the window going from one space to the other, and `SpaceColors.astro`, a space taking the colors that lines of the config file give it.
- `public` is served as it is. The pictures in `public/shots` and the film in `public/film` are made by `dev/screenshots`, never by hand. Change it together with what shows them: `home.ts` plays the film, and `index.astro` and `SpaceSwipe.astro` lay out the frames of the slide as `shots/slide.json` lists them, which `slide.ts` plays. `SpaceColors.astro` writes the lines of `spaceColors` in its `main.go` beside the pictures drawn with them. `public/icon.svg` is the icon of the app, and `public/logos` holds copies of `docs/logos`, as the folder is served alone. `public/card.jpg` is the card a link to the site shows where it is shared, drawn from `card/card.html` and never edited by hand: `website/card/draw.sh` draws it again with Chrome, after a change to that page, to the icon or to `shots/table.png`. The pages name the card only in a build that was given `SITE_URL`, as it is fetched by its whole address.

`src/scripts/slide.ts` plays the frames as the sidebar going from one space to the other and back, on the home page and in the documents. A frame is only the parts of the window that differ from the picture of one of the two spaces, which lies under it. The film is the app being used, written by `dev/screenshots/film.go` as the parts of the window that changed, with where the pointer and the camera are at each moment, which `home.ts` draws on a canvas: its text is as sharp as the pictures are, which a video of the same size would not keep.

The site is served from the root of its host. To serve it from a folder, build with `BASE_PATH=/folder`, and with `SITE_URL` set to the address of the host for a sitemap.

### Programs the app runs

Dumps and SQL files go through the databases' own programs, and SSH tunnels through the system's `ssh`. `tools.Find` looks for them beyond `PATH`, as a desktop app does not get a shell's, and the `[tools]` table of the config file places them by hand.

`ssh` cannot be given a passphrase, so it is told to ask a program for one, and that program is the app itself. `main` calls `tools.Askpass()` first, which answers and ends when the app was started for that. Nothing that opens a window or prints may come before that call.

### Safety

- A connection with `readonly = true` must not be written to. The sessions the drivers open enforce it, and a driver whose database cannot hold a session to reading, as Redis and TiDB cannot, refuses to open one, but the external programs do not know of it, so anything that runs one has to check `ReadOnly` itself.
- `config.toml` is read only with permissions 0600 when it holds a password or passphrase, and `connections.toml` always.
- A password file, `~/.pgpass`, `~/.my.cnf` or the one `password_file` names, is read only for a connection without a password, and a password of it is never used while the group or others have any access to the file. Its password goes to the driver and to the programs alike, and is never saved. The drivers read it behind `driver.PasswordFiler`, and the programs of MySQL start with `--no-defaults`, so that no file outranks what the app hands them, and those of PostgreSQL with a `passfile` that is not there when the app found no password.
- Only the user opening a connection connects to it. Nothing else the app does on its own may, so a tab kept from the last run reads nothing until the user connects it.
