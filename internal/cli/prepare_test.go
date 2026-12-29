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
	pr                 string
	prSequence         []string
	prIndex            int
	headOID            string
	numstat            string
	catFileMissingHead string
	// failDiffFrom makes every diff involving this commit fail like a missing
	// object.
	failDiffFrom string
	calls        []string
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
		if len(args) > 0 && args[len(args)-1] == "headRefOid" {
			head := s.headOID
			if head == "" {
				head = prepareHead
			}
			return run.Result{Stdout: []byte(`{"headRefOid":"` + head + `"}`)}, nil
		}
		if strings.Contains(joined, "comments,reviews") {
			return run.Result{Stdout: []byte(`{"comments":[],"reviews":[]}`)}, nil
		}
		if len(s.prSequence) > 0 {
			if s.prIndex >= len(s.prSequence) {
				return run.Result{}, fmt.Errorf("unexpected extra pr view: %s", joined)
			}
			payload := s.prSequence[s.prIndex]
			s.prIndex++
			return run.Result{Stdout: []byte(payload)}, nil
		}
		return run.Result{Stdout: []byte(s.pr)}, nil
	case name == "gh" && args[0] == "pr" && args[1] == "checks":
		return run.Result{ExitCode: 1, Stderr: []byte("no checks reported\n")}, nil
	case name == "gh" && args[0] == "api":
		return run.Result{Stdout: []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`)}, nil
	case name == "git" && args[0] == "fetch":
		return run.Result{}, nil
	case name == "git" && args[0] == "update-ref":
		return run.Result{}, nil
	case name == "git" && args[0] == "cat-file":
		if s.catFileMissingHead != "" && len(args) > 2 && strings.Contains(args[2], s.catFileMissingHead) {
			return run.Result{ExitCode: 1}, nil
		}
		return run.Result{}, nil
	case name == "git" && args[0] == "check-attr":
		return run.Result{}, nil
	case name == "git" && args[0] == "ls-tree":
		return run.Result{}, nil
	case name == "git" && args[0] == "diff":
		if s.failDiffFrom != "" && strings.Contains(joined, s.failDiffFrom) {
			return run.Result{ExitCode: 128, Stderr: []byte("fatal: bad object " + s.failDiffFrom + "\n")}, nil
		}
		if len(args) > 1 && args[1] == "--numstat" {
			return run.Result{Stdout: []byte(s.numstat)}, nil
		}
		return run.Result{Stdout: []byte("diff-args: " + joined + "\n")}, nil
	}
	return run.Result{}, fmt.Errorf("unexpected command: %s", run.Key(name, args...))
}

func metadataJSON(state string) string {
	return metadataJSONFor("main", prepareHead, state)
}

func metadataJSONFor(base, head, state string) string {
	return fmt.Sprintf(`{"title":"Add widgets","body":"","author":{"login":"someone"},`+
		`"state":%q,"isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN",`+
		`"baseRefName":%q,"headRefName":"feature","headRefOid":%q,`+
		`"additions":1,"deletions":0,"changedFiles":1,"closingIssuesReferences":[],`+
		`"latestReviews":[],"labels":[],"isCrossRepository":false}`, state, base, head)
}

func prepareOptions(t *testing.T, runner run.Runner) (Options, string) {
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
	return opts, home
}

func TestPrepareWritesBundle(t *testing.T) {
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	want := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("stdout = %q, want only %q", got, want+"\n")
	}
	for _, name := range []string{
		"summary.md", "meta.json", "pr.md", "ci.md", "threads.md",
		"conventions.md", "files.txt", "diff.patch",
	} {
		if _, err := os.Stat(filepath.Join(want, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	latest := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", "latest")
	if target, err := os.Readlink(latest); err != nil || target != prepareHead[:12] {
		t.Errorf("latest = %q, %v; want %q", target, err, prepareHead[:12])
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
	if strings.Contains(string(summary), "CI data may belong") {
		t.Errorf("summary.md has a head-move note for a stable head:\n%s", summary)
	}
}

func TestPrepareDiffExcludesNonMeasuredFiles(t *testing.T) {
	tests := []struct {
		name      string
		numstat   string
		wantDiff  string
		forbidSub string
	}{
		{
			name:      "source plus lockfile",
			numstat:   "10\t0\tsrc.go\x00" + "40000\t0\tpackage-lock.json\x00",
			wantDiff:  "-- src.go",
			forbidSub: "package-lock.json",
		},
		{
			name:      "lockfile only",
			numstat:   "40000\t0\tpackage-lock.json\x00",
			forbidSub: "package-lock.json",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &scriptedRunner{pr: metadataJSON("OPEN"), numstat: tt.numstat}
			opts, home := prepareOptions(t, runner)
			var stdout, stderr bytes.Buffer
			if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
				t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
			}
			dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
			diff, err := os.ReadFile(filepath.Join(dir, "diff.patch"))
			if err != nil {
				t.Fatalf("read diff.patch: %v", err)
			}
			if tt.wantDiff == "" && len(diff) != 0 {
				t.Errorf("diff.patch = %q, want empty", diff)
			}
			if tt.wantDiff != "" && !strings.Contains(string(diff), tt.wantDiff) {
				t.Errorf("diff.patch missing %q:\n%s", tt.wantDiff, diff)
			}
			if tt.forbidSub != "" && strings.Contains(string(diff), tt.forbidSub) {
				t.Errorf("diff.patch contains %q:\n%s", tt.forbidSub, diff)
			}
			if _, err := os.Stat(filepath.Join(dir, "manifests.patch")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("manifests.patch exists without a manifest change: %v", err)
			}
		})
	}
}

func TestPrepareUsesRefreshedBase(t *testing.T) {
	headA := strings.Repeat("a", 40)
	headB := strings.Repeat("b", 40)
	runner := &scriptedRunner{
		prSequence: []string{
			metadataJSONFor("main", headA, "OPEN"),
			metadataJSONFor("release", headB, "OPEN"),
		},
		catFileMissingHead: headA,
		headOID:            headB,
	}
	opts, home := prepareOptions(t, runner)
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", headB[:12])
	meta, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"base": "release"`,
		`"base_ref": "` + app.RefNamespace + `base/release"`,
		`"head": "` + headB + `"`,
	} {
		if !strings.Contains(string(meta), want) {
			t.Errorf("meta.json missing %s:\n%s", want, meta)
		}
	}
	foundReleaseFetch := false
	for _, call := range runner.calls {
		if strings.HasPrefix(call, "git fetch") &&
			strings.Contains(call, "+refs/heads/release:"+app.RefNamespace+"base/release") {
			foundReleaseFetch = true
		}
	}
	if !foundReleaseFetch {
		t.Errorf("calls = %q, want a fetch for the refreshed base branch", runner.calls)
	}
}

