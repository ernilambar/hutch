package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/run"
)

// realGitRunner runs git for real and answers gh from a scriptedRunner. The
// clone's origin is a local bare repository, so git remote -v is answered with
// the GitHub URL the resolver matches.
type realGitRunner struct {
	gh *scriptedRunner
}

func (r realGitRunner) Run(ctx context.Context, dir, name string, args ...string) (run.Result, error) {
	if name == "gh" {
		return r.gh.Run(ctx, dir, name, args...)
	}
	if len(args) == 2 && args[0] == "remote" && args[1] == "-v" {
		return run.Result{Stdout: []byte("origin\thttps://github.com/owner/repo.git (fetch)\n")}, nil
	}
	return run.Exec{}.Run(ctx, dir, name, args...)
}

func gitFixture(t *testing.T, dir string, args ...string) string {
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

func TestPrepareMetaBaseRefsFromGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitFixture(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)

	source := t.TempDir()
	gitFixture(t, source, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(source, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, source, "add", "-A")
	gitFixture(t, source, "commit", "-q", "-m", "fork point")
	forkPoint := gitFixture(t, source, "rev-parse", "HEAD")
	gitFixture(t, source, "branch", "-M", "main")

	// The pull request branches off the fork point; main then moves on, so the
	// merge base differs from the base tip.
	gitFixture(t, source, "checkout", "-q", "-b", "feature")
	if err := os.WriteFile(filepath.Join(source, "pr.txt"), []byte("pr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, source, "add", "-A")
	gitFixture(t, source, "commit", "-q", "-m", "pr")
	head := gitFixture(t, source, "rev-parse", "HEAD")
	gitFixture(t, source, "checkout", "-q", "main")
	if err := os.WriteFile(filepath.Join(source, "main.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, source, "add", "-A")
	gitFixture(t, source, "commit", "-q", "-m", "main moves on")
	baseTip := gitFixture(t, source, "rev-parse", "HEAD")
	gitFixture(t, source, "push", "-q", remote, "main", "feature")
	gitFixture(t, remote, "update-ref", "refs/pull/7/head", head)

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	gitFixture(t, cloneParent, "clone", "-q", remote, clone)

	runner := realGitRunner{gh: &scriptedRunner{pr: metadataJSONFor("main", head, "OPEN"), headOID: head}}
	opts, home := prepareOptions(t, runner)
	config := "[repos]\n\"owner/repo\" = \"" + clone + "\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", head[:12])
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Head      string `json:"head"`
		Base      string `json:"base"`
		BaseRef   string `json:"base_ref"`
		BaseOID   string `json:"base_oid"`
		MergeBase string `json:"merge_base"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("meta.json: %v\n%s", err, data)
	}
	if want := app.RefNamespace + "base/main"; meta.BaseRef != want {
		t.Errorf("base_ref = %q, want %q", meta.BaseRef, want)
	}
	if meta.BaseOID != baseTip {
		t.Errorf("base_oid = %q, want base tip %q", meta.BaseOID, baseTip)
	}
	if meta.MergeBase != forkPoint {
		t.Errorf("merge_base = %q, want fork point %q", meta.MergeBase, forkPoint)
	}
	if meta.Head != head || meta.Base != "main" {
		t.Errorf("head, base = %q, %q, want %q, main", meta.Head, meta.Base, head)
	}
}

func TestPrepareInterDiffSkipsBaseChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitFixture(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", remote)
	source := t.TempDir()
	gitFixture(t, source, "init", "-q", "-b", "main")
	commit := func(message string, files map[string]string) string {
		t.Helper()
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		gitFixture(t, source, "add", "-A")
		gitFixture(t, source, "commit", "-q", "-m", message)
		return gitFixture(t, source, "rev-parse", "HEAD")
	}

	commit("fork point", map[string]string{"base.txt": "one\n", "old-name.txt": "alpha\nbeta\ngamma\n", "yarn.lock": "one\n"})
	gitFixture(t, source, "checkout", "-q", "-b", "feature")
	previous := commit("first head", map[string]string{"pr.txt": "first\n", "dropped.txt": "dropped\n", "go.sum": "one\n", "composer.lock": "same\n"})
	gitFixture(t, source, "checkout", "-q", "main")
	commit("main moves on", map[string]string{"base.txt": "two\n", "yarn.lock": "two\n"})
	gitFixture(t, source, "checkout", "-q", "feature")
	gitFixture(t, source, "merge", "-q", "--no-edit", "main")
	gitFixture(t, source, "rm", "-q", "dropped.txt")
	gitFixture(t, source, "mv", "old-name.txt", "new-name.txt")
	head := commit("second head", map[string]string{"pr.txt": "second\n", "go.sum": "two\n"})
	gitFixture(t, source, "push", "-q", remote, "main", "feature")
	gitFixture(t, remote, "update-ref", "refs/pull/7/head", head)

	cloneParent := t.TempDir()
	clone := filepath.Join(cloneParent, "clone")
	gitFixture(t, cloneParent, "clone", "-q", remote, clone)

	runner := realGitRunner{gh: &scriptedRunner{pr: metadataJSONFor("main", head, "OPEN"), headOID: head}}
	opts, home := prepareOptions(t, runner)
	config := "[repos]\n\"owner/repo\" = \"" + clone + "\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	prDir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7")
	previousDir := filepath.Join(prDir, previous[:12])
	if err := os.MkdirAll(previousDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"review.md": "old review\n", "meta.json": `{"head":"` + previous + `"}`} {
		if err := os.WriteFile(filepath.Join(previousDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	content, err := os.ReadFile(filepath.Join(prDir, head[:12], "inter-diff.patch"))
	if err != nil {
		t.Fatal(err)
	}
	diff := string(content)
	for _, want := range []string{"-first", "+second", "a/dropped.txt", "rename from old-name.txt", "rename to new-name.txt"} {
		if !strings.Contains(diff, want) {
			t.Errorf("inter-diff.patch missing %q:\n%s", want, diff)
		}
	}
	for _, unwanted := range []string{"base.txt", "yarn.lock", "go.sum"} {
		if strings.Contains(diff, unwanted) {
			t.Errorf("inter-diff.patch includes %q:\n%s", unwanted, diff)
		}
	}

	// Only the lockfile the pull request changed since the previous head is
	// named: composer.lock is unchanged and yarn.lock came from base.
	summary, err := os.ReadFile(filepath.Join(prDir, head[:12], "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "not in inter-diff.patch: `go.sum`\n"; !strings.Contains(string(summary), want) {
		t.Errorf("summary.md missing %q:\n%s", want, summary)
	}
}
