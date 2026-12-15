# Changelog

## X.X.X - YYYY-MM-DD

## 0.1.1 - 2026-12-16
- Changed: macOS builds target Apple Silicon only and require macOS 15 or newer.

## 0.1.0 - 2026-12-16
- Added: Build a review bundle and paste-ready prompt from a pull request URL or `owner/repo#N` ref.
- Added: The `--build-dir` and `--bundle-dir` flags print the bundle folder, with or without rebuilding.
- Added: Clone lookup from `roots` and `[repos]` config, checked by the `doctor` command.
- Added: Bundles collect metadata, CI, linked issues, threads, conventions, changed files, and diffs.
- Added: Re-reviews add `inter-diff.patch`, keep `review.md`, and prune all but the newest five bundles.
- Added: Embedded review skill, extracted on first use.
