package gitx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/run"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, dir, name string, content []byte) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, message string) string {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", message)
	return git(t, dir, "rev-parse", "HEAD")
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	return dir
}

func TestFetch(t *testing.T) {
	requireGit(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)

	source := newRepo(t)
	writeFile(t, source, "a.txt", []byte("one\n"))
	base := commitAll(t, source, "base")
	git(t, source, "branch", "-M", "main")
	git(t, source, "push", "-q", remote, "main")

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	git(t, cloneParent, "clone", "-q", remote, clone)
	writeFile(t, clone, "keep.txt", []byte("untouched\n"))
	statusBefore := git(t, clone, "status", "--porcelain")
	originMainBefore := git(t, clone, "rev-parse", "refs/remotes/origin/main")
	if originMainBefore != base {
		t.Fatalf("origin/main = %q, want base %q", originMainBefore, base)
	}
	tagsBefore := git(t, clone, "for-each-ref", "--format=%(refname)", "refs/tags")
	fetchHeadPath := filepath.Join(clone, ".git", "FETCH_HEAD")
	fetchHeadSentinel := []byte("sentinel fetch head\n")
	if err := os.WriteFile(fetchHeadPath, fetchHeadSentinel, 0o644); err != nil {
		t.Fatal(err)
	}

	writeFile(t, source, "main.txt", []byte("main\n"))
	mainHead := commitAll(t, source, "main head")
	git(t, source, "push", "-q", remote, "main")
	writeFile(t, source, "pr.txt", []byte("pr\n"))
	head := commitAll(t, source, "head")
	git(t, source, "push", "-q", remote, "HEAD:refs/heads/feature")
	git(t, source, "tag", "v9", head)
	git(t, source, "push", "-q", remote, "refs/tags/v9")
	git(t, remote, "update-ref", "refs/pull/7/head", head)

	refs, err := Fetch(context.Background(), run.Exec{}, clone, "origin", 7, "main", head)
	if err != nil {
		t.Fatalf("Fetch() error: %v", err)
	}
	if want := app.RefNamespace + "base/main"; refs.Base != want {
		t.Errorf("Base = %q, want %q", refs.Base, want)
	}
	if refs.Head != head || refs.Remote != "origin" {
		t.Errorf("Refs = %+v, want head %q from origin", refs, head)
	}

	if got := git(t, clone, "rev-parse", refs.Base); got != mainHead {
		t.Errorf("base ref = %q, want %q", got, mainHead)
	}
	if got := git(t, clone, "rev-parse", "refs/remotes/origin/main"); got != originMainBefore {
		t.Errorf("origin/main moved to %q, want %q", got, originMainBefore)
	}
	headRef := app.RefNamespace + "pr/7/" + head[:12]
	if got := git(t, clone, "rev-parse", headRef); got != head {
		t.Errorf("%s = %q, want %q", headRef, got, head)
	}
	if got := git(t, clone, "symbolic-ref", "HEAD"); got != "refs/heads/main" {
		t.Errorf("HEAD = %q, want refs/heads/main", got)
	}
	if got := git(t, clone, "status", "--porcelain"); got != statusBefore {
		t.Errorf("working tree changed:\nbefore: %q\nafter: %q", statusBefore, got)
	}
	fetchHeadAfter, err := os.ReadFile(fetchHeadPath)
	if err != nil {
		t.Fatalf("read FETCH_HEAD: %v", err)
	}
	if !bytes.Equal(fetchHeadAfter, fetchHeadSentinel) {
		t.Errorf("FETCH_HEAD = %q, want %q", fetchHeadAfter, fetchHeadSentinel)
	}
	tagsAfter := git(t, clone, "for-each-ref", "--format=%(refname)", "refs/tags")
	if tagsAfter != tagsBefore {
		t.Errorf("tags changed from %q to %q", tagsBefore, tagsAfter)
	}
	if tags := git(t, clone, "tag", "--list"); tags != "" {
		t.Errorf("fetched tags = %q, want none", tags)
	}
}

func TestFetchMissingHead(t *testing.T) {
	requireGit(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)
	source := newRepo(t)
	writeFile(t, source, "a.txt", []byte("one\n"))
	head := commitAll(t, source, "base")
	git(t, source, "branch", "-M", "main")
	git(t, source, "push", "-q", remote, "main")
	git(t, remote, "update-ref", "refs/pull/7/head", head)

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	git(t, cloneParent, "clone", "-q", remote, clone)

	_, err := Fetch(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40))
	if !errors.Is(err, ErrHeadMissing) {
		t.Fatalf("Fetch() error = %v, want ErrHeadMissing", err)
	}
}

