## What this does

<!-- What changes for the user, and why. Link the issue it closes: Closes #123 -->

## How it was checked

<!-- What you ran or clicked through, and on which databases. -->

## Checklist

- [ ] `go build ./... && go vet ./...` passes, and `gofmt -l .` prints nothing
- [ ] The README and `README.ja.md` say the same as the app, if what users see changed
- [ ] New text of the screens is in every catalog of `locales`, with `catalog_gen.go` generated again
- [ ] `docs/query.png` and `docs/diagram.png` are drawn again with `go run ./dev/screenshots`, if the change shows in them
