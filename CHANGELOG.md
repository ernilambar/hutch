# Changelog

## 0.1.0 - 2026-12-10
- Added: Project skeleton with help, version, exit codes, and the lint and test harness.
- Added: Config paths and a TOML parser for `roots` and `[repos]`, plus strict pull request and issue refs.
- Added: Allowlisted `gh` and `git` runner with GET-only `api`, timeouts, and a fake runner for tests.
- Added: Clone resolution from `repos` or `roots`, with preflight checks and a `doctor` command.
- Added: Pull request collection: metadata gate, CI, linked issues, threads, refs, changed files, and conventions.
- Added: Atomic review bundles with classification, size limit, kept `review.md`, and `latest`.
- Added: `prepare` writes bundles, and re-reviews add `inter-diff.patch`.
- Added: Bundle metadata records base and merge base; bundle directories and pull request refs use 12-character commits.
- Added: Keep the newest five bundles per pull request and prune old bundles and refs.
- Added: Embedded review skill and `prompt`, which prints the terminal and agent blocks.
- Added: README and 0.1.0 notes for install, config, `owner/repo#N` refs, bundle layout, agent usage, and exit codes.