func TestDeleteRefs(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("one\n"))
	head := commitAll(t, dir, "base")
	ref := app.RefNamespace + "pr/7/abcdef012345"
	git(t, dir, "update-ref", ref, head)
	if refs := git(t, dir, "for-each-ref", "--format=%(refname)", app.RefNamespace); !strings.Contains(refs, ref) {
		t.Fatalf("ref %s not created: %q", ref, refs)
	}

	if err := DeleteRefs(context.Background(), run.Exec{}, dir, []string{ref}); err != nil {
		t.Fatalf("DeleteRefs() error: %v", err)
	}
	if refs := git(t, dir, "for-each-ref", "--format=%(refname)", app.RefNamespace); strings.Contains(refs, ref) {
		t.Errorf("ref %s still exists: %q", ref, refs)
	}
}

func TestInterDiff(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("one\n"))
	writeFile(t, dir, "other.txt", []byte("one\n"))
	old := commitAll(t, dir, "old")
	writeFile(t, dir, "a.txt", []byte("two\n"))
	writeFile(t, dir, "other.txt", []byte("two\n"))
	newHead := commitAll(t, dir, "new")

	diff, err := InterDiff(context.Background(), run.Exec{}, dir, old, newHead, []string{"a.txt"})
	if err != nil {
		t.Fatalf("InterDiff() error: %v", err)
	}
	for _, want := range []string{"diff --git a/a.txt b/a.txt", "-one", "+two"} {
		if !strings.Contains(string(diff), want) {
			t.Errorf("InterDiff() missing %q:\n%s", want, diff)
		}
	}
	if strings.Contains(string(diff), "other.txt") {
		t.Errorf("InterDiff() includes a path outside the limit:\n%s", diff)
	}

	diff, err = InterDiff(context.Background(), run.Exec{}, dir, old, newHead, nil)
	if err != nil {
		t.Fatalf("InterDiff() without paths error: %v", err)
	}
	if len(diff) != 0 {
		t.Errorf("InterDiff() without paths = %q, want empty", diff)
	}
}

func TestNumstat(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("1\n2\n3\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "a.txt", []byte("1\n2\n3\n4\n5\n"))
	writeFile(t, dir, "bin.dat", []byte{0, 1, 2, 0})
	head := commitAll(t, dir, "head")

	files, err := Numstat(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Numstat() error: %v", err)
	}
	byPath := map[string]File{}
	for _, file := range files {
		byPath[file.Path] = file
	}
	if file, ok := byPath["a.txt"]; !ok || file.Additions != 2 || file.Deletions != 0 {
		t.Errorf("a.txt = %+v, want two additions", byPath["a.txt"])
	}
	if file, ok := byPath["bin.dat"]; !ok || !file.Binary {
		t.Errorf("bin.dat = %+v, want a binary file", byPath["bin.dat"])
	}
}

func TestNumstatRenamesAndNonASCII(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "package.json", []byte(`{"name":"x"}`+"\n"))
	writeFile(t, dir, "café.go", []byte("package x\n"))
	base := commitAll(t, dir, "base")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "mv", "package.json", "sub/package.json")
	writeFile(t, dir, "café.go", []byte("package x\n\nvar Y = 1\n"))
	head := commitAll(t, dir, "head")
	// Rename detection is pinned with -M, so user config cannot disable it.
	git(t, dir, "config", "diff.renames", "false")

	files, err := Numstat(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Numstat() error: %v", err)
	}
	byPath := map[string]File{}
	for _, file := range files {
		byPath[file.Path] = file
	}
	renamed, ok := byPath["sub/package.json"]
	if !ok {
		t.Fatalf("files = %+v, want destination path sub/package.json", files)
	}
	if renamed.OldPath != "package.json" {
		t.Errorf("renamed OldPath = %q, want package.json", renamed.OldPath)
	}
	if _, ok := byPath["café.go"]; !ok {
		t.Errorf("files = %+v, want literal café.go path", files)
	}
	if _, ok := byPath[`"caf\303\251.go"`]; ok {
		t.Errorf("files = %+v, want no C-quoted path", files)
	}

	patch, err := Patch(context.Background(), run.Exec{}, dir, base, head, renamed.OldPath, renamed.Path)
	if err != nil {
		t.Fatalf("Patch() error: %v", err)
	}
	for _, want := range []string{"rename from package.json", "rename to sub/package.json"} {
		if !strings.Contains(string(patch), want) {
			t.Errorf("renamed patch missing %q:\n%s", want, patch)
		}
	}
}

