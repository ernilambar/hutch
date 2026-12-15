# Hutch

Turn a GitHub pull request into a local review bundle and a paste-ready prompt for any AI agent.

Hutch does the mechanical part of a pull request review: it finds the right
local clone, fetches the pull request without touching your working tree,
collects the metadata, CI status, linked issues, discussion, conventions,
changed files and diff, and writes them to a tidy bundle. The agent does the
judgment.

## Requirements

- `git` 2.40 or newer.
- `gh` 2.50.0 or newer, authenticated with `gh auth login`.

Hutch never writes to the pull request, its issues, or your working tree.
Repository writes are limited to `git fetch` writing objects and explicit
`refs/hutch/...` refs, plus deleting stale `refs/hutch/...` refs when old
bundles are pruned. Fetch does not write `FETCH_HEAD`, follow tags, update
remote-tracking refs, or recurse into submodules.

## Install

Download the executable for your platform from
[GitHub Releases](https://github.com/ernilambar/hutch/releases), make it
executable, and put it on your `PATH`. Create a config file with at least one
`roots` entry or `[repos]` mapping (see [Configuration](#configuration)), then
check the setup:

```bash
hutch doctor
```

The binary is self-contained: the review skill and its references are embedded
in the executable and extracted to the data directory on first use. There is
no separate skill install or agent configuration step.

## Build from source

Requires Go 1.27 or newer.

```bash
make build      # ./bin/hutch
make test       # go test -race ./...
make lint       # gofmt, go vet, golangci-lint, repository lint gates
```

## Quick start

Configure at least one `roots` folder or `[repos]` mapping first; see
[Configuration](#configuration).

```bash
# build the bundle and print the paste-ready prompt
hutch https://github.com/owner/repo/pull/123

# the short reference form also works
hutch owner/repo#123

# build the bundle and print only its folder
hutch --build-dir <ref>

# print the existing bundle folder without rebuilding, to open in an editor
hutch --bundle-dir <ref>

# check the local setup
hutch doctor
```

Run it from any directory; there is no need to `cd` into the clone.

## Pull request reference

```
https://github.com/<owner>/<repo>/pull/<N>
owner/repo#<N>
```

Paste the URL straight from the browser, or use the short `owner/repo#<N>`
form. Anything after a URL path number (`/files`, `/commits`, `?query`,
`#fragment`) is ignored, and owner and repository names are lowercased.

## Configuration

The config file lives at:

- `${XDG_CONFIG_HOME:-~/.config}/hutch/config.toml`, or
- `$HUTCH_HOME/config.toml` when `HUTCH_HOME` is set.

Bundles, temporary files and the extracted skill live under
`${XDG_DATA_HOME:-~/.local/share}/hutch`, or `$HUTCH_HOME/data`.

The config file is optional, but `hutch <ref>` needs a way to find local
clones. Without a config file, no roots or repository mappings are configured,
so `hutch doctor` fails and `hutch <ref>` exits with code 4, printing the config
file path to edit. Add at least one `roots` entry or one `[repos]` mapping
before building bundles.

The file is TOML; paths expand a leading `~`:

```toml
# Folders to scan for clones, one level deep first, then two
roots = ["~/code", "~/work"]

# Explicit repository to clone mappings, checked first
[repos]
"myorg/api" = "~/code/api"
```

Scanning matches the fetch URL of a clone on `github.com` (SSH or HTTPS, any
remote name), follows directory symlinks, and uses the first match in `roots`
order, warning about the others and about unreadable roots. An explicit
`[repos]` entry always wins and may point at a remote on another host, such as
an SSH host alias. A shallow clone is rejected.

When no clone matches, add a `[repos]` entry or clone the repository under a
configured root; the error names the config file to edit.

## Doctor

`hutch doctor` checks the local setup and prints one line per check:

- `gh` and `git` are installed and meet the minimum versions.
- `gh` is authenticated.
- The config file parses. A missing file is fine; unknown keys are warnings.
- At least one root or `[repos]` mapping is configured. Without either,
  `hutch <ref>` cannot find a clone, so the check fails.
- The data directory is writable.
- Every configured root is readable or reported as a warning.
- Every `[repos]` mapping is a clone with a matching remote.
- The bundled skill is extracted under the data directory.

The data directory and the skill are created when missing. Any failed check
makes the command exit 2.

## Bundle

Each run writes one bundle per head commit under
`<data>/reviews/<owner>/<repo>/pr-<N>/<sha12>/` and points
`pr-<N>/latest` at it. `--bundle-dir` prints the folder `latest` points at
without rebuilding:

| File | Contents |
| --- | --- |
| `summary.md` | One-screen overview: state, author, base/head, mergeability, CI, linked issues, size (excluding lockfiles, generated, and vendored files), reviews, re-review, unresolved threads, clone and remote |
| `meta.json` | Machine-readable state, draft, head, base, `base_ref`, `base_oid`, `merge_base`, remote, clone path, re-review fields, timestamps |
| `pr.md` | Title, body, author, labels, mergeability, existing reviews |
| `ci.md` | Required and all check results |
| `issue-<owner>+<repo>-<n>.md` | Each linked issue with its comments |
| `threads.md` | Conversation comments, reviews and inline review threads |
| `conventions.md` | Repository guidance files read from the base branch (maintainer-controlled, not PR-author text) |
| `files.txt` | Changed files grouped by class, with line counts |
| `diff.patch` | Full diff for small pull requests |
| `manifests.patch` | Dependency manifest diffs, always |
| `inter-diff.patch` | Diff from the previous reviewed head, on re-review |
| `review.md` | Written by the agent; preserved across rebuilds |

Every bundle is rebuilt on each run (CI and mergeability change without a new
commit). An existing `review.md` in the same head directory is carried over,
and the old bundle stays intact if the build fails. The newest five bundles
per pull request are kept; older bundles and their refs are pruned.

PR and issue text is untrusted: it is only ever written to files, never passed
to a shell. Markdown and text files carrying it (`pr.md`, `ci.md`,
`summary.md`, `threads.md`, issue files, `files.txt`) start with an
untrusted-data note. `diff.patch`, `manifests.patch`, `inter-diff.patch`, and
`meta.json` contain untrusted PR text without that header and are covered by
the skill's untrusted-data rule. `conventions.md` is read from the base branch
rather than the pull request.

## Agent usage

`hutch <ref>` prints one paste-ready block:

```
Review PR https://github.com/owner/repo/pull/123. Follow /path/to/hutch-review/SKILL.md.
Bundle: /path/to/bundle
Start with summary.md. Save the review to review.md in the bundle.
```

The clone path is not printed; the skill reads `clone_path` from `meta.json`.
Nothing is launched; the prompt works with any agent that can read files and
run commands.

The agent ends its output with `Bundle:` and `Review:` paths, so the review and
the bundle can be opened straight from the conversation. To open the bundle
with the review in an editor:

```bash
code "$(hutch --bundle-dir <ref>)"
```

Paste the block into any agent that can read files and run commands. No launcher
or extra configuration is required; the agent only needs the bundle path, the
skill path, and a shell where it can run git against `clone_path`. If the agent
runs in a sandbox, it needs read access to the clone and write access to the
bundle directory (outside the repository) to save `review.md`.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Invalid arguments, ref, or local state (including a shallow clone) |
| 2 | `gh` or `git` missing, outdated, or not authenticated; a `doctor` check failed |
| 3 | Pull request is merged or closed; nothing written |
| 4 | No local clone found for the repository |
| 5 | Unexpected `gh`, `git`, or filesystem failure |

Human messages go to stderr; `--build-dir` and `--bundle-dir` print only the
bundle folder on stdout.

## License

[MIT](LICENSE) © [Nilambar Sharma](https://www.nilambar.net)
