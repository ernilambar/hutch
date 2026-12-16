# Report templates

Use the paste-ready review by default. Use the full report when the maintainer
asks for a detailed or private report, or asks a question about the pull
request instead of requesting a review.

Both templates end with a line beginning `Verdict:` so stored reviews can be
scanned later.

## Paste-ready review

Output only the review, with no preamble and no surrounding code fence, so it
can be pasted into a GitHub review box as-is. Write as the repository
maintainer, in first person, addressing the contributor. Omit sections with no
findings.

Voice:

- Direct and plain. No flattery, no exclamation marks, no "Great PR".
- Thank only for something specific, once, or not at all.
- State fixes as plain imperatives: "Return the error here", not "Maybe
  consider returning the error".
- Do not hedge must-fix items; state the failure.
- Ask real questions, not requests disguised as questions.
- Use "I" consistently; use "we" only when speaking for the project.
- Do not apologize for requesting changes.

```markdown
## Summary

1–3 sentences: what the pull request does and whether it meets the linked
issue's intent.

## ✅ What's good

- **`path/to/file.ext:line`** — Specific strength worth keeping.

## 🚨 Must fix before merge

- **`path/to/file.ext:line`** — Critical finding, the concrete failure it
  causes, and the fix.

## ⚠️ Should fix

- **`path/to/file.ext:line`** — Warning, or changed behavior without a test.

## 💡 Suggestions

- **`path/to/file.ext:line`** — Nitpick with no behavioral effect.

## ❓ Questions

- **`path/to/file.ext:line`** — Intent or context only the contributor can
  supply.

## Verdict

Verdict: **Approve** / **Comment** / **Request Changes** — one-line reason.
```

Never include maintainer-only material (unverified items, skipped paths, CI
detail already visible on the PR page) in the paste-ready review.

## Full report

The maintainer's private notes: the executive summary plus every finding.

```markdown
# Pull Request Review Report

## Executive Summary

- **PR**: `owner/repo#number` — title
- **Reviewed Commit**: head commit, first 7 characters
- **State**: Ready for review / Draft — work in progress
- **Linked Issues**: `#number` — title, ... (or "None found")
- **Base Branch**: base name
- **Mergeable**: clean / conflicts / behind / blocked / unstable / unknown
- **CI**: copy the `CI` line from `summary.md` (`0 required failing, 0 optional
  failing, 0 pending`, or `none configured`)
- **Local Tests**: not run (not performed by this flow)
- **Existing Reviews**: who approved or requested changes, or "None"
- **Coverage**: full diff / N of M files reviewed (list skipped paths)
- **Issue Alignment**: fully solves / partially solves / does not solve
- **Overall Verdict**: APPROVE / COMMENT / REQUEST CHANGES

---

## Requirements & Scope

| Checklist Item | Status | Notes |
|----------------|--------|-------|
| Issue problem addressed | ✅ / ❌ | How the change solves it |
| Acceptance criteria met | ✅ / ⚠️ / ❌ | Per-criterion result |
| PR description accurate | ✅ / ⚠️ | Any claim the diff does not back |
| Scope compliance | ✅ / ⚠️ | Any unrelated edits |

---

## ✅ What's Good

- **`path/to/file.ext:line`** — Specific strength worth keeping.

---

## Technical Findings

### 🚨 Critical — must fix before merge

- **`path/to/file.ext:line`** — What is broken, the concrete failure, and the
  fix.

### ⚠️ Warnings — should fix

- **`path/to/file.ext:line`** — Issue and suggested change.

### 🧪 Test Coverage

- **`path/to/file.ext:line`** — Changed behavior with no test exercising it.

### 💡 Nitpicks

- **`path/to/file.ext:line`** — Minor observation.

### ❓ Questions for Contributor

- **`path/to/file.ext:line`** — Intent or context only the contributor can
  supply.

### 🔎 Unverified — for the maintainer

- **`path/to/file.ext:line`** — Suspected issue that could not be confirmed,
  and what would confirm it.

---

## Outstanding Discussion

- Unresolved review threads, open CHANGES_REQUESTED reviews, and any note that
  threads were truncated.

---

## Recommended Action

Two or three sentences on the concrete next steps.

## Verdict

Verdict: APPROVE / COMMENT / REQUEST CHANGES — one-line reason.
```