func TestAnnotateUsesBaseAttributes(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("base\n"))
	writeFile(t, dir, ".gitattributes", []byte("generated.js linguist-generated\nvendor/lib.js linguist-vendored\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, ".gitattributes", []byte("generated.js linguist-generated\nvendor/lib.js linguist-vendored\n* linguist-generated\n"))
	writeFile(t, dir, "generated.js", []byte("// generated\n"))
	writeFile(t, dir, "vendor/lib.js", []byte("// vendored\n"))
	writeFile(t, dir, "app.go", []byte("package app\n"))
	head := commitAll(t, dir, "head")
	git(t, dir, "checkout", "-q", base)
	if err := os.Remove(filepath.Join(dir, ".gitattributes")); err != nil {
		t.Fatal(err)
	}

	files, err := Numstat(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Numstat() error: %v", err)
	}
	if err := Annotate(context.Background(), run.Exec{}, dir, base, files); err != nil {
		t.Fatalf("Annotate() error: %v", err)
	}
	byPath := map[string]File{}
	for _, file := range files {
		byPath[file.Path] = file
	}
	if !byPath["generated.js"].Generated {
		t.Errorf("generated.js = %+v, want Generated from base attributes", byPath["generated.js"])
	}
	if !byPath["vendor/lib.js"].Vendored {
		t.Errorf("vendor/lib.js = %+v, want Vendored from base attributes", byPath["vendor/lib.js"])
	}
	if byPath["app.go"].Generated {
		t.Errorf("app.go = %+v, want PR-authored attributes ignored", byPath["app.go"])
	}
	if byPath["generated.js"].Vendored || byPath["vendor/lib.js"].Generated {
		t.Errorf("attributes leaked between files: %+v", byPath)
	}
}

func TestDiffIgnoresUserConfig(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("one\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "a.txt", []byte("one\ntwo\n"))
	head := commitAll(t, dir, "head")
	git(t, dir, "config", "color.diff", "always")
	git(t, dir, "config", "diff.noprefix", "true")
	git(t, dir, "config", "diff.relative", "true")

	files, err := Numstat(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Numstat() error: %v", err)
	}
	if len(files) != 1 || files[0].Path != "a.txt" || files[0].Additions != 1 {
		t.Fatalf("Numstat() = %+v, want one addition to a.txt", files)
	}
	patch, err := Patch(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Patch() error: %v", err)
	}
	if strings.Contains(string(patch), "\x1b[") {
		t.Errorf("Patch() contains ANSI escapes even with color.diff=always:\n%q", patch)
	}
	if !strings.Contains(string(patch), "diff --git a/a.txt b/a.txt") {
		t.Errorf("Patch() lacks standard prefixes:\n%s", patch)
	}
}

func TestResolveCommitAndMergeBase(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("one\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "a.txt", []byte("two\n"))
	head := commitAll(t, dir, "head")

	oid, err := ResolveCommit(context.Background(), run.Exec{}, dir, "HEAD")
	if err != nil {
		t.Fatalf("ResolveCommit() error: %v", err)
	}
	if oid != head {
		t.Errorf("ResolveCommit() = %q, want %q", oid, head)
	}
	mergeBase, err := MergeBase(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("MergeBase() error: %v", err)
	}
	if mergeBase != base {
		t.Errorf("MergeBase() = %q, want %q", mergeBase, base)
	}
}

func TestPatch(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "a.txt", []byte("one\n"))
	writeFile(t, dir, "b.txt", []byte("one\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "a.txt", []byte("one\ntwo\n"))
	writeFile(t, dir, "b.txt", []byte("one\ntwo\n"))
	head := commitAll(t, dir, "head")

	patch, err := Patch(context.Background(), run.Exec{}, dir, base, head)
	if err != nil {
		t.Fatalf("Patch() error: %v", err)
	}
	for _, want := range []string{"diff --git", "a.txt", "b.txt"} {
		if !strings.Contains(string(patch), want) {
			t.Errorf("patch missing %q", want)
		}
	}

	limited, err := Patch(context.Background(), run.Exec{}, dir, base, head, "a.txt")
	if err != nil {
		t.Fatalf("Patch() error: %v", err)
	}
	if !strings.Contains(string(limited), "a.txt") || strings.Contains(string(limited), "b.txt") {
		t.Errorf("limited patch = %q, want only a.txt", limited)
	}
}

func TestReadConventions(t *testing.T) {
	requireGit(t)
	dir := newRepo(t)
	writeFile(t, dir, "AGENTS.md", []byte("base rules\n"))
	writeFile(t, dir, "CONTRIBUTING.md", []byte("contribute\n"))
	writeFile(t, dir, "docs/AGENTS.md", []byte("subdir rules\n"))
	writeFile(t, dir, "README.md", []byte("readme\n"))
	writeFile(t, dir, ".editorconfig", []byte("root = true\n"))
	writeFile(t, dir, "phpstan.neon.dist", []byte("parameters:\n"))
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "AGENTS.md", []byte("head rules\n"))
	commitAll(t, dir, "head")

	conventions, err := ReadConventions(context.Background(), run.Exec{}, dir, base)
	if err != nil {
		t.Fatalf("ReadConventions() error: %v", err)
	}
	got := map[string]string{}
	for _, file := range conventions.Files {
		got[file.Path] = string(file.Content)
	}
	if got["AGENTS.md"] != "base rules\n" {
		t.Errorf("AGENTS.md = %q, want the base content", got["AGENTS.md"])
	}
	if got["CONTRIBUTING.md"] != "contribute\n" {
		t.Errorf("CONTRIBUTING.md = %q, want its content", got["CONTRIBUTING.md"])
	}
	if _, ok := got["docs/AGENTS.md"]; ok {
		t.Error("subdirectory AGENTS.md included, want root files only")
	}
	if _, ok := got["README.md"]; ok {
		t.Error("README.md included, want only convention files")
	}
	if _, ok := got[".editorconfig"]; ok {
		t.Error(".editorconfig content included, want configs by path only")
	}
	wantConfigs := []string{".editorconfig", "phpstan.neon.dist"}
	if !slices.Equal(conventions.Configs, wantConfigs) {
		t.Errorf("Configs = %v, want %v", conventions.Configs, wantConfigs)
	}
}

func TestTreeBlob(t *testing.T) {
	tests := []struct {
		line string
		path string
		ok   bool
	}{
		{"100644 blob abcdef\tAGENTS.md", "AGENTS.md", true},
		{"040000 tree abcdef\tdocs", "", false},
		{"not a tree line", "", false},
	}
	for _, tt := range tests {
		path, ok := treeBlob(tt.line)
		if path != tt.path || ok != tt.ok {
			t.Errorf("treeBlob(%q) = (%q, %v), want (%q, %v)", tt.line, path, ok, tt.path, tt.ok)
		}
	}
}

func TestFetchOrRefresh(t *testing.T) {
	requireGit(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)
	source := newRepo(t)
	writeFile(t, source, "a.txt", []byte("one\n"))
	head := commitAll(t, source, "base")
	git(t, source, "branch", "-M", "main")
	git(t, source, "push", "-q", remote, "main")
	git(t, remote, "update-ref", "refs/pull/7/head", head)

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	git(t, cloneParent, "clone", "-q", remote, clone)

	refreshed := 0
	refs, err := FetchOrRefresh(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40),
		func() (string, string, error) {
			refreshed++
			return "main", head, nil
		})
	if err != nil {
		t.Fatalf("FetchOrRefresh() error: %v", err)
	}
	if refreshed != 1 {
		t.Errorf("refresh called %d times, want 1", refreshed)
	}
	if refs.Head != head {
		t.Errorf("Head = %q, want %q", refs.Head, head)
	}

	_, err = FetchOrRefresh(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40),
		func() (string, string, error) { return "main", strings.Repeat("e", 40), nil })
	if !errors.Is(err, ErrHeadMissing) {
		t.Fatalf("FetchOrRefresh() error = %v, want ErrHeadMissing", err)
	}

	wantErr := errors.New("metadata unreadable")
	_, err = FetchOrRefresh(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40),
		func() (string, string, error) { return "", "", wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("FetchOrRefresh() error = %v, want the refresh error", err)
	}
}

func TestFetchOrRefreshUsesRefreshedBase(t *testing.T) {
	requireGit(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)
	source := newRepo(t)
	writeFile(t, source, "a.txt", []byte("one\n"))
	commitAll(t, source, "base")
	git(t, source, "branch", "-M", "main")
	git(t, source, "push", "-q", remote, "main")
	writeFile(t, source, "release.txt", []byte("release\n"))
	releaseHead := commitAll(t, source, "release")
	git(t, source, "branch", "release")
	git(t, source, "push", "-q", remote, "release")
	writeFile(t, source, "pr.txt", []byte("pr\n"))
	head := commitAll(t, source, "head")
	git(t, source, "push", "-q", remote, "HEAD:refs/heads/feature")
	git(t, remote, "update-ref", "refs/pull/7/head", head)

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	git(t, cloneParent, "clone", "-q", remote, clone)

	refs, err := FetchOrRefresh(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40),
		func() (string, string, error) { return "release", head, nil })
	if err != nil {
		t.Fatalf("FetchOrRefresh() error: %v", err)
	}
	if want := app.RefNamespace + "base/release"; refs.Base != want {
		t.Errorf("Base = %q, want %q", refs.Base, want)
	}
	if refs.Head != head {
		t.Errorf("Head = %q, want %q", refs.Head, head)
	}
	if got := git(t, clone, "rev-parse", refs.Base); got != releaseHead {
		t.Errorf("base ref = %q, want %q", got, releaseHead)
	}

	_, err = FetchOrRefresh(context.Background(), run.Exec{}, clone, "origin", 7, "main", strings.Repeat("f", 40),
		func() (string, string, error) { return "release", strings.Repeat("f", 40), nil })
	if !errors.Is(err, ErrHeadMissing) {
		t.Fatalf("FetchOrRefresh() error = %v, want ErrHeadMissing", err)
	}
}
