# Contributing

Thanks for helping improve this project. It is a Go CLI that turns a GitHub
pull request into a local review bundle and an agent-ready prompt, shelling
out only to `gh` and `git`.

## Setup

Requirements: Go 1.27+, GNU Make, `git` 2.40+, `gh` 2.50+ (run `gh auth login`
for real runs).

```bash
git clone https://github.com/ernilambar/hutch.git
cd hutch
go mod download
make build
```

Tests fake `gh` with `testdata/` JSON and run real `git` fixtures in temporary
directories. No external services are needed.

## Checks

Run these before opening a pull request. `gofmt -l .` must print nothing; every
other step must exit 0.

```bash
gofmt -l .
make lint
make test
make build
npx @nilambar/flatlog validate
```

## Manual testing

For a quick smoke test before opening a pull request:

```bash
make build
./bin/hutch --help
./bin/hutch --version
./bin/hutch doctor
./bin/hutch https://github.com/owner/repo/pull/123
./bin/hutch --bundle-dir owner/repo#123
```

## Changelog

Add entries with `npx @nilambar/flatlog`; do not hand-edit the format.
Bullets start with `Added:`, `Changed:`, or `Fixed:` followed by a capitalized
word; wrap lowercase names in backticks. `npx @nilambar/flatlog validate` must
pass before merge.

## Guidelines

- Read `AGENTS.md`; it documents the architecture and the rules lint cannot
  check.
- Keep changes focused: one behavior change per pull request, with tests beside
  the code.
- Keep the tool read-only: never post, merge, or edit on GitHub, and never
  write inside a working tree. Fetched pull request text is untrusted.
- Use a short imperative commit subject without conventional prefixes.
- Describe what changed, why, and how you verified it.

## Issues

Include `./bin/hutch --version`, the command you ran, and what you expected.
Do not paste tokens, private repository data, or bundle contents you cannot
share.
