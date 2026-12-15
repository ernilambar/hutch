package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

const (
	prepareHead      = "0123456789abcdef0123456789abcdef01234567"
	prepareBaseOID   = "1111111111111111111111111111111111111111"
	prepareMergeBase = "2222222222222222222222222222222222222222"
)

// scriptedRunner answers the commands a prepare run makes.
type scriptedRunner struct {
	pr    string
	calls []string
}

func (s *scriptedRunner) Run(_ context.Context, _, name string, args ...string) (run.Result, error) {
	s.calls = append(s.calls, run.Key(name, args...))
	joined := strings.Join(args, " ")
	switch {
	case name == "gh" && len(args) == 1 && args[0] == "--version":
		return run.Result{Stdout: []byte("gh version 2.50.0 (2024-05-29)\n")}, nil
	case name == "git" && len(args) == 1 && args[0] == "--version":
		return run.Result{Stdout: []byte("git version 2.54.0 (Apple Git-157)\n")}, nil
	case name == "gh" && len(args) == 2 && args[0] == "auth" && args[1] == "status":
		return run.Result{}, nil
	case name == "git" && len(args) == 2 && args[0] == "remote" && args[1] == "-v":
		return run.Result{Stdout: []byte("origin\thttps://github.com/owner/repo.git (fetch)\n")}, nil
	case name == "git" && args[0] == "rev-parse":
		if len(args) > 1 && args[1] == "--is-shallow-repository" {
			return run.Result{Stdout: []byte("false\n")}, nil
		}
		return run.Result{Stdout: []byte(prepareBaseOID + "\n")}, nil
	case name == "git" && args[0] == "merge-base":
		return run.Result{Stdout: []byte(prepareMergeBase + "\n")}, nil
	case name == "git" && args[0] == "check-ref-format":
		return run.Result{}, nil
	case name == "gh" && args[0] == "pr" && args[1] == "view":
		if strings.Contains(joined, "comments,reviews") {
			return run.Result{Stdout: []byte(`{"comments":[],"reviews":[]}`)}, nil
		}
		return run.Result{Stdout: []byte(s.pr)}, nil
	case name == "gh" && args[0] == "pr" && args[1] == "checks":
		return run.Result{ExitCode: 1, Stderr: []byte("no checks reported\n")}, nil
	case name == "gh" && args[0] == "api":
		return run.Result{Stdout: []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`)}, nil
	case name == "git" && args[0] == "fetch":
		return run.Result{}, nil
	case name == "git" && args[0] == "cat-file":
		return run.Result{}, nil
	case name == "git" && args[0] == "ls-tree":
		return run.Result{}, nil
	case name == "git" && args[0] == "diff":
		return run.Result{}, nil
	}
	return run.Result{}, fmt.Errorf("unexpected command: %s", run.Key(name, args...))
}

func metadataJSON(state string) string {
	return fmt.Sprintf(`{"title":"Add widgets","body":"","author":{"login":"someone"},`+
		`"state":%q,"isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN",`+
		`"baseRefName":"main","headRefName":"feature","headRefOid":%q,`+
		`"additions":1,"deletions":0,"changedFiles":1,"closingIssuesReferences":[],`+
		`"latestReviews":[],"labels":[],"isCrossRepository":false}`, state, prepareHead)
}

func prepareOptions(t *testing.T, runner run.Runner) (Options, string, string) {
	t.Helper()
	home := t.TempDir()
	clone := t.TempDir()
	if err := os.MkdirAll(filepath.Join(clone, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[repos]\n\"owner/repo\" = \"" + clone + "\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Runner:   runner,
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Getenv: func(key string) string {
			if key == app.EnvHome {
				return home
			}
			return ""
		},
		Now: func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
	}
	return opts, home, clone
}

func TestPrepareWritesBundle(t *testing.T) {
	opts, home, _ := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run("test", []string{"prepare", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	want := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:7])
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("stdout = %q, want only %q", got, want+"\n")
	}
	for _, name := range []string{
		"summary.md", "meta.json", "pr.md", "ci.md", "threads.md",
		"conventions.md", "files.txt", "manifests.patch", "diff.patch",
	} {
		if _, err := os.Stat(filepath.Join(want, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	latest := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", "latest")
	if target, err := os.Readlink(latest); err != nil || target != prepareHead[:7] {
		t.Errorf("latest = %q, %v; want %q", target, err, prepareHead[:7])
	}

	meta, err := os.ReadFile(filepath.Join(want, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, wantMeta := range []string{
		`"state": "OPEN"`, `"re_review": false`, `"head": "` + prepareHead + `"`,
		`"base_ref": "` + app.RefNamespace + `base/main"`, `"base_oid": "` + prepareBaseOID + `"`,
		`"merge_base": "` + prepareMergeBase + `"`, `"created_at": "2026-12-10T12:00:00Z"`,
	} {
		if !strings.Contains(string(meta), wantMeta) {
			t.Errorf("meta.json missing %s:\n%s", wantMeta, meta)
		}
	}

	summary, err := os.ReadFile(filepath.Join(want, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, wantSummary := range []string{"- State: OPEN, ready for review", "- CI: none configured", "(full diff.patch: yes)"} {
		if !strings.Contains(string(summary), wantSummary) {
			t.Errorf("summary.md missing %q:\n%s", wantSummary, summary)
		}
	}
}

func TestPrepareMergedWritesNothing(t *testing.T) {
	opts, home, _ := prepareOptions(t, &scriptedRunner{pr: metadataJSON("MERGED")})
	var stdout, stderr bytes.Buffer
	err := Run("test", []string{"prepare", "owner/repo#7"}, &stdout, &stderr, opts)
	if got := exit.Code(err); got != exit.Closed {
		t.Fatalf("exit code = %d, want %d (error %v)", got, exit.Closed, err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "merged") {
		t.Errorf("stderr = %q, want it to mention merged", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, "data", "reviews")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("reviews directory exists for a merged pull request")
	}
}
