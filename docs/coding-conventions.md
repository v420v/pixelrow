# Coding conventions

How the Go code of PixelRow is written.
`gofmt` and `go vet` settle what they can, and this is about the rest.
How to work in the repository, its branches, commits and architecture, is in [AGENTS.md](../AGENTS.md).

Where the code and this file disagree, one of them is wrong: fix it in the same change.

## Go

- **Formatted and vetted.** `gofmt -l .` prints nothing, and `go build ./... && go vet ./...` passes.
- **The Go of `go.mod`.** Use what the language and its library have now, not what older code did by hand: `slices` and `maps`, `cmp.Or`, `errors.AsType`, `for range n`, `sync.WaitGroup.Go`, and `any` rather than `interface{}`.
- **The standard library first.** A new dependency needs a reason that a few lines of code do not answer.
- **Imports in three groups**, each apart by a blank line: the standard library, other modules, this module.

## Names

- **Short, and a word where one will do**: `conn`, `result`, `browser`. A name is exported only when another package uses it.
- **A receiver is one letter of its type**, the same in every method: `p *QueryPane`, `c *conn`, `r *results`.
- **No `Get`.** What reports a state is named as the state: `busy()`, `alive()`, `unsaved()`.
- **A constant is named for what it means**, and its comment gives the unit and the reason: `tablePage`, `maxRows`, `tunnelStartLimit`.
- **A file is named for what it holds**, one screen or one concern: `query.go`, `sidebar.go`, `tunnel.go`.

## Comments

A comment says what the code cannot: a reason, a contract with the caller, a threading rule, what a zero value means.
It does not restate a name or a body.

```go
// Bad: says what the name says.
// load loads the tables.

// Bad: the first sentence says what the name and the signature say.
// within reports whether path is inside one of dirs.
// Each of dirs ends with a slash, so that "internal/app/" does not match "internal/application".

// Good: only what the caller must know.
// Each of dirs ends with a slash, so that "internal/app/" does not match "internal/application".
```

To judge a comment, delete it.
If a reader who has the code would now decide something wrongly, or would have to look something up, the comment stays.
If not, it goes.

A comment fails that test when it does any of these.

- **It says what the name and the code already say.** This is often the first sentence of a comment whose second sentence is the useful one. Keep the second.
- **It would fit above any similar function.** A sentence that could be pasted elsewhere unchanged says nothing about this place.
- **It was written to fill a slot.** Not every function, field or constant needs a comment. Most need none.
- **It speaks to the reviewer of the change, not to the reader of the code.** What was fixed, added or asked for belongs in the commit message.

- English, concise, one sentence per line.
- The comment of an exported name starts with the name. An unexported name needs no such sentence.
- A field has a comment when its zero value, its unit or its owner is not plain: `// closing is set when the connection is to be closed once the running query ends.`
- A mutex says what it guards: `// mu guards confs, tools and tunnels, which connections being opened read off the UI thread.`
- A shortcut taken on purpose says so and names its limit, so that it reads as a choice and not as a mistake. It is a plain sentence, with no marker word such as `ponytail:` or `shortcut:` before it.

## Errors

- **Returned, never panicked.** `log.Fatal` is for `main` and the tools under `dev`.
- **Wrapped with `%w`** when context is added (`fmt.Errorf("commit: %w", err)`), and told apart with `errors.Is` and `errors.AsType`, never by their text.
- **A message says what is wrong and what to do about it**, in lower case and without a period at its end, with the user's own values in `%q`:
  `space %q has an invalid color %q: write it as #rgb or #rrggbb`.
- **In English**, not from the catalogs: an error is searched for and reported as it is.
- **What a database says is a `*driver.Error`**, and a canceled query matches `errors.Is(err, context.Canceled)`, whichever driver it came from.

## Contexts and goroutines

- **`ctx` comes first** in whatever can block, and the caller sets how long it may take.
- **Nothing blocks the UI thread.** A query, a connection or a program runs in a goroutine and hands its result back through `update`.
- **State the views read is written on the UI thread alone.** What a goroutine must read directly is behind a mutex that names it.
- **A goroutine has an end**: a context that is canceled, a channel that is closed, or work that finishes.

## Packages

- **`internal/app` knows a database as `driver.Driver` and `driver.Conn`.** What differs from one database to another goes behind that interface, not in a `switch` on the kind.
- **Programs are run through `internal/tools`**, and whatever runs one checks `ReadOnly` itself.
- **A zero value means something**, and the comment says what: `""` for none, `nil` for not there, `0` for the default.

## The UI

- **A view builds from state and changes nothing outside it.** It can run several times for one event, so what has an effect goes in a handler such as `OnClick`.
- **Colors and sizes come from `theme.go`**, so that light and dark both work.
- **What a screen says comes from the catalogs** of `locales`, and a count is a plural there.
- **Only what is in view is built or painted.** A table of many rows, or a schema of thousands of tables, costs what the window shows of it, and a cell draws no more of a value than its column shows.

## Tests

- **Tables of cases.** A test is a slice of cases run with `t.Run`, and the names of the cases read as the specification of the app.
- **A case name is a sentence a user of the app would agree to**, with a subject and a verb, in the present tense: `"sorts NULL after every value"`, not `"NULL after every value"` or `"down"`.
- **The name alone states the rule.** A reader does not need the fields to know what is promised.
- **Write the name before the case.** One rule per case.
- **Fields are named, never positional**, and a case sets only the fields its rule is about. Leave the rest at their zero values.
- **A top-level test is named for a feature the user sees** (`TestSorting`), not for the function it calls (`TestOrdered`). Group the rules of a feature with nested `t.Run` when it helps.
- **A change that adds or alters behavior adds or alters the case that states it.**
- **A rule written in prose in AGENTS.md, such as those under Safety, has a case that states it.**
- **The standard `testing` package alone**, with no assertion library. Compare with `reflect.DeepEqual` or `slices.Equal`, and report as `got … want …`.
- **No server and no network.** A test runs on what it builds itself. The screens are driven in memory with `ui.NewTester`.
- **A check that needs the databases of `compose.yaml` is temporary**: write it, run it, and delete it before finishing.
- **A helper has a comment** as any function has, and calls `t.Helper()` when it fails the test itself.
