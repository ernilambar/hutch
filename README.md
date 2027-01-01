# Hutch

Turn a GitHub pull request into a local review bundle and an agent-ready
prompt.

[![Latest release](https://img.shields.io/github/v/release/ernilambar/hutch?label=release&color=blue)](https://github.com/ernilambar/hutch/releases/latest)
[![CI status](https://img.shields.io/github/actions/workflow/status/ernilambar/hutch/ci.yml?branch=main&label=CI)](https://github.com/ernilambar/hutch/actions/workflows/ci.yml)
[![Supported platforms](https://img.shields.io/badge/platform-macOS%2015%2B%20%7C%20Linux-blue)](#requirements)
[![License](https://img.shields.io/github/license/ernilambar/hutch?label=license&color=blue)](LICENSE)

Hutch does the mechanical work: it finds your local clone, fetches the pull
request without touching the working tree, and collects metadata, CI, linked
issues, discussion, conventions and the diff into a bundle. The agent does the
judgment.

## Requirements

- macOS 15+ (Apple Silicon) or Linux (`x86_64`, `arm64`)
- `git` 2.40+
- `gh` 2.50.0+, authenticated with `gh auth login`

Hutch never writes to the pull request, its issues, or your working tree. The
only repository writes are `git fetch` objects and `refs/hutch/...` refs, which
are deleted when old bundles are pruned.

## Install

macOS (Apple Silicon), via [Homebrew](https://github.com/ernilambar/homebrew-tap):

```bash
brew install ernilambar/tap/hutch
```

Linux: download the binary from
[GitHub Releases](https://github.com/ernilambar/hutch/releases) and put it on
your `PATH`.

From source: `make build` (Go 1.27+, GNU Make).

Then [configure](#configuration) at least one root or repository and run
`hutch doctor`. The review skill is embedded in the binary and extracted on
first use.

## Usage

```bash
hutch https://github.com/owner/repo/pull/123   # build bundle, print prompt
hutch owner/repo#123                           # short form
hutch --build-dir <ref>                        # build, print bundle folder only
hutch --bundle-dir <ref>                       # print existing bundle folder, no rebuild
hutch doctor                                   # check the setup
hutch prune --dry-run                          # list bundles unchanged for 30 days
hutch prune [--older-than 30d]                 # remove them and their refs
```

Run from any directory. URL suffixes (`/files`, `?query`, `#fragment`) are
ignored; owner and repo are lowercased.

The prompt is one block to paste into any agent that can read files and run
`git`:

```
Review PR https://github.com/owner/repo/pull/123. Follow /path/to/hutch-review/SKILL.md.
Bundle: /path/to/bundle
Start with summary.md. Save the review to review.md and maintainer notes to notes.md in the bundle.
```

A sandboxed agent needs read access to the clone and write access to the
bundle. Open the bundle in an editor with `code "$(hutch --bundle-dir <ref>)"`.

Or have the agent run `hutch` itself:

```
Run `hutch owner/repo#123` and follow the prompt it prints to review the pull request.
```

The agent reads the skill and bundle from that prompt and saves `review.md` and
`notes.md` in the bundle. On a closed or merged pull request `hutch` exits 3 and writes no
bundle; the agent reports the error instead of reviewing.

## Configuration

Config: `${XDG_CONFIG_HOME:-~/.config}/hutch/config.toml`, or
`$HUTCH_HOME/config.toml`. Data (bundles, skill): `${XDG_DATA_HOME:-~/.local/share}/hutch`,
or `$HUTCH_HOME/data`.

```toml
# Folders scanned for clones, one level deep, then two
roots = ["~/code", "~/work"]

# Explicit mappings, checked first; may use any remote host or SSH alias
[repos]
"myorg/api" = "~/code/api"
```

At least one root or mapping is required; otherwise `hutch <ref>` exits 4 and
`doctor` fails. Lookup order is an explicit `[repos]` mapping, then scanning
`roots`.
Scanning matches any `github.com` fetch remote (SSH or HTTPS), follows symlinks,
and takes the first match in `roots` order. Shallow clones are rejected.

The clone needs a fetch remote for the pull request's repository, so a clone of
a fork needs an `upstream` remote for the parent. A `[repos]` key is the pull
request's repository, not the fork.

`hutch doctor` checks tool versions, `gh` auth, config parsing, roots and
mappings, the data directory, and the extracted skill. It creates missing data
and skill directories and exits 2 on any failure.

## Bundle

Written to `<data>/reviews/<owner>/<repo>/pr-<N>/<sha12>/`, with
`pr-<N>/latest` pointing at the newest:

| File                          | Contents                                                                                                                           |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `summary.md`                  | Overview: state, head and base commits, CI, linked issues, size, reviews, unresolved threads, changed files (up to 40)             |
| `meta.json`                   | Machine-readable state, head, base, merge base, clone path, re-review fields                                                       |
| `pr.md`                       | Title, body, labels, mergeability, reviews                                                                                         |
| `ci.md`                       | Checks that are not passing, with links; passing checks by workflow                                                                |
| `issue-<owner>+<repo>-<n>.md` | Each linked issue with comments                                                                                                    |
| `threads.md`                  | Comments, reviews, inline threads                                                                                                  |
| `conventions.md`              | Guides (`AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, PR template) from the base branch, with a heading index; tool configs by path |
| `files.txt`                   | Changed files by class, with line counts                                                                                           |
| `diff.patch`                  | Full diff, small pull requests only                                                                                                |
| `manifests.patch`             | Dependency manifest diffs, only when a manifest changed                                                                            |
| `inter-diff.patch`            | Diff since the previous reviewed head, limited to the pull request's files                                                         |
| `review.md`                   | Written by the agent; kept across rebuilds                                                                                         |
| `notes.md`                    | Maintainer-only notes written by the agent; kept across rebuilds                                                                   |

Each run rebuilds the bundle atomically, carrying over `review.md` and
`notes.md`. It then prunes that pull request: the newest five bundles, the
current head, `latest`, and the newest bundles with `review.md` and `notes.md`
are kept.

### Cleanup

Bundles of pull requests you never prepare again stay until you remove them.
`hutch prune` deletes pull request folders unchanged for longer than
`--older-than` (default `30d`), including `review.md` and `notes.md`, and their
refs in the clone. Run `hutch prune --dry-run` first to list them.

Fetched commits live in the clone under `refs/hutch/pr/<N>/<sha12>` and
`refs/hutch/base/<branch>`. To clean up by hand, delete the folder, then the
refs in the clone named by `clone_path` in `meta.json`:

```bash
rm -rf <data>/reviews/<owner>/<repo>/pr-<N>
git -C <clone> for-each-ref --format='%(refname)' refs/hutch/pr/<N>/ |
  xargs -n1 git -C <clone> update-ref -d
```

PR and issue text is untrusted: it is only written to files, never passed to a
shell. Markdown and text files carrying it start with an untrusted-data note;
patches and `meta.json` are covered by the skill's untrusted-data rule.

## Exit codes

| Code | Meaning                                                                 |
| ---- | ----------------------------------------------------------------------- |
| 0    | Success                                                                 |
| 1    | Invalid arguments, ref, or local state (including shallow clone)        |
| 2    | `gh`/`git` missing, outdated, or unauthenticated; `doctor` check failed |
| 3    | Pull request merged or closed; nothing written                          |
| 4    | No local clone found                                                    |
| 5    | Unexpected `gh`, `git`, or filesystem failure                           |

Messages go to stderr; `--build-dir` and `--bundle-dir` print only the folder
on stdout.

## License

[MIT](LICENSE) © [Nilambar Sharma](https://www.nilambar.net)
