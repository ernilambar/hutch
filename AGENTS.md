# AGENTS.md

## Overview

This repository contains a Go command line tool that turns a GitHub pull
request into a local review bundle and an agent-ready prompt. It shells out
only to `gh` and `git`; its dependencies are
`spf13/cobra` and `BurntSushi/toml`.

## Setup

Requirements: Go 1.27 or newer, GNU Make, `git` 2.40 or newer, and `gh` 2.50
or newer (run `gh auth login` before working with real pull requests).

```bash
go mod download
make build
```

## Commands

```bash
make build
make test
make lint
gofmt -w .
go build ./...
npx @nilambar/flatlog@3.4.0
npx @nilambar/flatlog@3.4.0 validate
npx prettier@3 --write "**/*.md"
```

- `make build` writes `./bin/hutch`.
- `make test` runs `go test -race ./...`.
- `make lint` runs the gofmt check, `go vet`, `golangci-lint`, and the
  repository gates for root-level Go files and `os/exec`.
- `gofmt -w .` formats; `go build ./...` type-checks every package.
- `CHANGELOG.md` is managed with `npx @nilambar/flatlog@3.4.0`; see
  [Changelog](#changelog).

## Changelog

- Add entries with `npx @nilambar/flatlog@3.4.0 bullet "<Prefix>: <Text>"` only under
  an existing unreleased block (`## X.X.X - YYYY-MM-DD`). Bullets start with
  `Added:`, `Changed:`, or `Fixed:` followed by a capitalized word; wrap
  lowercase names in backticks.
- Run `npx @nilambar/flatlog@3.4.0 next` only when there is no unreleased block and
  entries need to be added; it creates the unreleased block that `bullet` uses.
  Do not run it preemptively.
- An unreleased block, even an empty one, makes
  `npx @nilambar/flatlog@3.4.0 validate <version>` fail. Never leave one in place
  while a release is being tagged or published.
- Run `npx @nilambar/flatlog@3.4.0 validate` after changelog edits.

## Conventions

- **The app name lives in one place.** `internal/app` holds every name-derived
  value; build command names, paths, refs, and messages from its constants.
- **Every external command goes through `internal/run`.** `os/exec` is
  forbidden elsewhere; extend the allowlist in that package instead. Fetched
  pull request text is untrusted: write it to bundle files, never pass it to a
  shell.
- **Respect the repository boundary.** Only `git fetch` may write refs and
  objects, and only `git update-ref -d` may delete stale refs under the
  private ref namespace; nothing may write inside a working tree. Bundles are
  written atomically, and existing `review.md` and `notes.md` files are
  carried over on rebuild.
- **Exit codes are typed.** Return errors from `internal/exit`; only
  `cmd/hutch/main.go` calls `os.Exit`.
- **Paths follow XDG with overrides.** Use `internal/config` (`$HUTCH_HOME`,
  then `$XDG_CONFIG_HOME`/`$XDG_DATA_HOME`, then `$HOME`); never
  `os.UserConfigDir` or `os.UserCacheDir`. Place tests next to the code, fake
  `gh` through `run.Fake` with `testdata/` JSON, and use real `git` fixtures in
  `t.TempDir()`.

## Quality gate

Run these from the repository root and require exit code 0 from each before
declaring a task complete:

```bash
gofmt -l .
make lint
make test
make build
npx @nilambar/flatlog@3.4.0 validate
npx prettier@3 --check "**/*.md"
```

`gofmt -l .` must print nothing. Do not claim completion while any step fails.
