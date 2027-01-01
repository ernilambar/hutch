# Changelog

## 0.1.4 - 2026-12-29

- Added: Maintainer notes list validated claims and, for bug fixes, sibling defects outside the change.
- Added: Re-review summaries name changed lockfiles, generated, and vendored files left out of `inter-diff.patch`.
- Added: `conventions.md` starts with an index of guide headings by line number.
- Changed: The review skill allows short isolated snippets to settle a claim, logged in `notes.md`.
- Changed: `ci.md` lists checks that are not passing in full and collapses passing checks by workflow.
- Changed: `summary.md` includes the full head commit, base ref, merge base, and up to 40 changed files.
- Changed: `manifests.patch` is written only when a dependency manifest changed.
- Fixed: Re-review `inter-diff.patch` covers only the pull request's files, not changes merged from base.

## 0.1.3 - 2026-12-17

- Added: The `prune` command removes bundles unchanged for longer than `--older-than`, with their refs.
- Changed: `conventions.md` includes prose guides in full and lists tool configs by path only.
- Changed: The verdict label moves from `review.md` to `notes.md`; the posted review ends with a closing sentence.
- Changed: Output and bundle text use GitHub's canonical repository casing.
- Fixed: `doctor` fails when a configured root or mapped repository path is missing or not a directory.
- Fixed: Linked issues include non-closing references such as "Addresses #N" and "Part of #N".
- Fixed: Bundle files show conflicts and merge state separately, with the blocked reason from `reviewDecision`.

## 0.1.2 - 2026-12-16

- Added: The review skill writes maintainer-only notes to `notes.md`, kept across rebuilds with `review.md`.
- Changed: `review.md` holds only the paste-ready review; full reports and prompt-injection alerts go to `notes.md`.
- Changed: Paste-ready reviews follow a direct maintainer voice.

## 0.1.1 - 2026-12-16

- Changed: macOS builds target Apple Silicon only and require macOS 15 or newer.

## 0.1.0 - 2026-12-16

- Added: Build a review bundle and paste-ready prompt from a pull request URL or `owner/repo#N` ref.
- Added: The `--build-dir` and `--bundle-dir` flags print the bundle folder, with or without rebuilding.
- Added: Clone lookup from `roots` and `[repos]` config, checked by the `doctor` command.
- Added: Bundles collect metadata, CI, linked issues, threads, conventions, changed files, and diffs.
- Added: Re-reviews add `inter-diff.patch`, keep `review.md`, and prune all but the newest five bundles.
- Added: Embedded review skill, extracted on first use.
