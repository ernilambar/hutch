# Changelog

## X.X.X - YYYY-MM-DD
- Added: doctor command checking gh, git, auth, config, data dir, mapped repos and the extracted skill.

## 0.1.0 - 2026-12-10
- Added: project skeleton with help, version, exit codes, and the lint and test harness.
- Added: config paths and TOML parser for `roots` and `[repos]`, plus strict PR, issue, and repository refs.
- Added: allowlisted runner for gh and git, GET-only `api`, timeouts, and a fake runner for tests.
- Added: clone resolution from `repo` mappings or `root` scanning, with preflight version and auth checks.
- Added: pull request collection: metadata gate, CI, issues, threads, refs, changed files, conventions.
- Added: atomic review bundles with classification, size threshold, kept `review.md`, `latest`, working `prepare`.
- Added: embedded review skill and `prompt`, which prints the terminal and agent blocks.
- Added: README and 0.1.0 notes for install, config, bundle layout, agent usage, and exit codes.
