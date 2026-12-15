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
- Go 1.27 or newer to build from source.

Hutch never writes to the pull request, its issues, or your working tree.
`git fetch` writes only objects and explicit private refs; it disables
`FETCH_HEAD` updates, tag following, remote-tracking updates, and submodule
recursion.

## Install

```bash
make install
```

This installs the binary with `go install ./cmd/hutch` and symlinks
`~/.claude/skills/hutch-review` at the bundled skill. The skill directory is
created on the first `hutch prompt` run, so the symlink dangles until then.

To build without installing:

```bash
make build      # ./bin/hutch
make test       # go test -race ./...
make lint       # gofmt, go vet, golangci-lint, repository lint gates
```

## Quick start

```bash
# build the bundle; prints its path
hutch prepare https://github.com/owner/repo/pull/123

# build the bundle and print the paste-ready prompt
hutch prompt https://github.com/owner/repo/pull/123

# the URL alone runs prompt
hutch https://github.com/owner/repo/pull/123

# check the local setup
hutch doctor
```

Run it from any directory; there is no need to `cd` into the clone.

## Pull request URL

```
https://github.com/<owner>/<repo>/pull/<N>
```

Paste the URL straight from the browser. Anything after the number (`/files`,
`/commits`, `?query`, `#fragment`) is ignored, and owner and repository names
are lowercased.

## Configuration

The config file lives at:

- `${XDG_CONFIG_HOME:-~/.config}/hutch/config.toml`, or
- `$HUTCH_HOME/config.toml` when `HUTCH_HOME` is set.

Bundles, temporary files and the extracted skill live under
`${XDG_DATA_HOME:-~/.local/share}/hutch`, or `$HUTCH_HOME/data`.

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
- The data directory is writable.
- Every configured root is readable or reported as a warning.
- Every `[repos]` mapping is a clone with a matching remote.
- The bundled skill is extracted under the data directory.

The data directory and the skill are created when missing, so a fresh install
becomes ready. Any failed check makes the command exit 2.

## Bundle

`prepare` writes one bundle per head commit under
`<data>/reviews/<owner>/<repo>/pr-<N>/<sha12>/` and points
`pr-<N>/latest` at it:

| File | Contents |
| --- | --- |
| `summary.md` | One-screen overview: state, author, base/head, mergeability, CI, linked issues, size, reviews, unresolved threads, clone and remote |
| `meta.json` | Machine-readable state, draft, head, base, remote, clone path, timestamps |
| `pr.md` | Title, body, author, labels, mergeability, existing reviews |
| `ci.md` | Required and all check results |
| `issue-<owner>-<repo>-<n>.md` | Each linked issue with its comments |
| `threads.md` | Conversation comments, reviews and inline review threads |
| `conventions.md` | Repository guidance files read from the base branch |
| `files.txt` | Changed files grouped by class, with line counts |
| `diff.patch` | Full diff for small pull requests |
| `manifests.patch` | Dependency manifest diffs, always |
| `inter-diff.patch` | Diff from the previous reviewed head, on re-review |
| `review.md` | Written by the agent; preserved across rebuilds |

Every bundle is rebuilt on each run (CI and mergeability change without a new
commit). An existing `review.md` in the same head directory is carried over,
and the old bundle stays intact if the build fails. The newest five bundles
per pull request are kept; older bundles and their refs are pruned.

All fetched text is untrusted. It is only ever written to files, never passed
to a shell, and every file that contains it says so at the top.

## Agent usage

`hutch prompt` prints two blocks:

```
# Run in terminal:
cd /path/to/clone

# Paste into your agent:
Review PR https://github.com/owner/repo/pull/123. Follow /path/to/hutch-review/SKILL.md.
Bundle: /path/to/bundle
Start with summary.md. Save the review to review.md in the bundle.
```

Nothing is launched; the prompt works with any agent that can read files and
run commands.

### Claude

- Run the `cd` line, then paste the agent block into Claude Code.
- To avoid a permission prompt for bundle rebuilds, allow
  `Bash(hutch prepare:*)` in your Claude settings.
- If Claude runs in a sandbox, it needs read access to the clone and write
  access to the bundle directory (outside the repository) to save
  `review.md`.

### pi and other agents

Use the same two blocks. No launcher or extra configuration is required; the
agent only needs the bundle path, the skill path, and a shell in the clone.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Invalid arguments, ref, or local state (including a shallow clone) |
| 2 | `gh` or `git` missing, outdated, or not authenticated; a `doctor` check failed |
| 3 | Pull request is merged or closed; nothing written |
| 4 | No local clone found for the repository |
| 5 | Unexpected `gh`, `git`, or filesystem failure |

Human messages go to stderr; `prepare` prints only the bundle path on stdout.

## License

[MIT](LICENSE) © [Nilambar Sharma](https://www.nilambar.net)
