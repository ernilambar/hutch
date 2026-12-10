# Changelog

## 0.1.0 — 2026-12-10

- Add project skeleton: `--help`, `--version`, `prepare` and `prompt` stubs, exit codes, lint and test harness.
- Add config paths and parser (`root`, `repo` directives, comments, `~` expansion) and strict PR, issue and repository ref parsing.
- Add the allowlisted command runner: gh and git only, GET/query-only `api`, per-command timeouts, prompts disabled, recorded fake for tests.
- Add clone resolution (explicit `repo` mappings, XDG `root` scanning, remote matching) and preflight checks (gh 2.50+, git 2.40+, gh auth).
- Add pull request data collection: metadata with state gate, CI checks, linked issues, review threads and conversation; git fetch into dedicated refs, changed files with attributes, patches and repository conventions.
- Add the review bundle writer (classification, size threshold, atomic swap, preserved `review.md`, `latest` symlink) and wire `tern prepare` end to end.
- Add the embedded `tern-review` skill and `tern prompt`, which prepares the bundle and prints the terminal plus agent prompt blocks.
- Document install, configuration, commands, bundle layout, agent usage and exit codes for the first release.
