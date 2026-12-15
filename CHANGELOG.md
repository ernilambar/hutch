# Changelog

## X.X.X - YYYY-MM-DD
- Added: Doctor command checking gh, git, auth, config, data dir, mapped repos and the extracted skill.
- Added: Keep the newest five bundles per pull request and prune old bundles and refs
- Added: Re-review bundles link the prior review and write `inter-diff.patch`
- Changed: Record `base_ref`, `base_oid`, and `merge_base` in `meta.json`; use them in the review skill
- Changed: Key bundle directories and pull request refs with 12-character commits
- Changed: Cancel commands on interrupts and render skill author placeholders
- Changed: Document `owner/repo#N` references and accurate fetch, size, and untrusted-content details
- Changed: Use one `<head>` placeholder in the review skill and say pull request reference in help
- Fixed: Parse renamed and non-ASCII paths with `git diff --numstat -z` and ignore user diff color and prefix config
- Fixed: Recognize partial-clone lines from `git remote -v`
- Fixed: Classify `.github/workflows` files before git attributes and read attributes from the base branch
- Fixed: Scope GraphQL mutation checks to the query document
- Fixed: Exclude lockfiles, generated, and vendored files from `diff.patch`
- Fixed: Report `gh pr checks` errors instead of an empty CI result
- Fixed: Qualify linked issue bundle filenames with owner and repo
- Fixed: Stop `git fetch` from writing `FETCH_HEAD`, tags, or remote-tracking refs
- Fixed: Use the refreshed base branch when retrying a missing head commit
- Fixed: Count cancelled required checks as failing and avoid `path:0` for outdated threads
- Fixed: Match only `github.com` remotes when scanning roots, while allowing host aliases in explicit mappings
- Fixed: Bound timed-out command waits and quote clone paths in prompts
- Fixed: Preserve concurrent `review.md` writes when replacing a bundle
- Fixed: Type config read and parse errors and stop requiring `HOME` when XDG paths are set
- Fixed: Enforce flag-level git and `gh api` allowlists and apply them in the fake runner
- Fixed: Recognize all GitHub closing keywords and full issue URLs
- Fixed: Follow symlinked clones, warn about unreadable roots, and check roots in `doctor`
- Fixed: Tighten docs, composite action, lockfile, and manifest classification
- Fixed: Note when the pull request head moves while checks are being read
- Fixed: Mark `conventions.md` as base-branch guidance without the PR-author note
- Fixed: Reject combined `gh api` short flags, GraphQL mutations in any operation, and abbreviated git pager and output options
- Fixed: Keep interrupted bundle swap backups and unrelated files when pruning
- Fixed: Keep re-review bundles when the previous head cannot be diffed, noting the missing `inter-diff.patch`
- Fixed: Name linked issue files `issue-<owner>+<repo>-<n>.md` so different repositories never collide
- Fixed: Pin rename detection with `-M` so `diff.renames=false` cannot hide renames
- Fixed: Keep recent swap backups during pruning so concurrent runs do not lose `review.md`
- Fixed: Label outdated thread locations taken from the original line
- Fixed: Let a second interrupt stop the process immediately

## 0.1.0 - 2026-12-10
- Added: Project skeleton with help, version, exit codes, and the lint and test harness.
- Added: Config paths and TOML parser for `roots` and `[repos]`, plus strict PR, issue, and repository refs.
- Added: Allowlisted runner for gh and git, GET-only `api`, timeouts, and a fake runner for tests.
- Added: Clone resolution from `repos` mappings or `roots` scanning, with preflight version and auth checks.
- Added: Pull request collection: metadata gate, CI, issues, threads, refs, changed files, conventions.
- Added: Atomic review bundles with classification, size threshold, kept `review.md`, `latest`, working `prepare`.
- Added: Embedded review skill and `prompt`, which prints the terminal and agent blocks.
- Added: README and 0.1.0 notes for install, config, bundle layout, agent usage, and exit codes.
