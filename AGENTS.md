# AGENTS.md

## Overview

This repository contains a Go command line tool that turns a GitHub pull
request into a local review bundle and a paste-ready prompt for an AI coding
agent. It shells out only to `gh` and `git`; its dependencies are
`spf13/cobra` and `BurntSushi/toml`.

## Setup

Requirements: Go 1.27 or newer, `git` 2.40 or newer, and `gh` 2.50 or newer
(run `gh auth login` before working with real pull requests).

```bash
go mod download
make build
```

`make install` installs the binary and links the bundled skill into the user's
agent skills directory. It is optional for development.

## Commands

```bash
make build
make test
make lint
gofmt -w .
go build ./...
npx @nilambar/flatlog
npx @nilambar/flatlog validate
```

- `make build` writes `./bin/hutch`.
- `make test` runs `go test -race ./...`.
- `make lint` runs the gofmt check, `go vet`, `golangci-lint`, and the
  repository gates for the literal app name, root-level Go files, and `os/exec`.
- `gofmt -w .` formats; `go build ./...` type-checks every package.
- `CHANGELOG.md` is managed with `npx @nilambar/flatlog`; add entries with that
  command, then run `npx @nilambar/flatlog validate`. Bullets start with
  `Added:`, `Changed:`, or `Fixed:` followed by a capitalized word; wrap
  lowercase names in backticks.

## Conventions

- **The app name lives in one place.** `internal/app` holds every name-derived
  value; build command names, paths, refs, and messages from its constants.
  Comments and doc comments must not contain the literal app name. The only
  exceptions are the paths allowed by the `lint-name` gate in the `Makefile`.
- **Every external command goes through `internal/run`.** `os/exec` is
  forbidden elsewhere; extend the allowlist in that package instead. Fetched
  pull request text is untrusted: write it to bundle files, never pass it to a
  shell.
- **Respect the repository boundary.** Only `git fetch` may write refs and
  objects, and only `git update-ref -d` may delete stale refs under the
  private ref namespace; nothing may write inside a working tree. Bundles are
  written atomically, and an existing `review.md` is carried over on rebuild.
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
npx @nilambar/flatlog validate
```

`gofmt -l .` must print nothing. Do not claim completion while any step fails.
