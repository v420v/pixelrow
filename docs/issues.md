# Issues

How an issue is written so that whoever takes it, a person or an agent, can build it without asking.
An issue that is only a title and an area is a wish.
It becomes work once it has a design and a list that says when it is done.

How the code is written is in the [coding conventions](coding-conventions.md), and how the text a user reads is written in the [writing guide](writing.md).

## The shape

```markdown
Area: Schemas and Objects

Do this together with #157 in one pull request.

## Already there

## Design

## Done when

- [ ] …
```

- **The first line is the area**, one of: Connections, Database Support, Development, Distribution and Platforms, Interface and Navigation, Operations, Queries and the Editor, Results and Tables, Schemas and Objects.
- **A line on order comes next**, only when there is one: an issue this waits for, or one it shares a pull request with.
- **The three sections follow in this order, under these headings.** `Already there` is left out when the design does not lean on anything that exists.
- **What the reporter wrote stays.** A design is added below it, and their words are not rewritten.

## Already there

What the app does today about this, so that the design can be read without opening the code first.

- **Only what was looked at.** Name the file and the function or constant where it is (`maxRows` in `internal/app/query.go`), and the button as the English catalog spells it.
- **What the databases do, when the design depends on it**, checked against those of `compose.yaml` and not written from memory: the view or the statement that gives the answer, on which server and version, and where one of them does not have it.
- **What was not checked is said to be so**, with the reason: "The `mariadb-dump` program was not on the machine, so MariaDB was not checked with its own."

## Design

What a user sees and does once it is built, then where the work goes in the code. One decision per bullet.

- **Every choice is made here.** The names of buttons and menu items in bold, the keys of the config file with their type, range and default in a table, the keys of a shortcut, the wording of a state that could read as a failure. Whoever builds it decides how, never what.
- **What is left out is named**: "not in this version", "Not part of this", with the issue that covers it when there is one.
- **Each kind of database has an answer.** Say which ones the first version covers, and what the others show: no item, a disabled one, or a message.
- **The edges have an answer too**: an empty list, a failure, a cancel, a `readonly = true` connection, a name that needs quoting, a `NULL`, a server too old for it.
- **The rules of `AGENTS.md` it touches are stated as they apply here**: what runs off the UI thread, what goes behind the driver's interface so that the screens do not switch on the kind, what a read-only connection may not do, that nothing connects on its own.
- **A reason follows a choice that could have gone the other way**, in the same bullet: "The app does not count on its own: on a large table a count is slow and loads the server."

## Done when

A list of checkboxes. The issue is done when each is true, and the pull request that closes it says so item by item under "How it was checked".

- **An item is something that can be seen to be true or false**: what a user does and what the app then shows, with the values written out. "With `status = 'paid'` in the field, filtering by a cell gives `(status = 'paid') AND …`", not "filtering works".
- **One rule per item**, so that one can fail alone.
- **The items come in this order**, and one that does not apply is left out:
  1. What the app does, a rule of the design per item, the edges among them.
  2. The tests that state those rules, and what they run on: "The rules above are cases of tests that run on a driver built in the test."
  3. The data `dev/db` needs for it, with the connection and the schema it goes in.
  4. The check against the databases of `compose.yaml`, naming the servers and marked "(temporary check)".
  5. The messages in `locales/en.json` and `locales/ja.json`, a count as a plural.
  6. The pages of `website/src/content/docs/docs` that change, each with the section and what it now says.
  7. The rule under Safety in `AGENTS.md`, when the change adds one, with a case that states it.
  8. The feature file of `.agents/skills/verify-pixelrow/features` that says how it is reached.
- **What every pull request must pass is not an item**: the build, `go vet`, `gofmt`, the review. The list holds what is particular to this issue.

## The label `ready`

`ready` says that the issue has a design and a done-when list, and that work can start.

- **A person adds it**, after reading the design. An agent that wrote the design leaves the issue without the label and says which choices it made that could have gone the other way.
- **Work starts from an issue that has it.** If the code has moved since the design was written, fix the issue first, in the same words it would have had.
- **A design that turns out wrong while building is changed in the issue**, not only in the pull request, so that the two say the same when it is merged.

## Write one

1. Read the issue and what it links to, and two issues with `ready` that are near it in area. List them with `gh api 'repos/{owner}/{repo}/issues?labels=ready&state=all&per_page=100' --jq '.[] | "\(.number) \(.title)"'`: `gh issue list --label ready` has printed none of them.
2. Read the code it touches and the page of the documents that describes it today. Run what the design depends on against the databases of `compose.yaml`.
3. Write the body to a file outside the repository, and set it with `gh issue edit <number> --body-file <file>`.
4. Read the issue again as the one who will build it. Whatever they would have to ask is missing from the design.
