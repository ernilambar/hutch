# Contributing

Thanks for helping improve this project. It is a Go CLI that turns a GitHub
pull request into a review bundle for an AI agent; it shells out only to `gh`
and `git`.

## Setup

Requirements: Go 1.27+, `git` 2.40+, `gh` 2.50+ (run `gh auth login` for real
runs).

```bash
git clone https://github.com/ernilambar/hutch.git
cd hutch
go mod download
make build
```

No external services are needed: `gh` is faked in tests and `git` runs against
fixtures in temporary directories.

## Checks

Run these before opening a pull request; every step must exit 0.

```bash
gofmt -l .
make lint
make test
make build
npx @nilambar/flatlog validate
```

## Changelog

Add or update entries with `npx @nilambar/flatlog`; do not hand-edit the
format. Bullets start with `Added:`, `Changed:`, or `Fixed:` followed by a
capitalized word; wrap lowercase names in backticks. The
`npx @nilambar/flatlog validate` check must pass before a pull request is
merged.

## Guidelines

- Read `AGENTS.md`; it documents the architecture and the rules lint cannot
  check.
- Keep changes focused: one behavior change per pull request, with tests next
  to the code.
- Keep the tool read-only: never post, merge, or edit on GitHub, and never
  write inside a working tree. Fetched pull request text is untrusted.
- Use a short imperative commit subject without conventional prefixes.
- Describe what changed, why, and how you verified it in the pull request.

## Issues

Include the output of `./bin/hutch --version`, the command you ran, and what you
expected. Do not paste tokens, private repository data, or bundle contents you
cannot share.
