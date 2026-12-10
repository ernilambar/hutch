# Changelog

## Unreleased

- Add project skeleton: `--help`, `--version`, `prepare` and `prompt` stubs, exit codes, lint and test harness.
- Add config paths and parser (`root`, `repo` directives, comments, `~` expansion) and strict PR, issue and repository ref parsing.
- Add the allowlisted command runner: gh and git only, GET/query-only `api`, per-command timeouts, prompts disabled, recorded fake for tests.
- Add clone resolution (explicit `repo` mappings, XDG `root` scanning, remote matching) and preflight checks (gh 2.50+, git 2.40+, gh auth).
