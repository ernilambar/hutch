# Changelog

## X.X.X - YYYY-MM-DD
- Added: The `--bundle-dir` flag prints the existing bundle folder without rebuilding.
- Added: Project skeleton with help, version, exit codes, and the lint and test harness.
- Added: Config paths and a TOML parser for `roots` and `[repos]`, plus strict pull request and issue refs.
- Added: Allowlisted `gh` and `git` runner with GET-only `api`, timeouts, and a fake runner for tests.
- Added: Clone resolution from `repos` or `roots`, with preflight checks and a `doctor` command.
- Added: Pull request collection: metadata gate, CI, linked issues, threads, refs, changed files, and conventions.
- Added: Atomic review bundles with classification, size limit, kept `review.md`, and `latest`.
- Added: The root command writes bundles, `--path-only` prints only the path, and re-reviews add `inter-diff.patch`.
- Added: Bundle metadata records base and merge base; bundle directories and pull request refs use 12-character commits.
- Added: Keep the newest five bundles per pull request and prune old bundles and refs.
- Added: Embedded review skill and the paste-ready prompt printed by the root command.
- Added: README and 0.1.0 notes for install, config, `owner/repo#N` refs, bundle layout, agent usage, and exit codes.
- Changed: Documentation explains required clone configuration and is agent-neutral.
- Changed: Doctor fails when no clone roots or `[repos]` mappings are configured.