func TestPrepareNotesMovedHead(t *testing.T) {
	moved := strings.Repeat("c", 40)
	runner := &scriptedRunner{pr: metadataJSON("OPEN"), headOID: moved}
	opts, home := prepareOptions(t, runner)
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	summary, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "CI data may belong to a different commit") {
		t.Errorf("summary.md missing head-move note:\n%s", summary)
	}
	meta, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), `"head": "`+prepareHead+`"`) {
		t.Errorf("meta.json changed the bundled head:\n%s", meta)
	}
}

func TestPrepareReReview(t *testing.T) {
	prevHead := strings.Repeat("a", 40)
	prevKey := prevHead[:12]
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN"), numstat: "1\t0\ta.txt\x00"})
	prevDir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prevKey)
	if err := os.MkdirAll(prevDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prevDir, "review.md"), []byte("old review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prevDir, "meta.json"), []byte(`{"head":"`+prevHead+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	meta, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"re_review": true`,
		`"previous_head": "` + prevHead + `"`,
		`"previous_review": "../` + prevKey + `/review.md"`,
	} {
		if !strings.Contains(string(meta), want) {
			t.Errorf("meta.json missing %s:\n%s", want, meta)
		}
	}
	summary, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "- Re-review: yes (previous head " + prevHead[:7] + ", review ../" + prevKey + "/review.md)"; !strings.Contains(string(summary), want) {
		t.Errorf("summary.md missing %q:\n%s", want, summary)
	}
	interDiff, err := os.ReadFile(filepath.Join(dir, "inter-diff.patch"))
	if err != nil {
		t.Fatalf("read inter-diff.patch: %v", err)
	}
	if !strings.Contains(string(interDiff), prevHead+".."+prepareHead) {
		t.Errorf("inter-diff.patch = %q, want diff from %s to %s", interDiff, prevHead, prepareHead)
	}
}

func TestPreparePrunesOldBundlesAndRefs(t *testing.T) {
	runner := &scriptedRunner{pr: metadataJSON("OPEN")}
	opts, home := prepareOptions(t, runner)
	prDir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7")
	keys := []string{
		"111111111111", "222222222222", "333333333333",
		"444444444444", "555555555555", "666666666666",
	}
	now := time.Now()
	for i, key := range keys {
		dir := filepath.Join(prDir, key)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-time.Duration(len(keys)-i) * time.Hour)
		if err := os.Chtimes(dir, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(prDir, prepareHead[:12])); err != nil {
		t.Errorf("current bundle missing: %v", err)
	}
	for _, gone := range keys[:2] {
		if _, err := os.Stat(filepath.Join(prDir, gone)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("old bundle %s still exists: %v", gone, err)
		}
	}
	for _, kept := range keys[2:] {
		if _, err := os.Stat(filepath.Join(prDir, kept)); err != nil {
			t.Errorf("kept bundle %s missing: %v", kept, err)
		}
	}
	for _, gone := range keys[:2] {
		want := run.Key("git", "update-ref", "-d", app.RefNamespace+"pr/7/"+gone)
		found := false
		for _, call := range runner.calls {
			if call == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("calls missing %q", want)
		}
	}
}

func TestBuildDirFlagAfterRef(t *testing.T) {
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"owner/repo#7", "--build-dir"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	want := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("stdout = %q, want only %q", got, want+"\n")
	}
}

func TestBuildDirDoesNotExtractSkill(t *testing.T) {
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, "data", "skill")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("skill directory exists after --build-dir: %v", err)
	}
}

func TestPrepareMergedWritesNothing(t *testing.T) {
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("MERGED")})
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts)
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

func TestPrepareReReviewWithoutPreviousObjects(t *testing.T) {
	prevHead := strings.Repeat("a", 40)
	prevKey := prevHead[:12]
	runner := &scriptedRunner{pr: metadataJSON("OPEN"), failDiffFrom: prevHead}
	opts, home := prepareOptions(t, runner)
	prevDir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prevKey)
	if err := os.MkdirAll(prevDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prevDir, "review.md"), []byte("old review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prevDir, "meta.json"), []byte(`{"head":"`+prevHead+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"--build-dir", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	dir := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	if _, err := os.Stat(filepath.Join(dir, "inter-diff.patch")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("inter-diff.patch exists after a failed diff: %v", err)
	}
	meta, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), `"re_review": true`) {
		t.Errorf("meta.json lost the re-review link:\n%s", meta)
	}
	summary, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- Re-review: yes", "inter-diff.patch not written", "bad object"} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("summary.md missing %q:\n%s", want, summary)
		}
	}
}
