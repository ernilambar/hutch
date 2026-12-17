package repo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/run"
)

var testRepo = ref.Repository{Owner: "owner", Repo: "repo"}

const testConfigPath = "/home/u/config"

type remote struct {
	name string
	url  string
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// cloneAt creates a clone named name under parent with the given remotes.
func cloneAt(t *testing.T, parent, name string, remotes ...remote) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-q", "-b", "main")
	for _, r := range remotes {
		runGit(t, dir, "remote", "add", r.name, r.url)
	}
	return dir
}

func newResolver(cfg config.Config) *Resolver {
	return &Resolver{
		Runner: run.Exec{},
		Config: cfg,
		Paths:  config.Paths{Config: testConfigPath, Data: "/home/u/data"},
	}
}

func TestResolveScansRoots(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	clone := cloneAt(t, root, "alpha", remote{"origin", "git@github.com:Owner/Repo.git"})

	got, warnings, err := newResolver(config.Config{Roots: []string{root}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != clone || got.Remote != "origin" {
		t.Errorf("Resolve() = %+v, want path %q remote origin", got, clone)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveUpstreamSSH(t *testing.T) {
	requireGit(t)
	parent := t.TempDir()
	clone := cloneAt(t, parent, "fork",
		remote{"origin", "https://github.com/someone/repo.git"},
		remote{"upstream", "git@github.com:owner/repo.git"},
	)

	got, _, err := newResolver(config.Config{Roots: []string{parent}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != clone || got.Remote != "upstream" {
		t.Errorf("Resolve() = %+v, want path %q remote upstream", got, clone)
	}
}

func TestResolveDepthTwo(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	group := filepath.Join(root, "group")
	if err := os.MkdirAll(group, 0o755); err != nil {
		t.Fatal(err)
	}
	clone := cloneAt(t, group, "alpha", remote{"origin", "https://github.com/owner/repo.git"})

	got, _, err := newResolver(config.Config{Roots: []string{root}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != clone || got.Remote != "origin" {
		t.Errorf("Resolve() = %+v, want path %q remote origin", got, clone)
	}
}

func TestResolveWarnsMissingRoot(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	clone := cloneAt(t, root, "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	missing := filepath.Join(t.TempDir(), "missing")

	got, warnings, err := newResolver(config.Config{Roots: []string{missing, root}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != clone {
		t.Errorf("Resolve() path = %q, want %q", got.Path, clone)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "cannot scan root "+missing) {
		t.Errorf("warnings = %q, want a missing-root warning", warnings)
	}
}

func TestResolveWarnsUnreadableRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read any directory")
	}
	requireGit(t)
	root := t.TempDir()
	clone := cloneAt(t, root, "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	got, warnings, err := newResolver(config.Config{Roots: []string{locked, root}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != clone {
		t.Errorf("Resolve() path = %q, want %q", got.Path, clone)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "cannot scan root "+locked) {
		t.Errorf("warnings = %q, want an unreadable-root warning", warnings)
	}
}

func TestResolveSymlinkedClone(t *testing.T) {
	requireGit(t)
	actualParent := t.TempDir()
	actual := cloneAt(t, actualParent, "real", remote{"origin", "https://github.com/owner/repo.git"})
	root := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(actual, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	got, warnings, err := newResolver(config.Config{Roots: []string{root}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != link {
		t.Errorf("Resolve() path = %q, want symlink path %q", got.Path, link)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveSkipsNonGitHubMirror(t *testing.T) {
	requireGit(t)
	mirrorRoot, githubRoot := t.TempDir(), t.TempDir()
	cloneAt(t, mirrorRoot, "mirror", remote{"origin", "git@gitlab.com:owner/repo.git"})
	githubClone := cloneAt(t, githubRoot, "alpha", remote{"origin", "https://github.com/owner/repo.git"})

	got, warnings, err := newResolver(config.Config{Roots: []string{mirrorRoot, githubRoot}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != githubClone || got.Remote != "origin" {
		t.Errorf("Resolve() = %+v, want GitHub clone %q", got, githubClone)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveExplicitMappingHostAlias(t *testing.T) {
	requireGit(t)
	explicit := cloneAt(t, t.TempDir(), "beta", remote{"origin", "git@gh:owner/repo.git"})
	cfg := config.Config{Repos: []config.Repo{{Repository: testRepo, Path: explicit}}}

	got, warnings, err := newResolver(cfg).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != explicit || got.Remote != "origin" {
		t.Errorf("Resolve() = %+v, want explicit path %q", got, explicit)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveMultipleClonesWarns(t *testing.T) {
	requireGit(t)
	firstRoot, secondRoot := t.TempDir(), t.TempDir()
	first := cloneAt(t, firstRoot, "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	second := cloneAt(t, secondRoot, "beta", remote{"upstream", "git@github.com:owner/repo.git"})

	got, warnings, err := newResolver(config.Config{Roots: []string{firstRoot, secondRoot}}).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != first {
		t.Errorf("Resolve() path = %q, want first root's clone %q", got.Path, first)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], second) {
		t.Errorf("warnings = %q, want one naming %q", warnings, second)
	}
}

func TestResolveExplicitMappingWins(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	scanned := cloneAt(t, root, "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	explicit := cloneAt(t, t.TempDir(), "beta", remote{"origin", "git@github.com:owner/repo.git"})

	cfg := config.Config{
		Roots: []string{root},
		Repos: []config.Repo{{Repository: testRepo, Path: explicit}},
	}
	got, warnings, err := newResolver(cfg).Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != explicit {
		t.Errorf("Resolve() path = %q, want explicit %q (not scanned %q)", got.Path, explicit, scanned)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveExplicitMappingInvalid(t *testing.T) {
	requireGit(t)
	path := t.TempDir()
	cfg := config.Config{Repos: []config.Repo{{Repository: testRepo, Path: path}}}
	_, _, err := newResolver(cfg).Resolve(context.Background(), testRepo)
	if err == nil {
		t.Fatal("Resolve() = nil, want error")
	}
	if got := exit.Code(err); got != exit.NoClone {
		t.Errorf("exit code = %d, want %d", got, exit.NoClone)
	}
	for _, want := range []string{path, "not a git clone", `"repos"`, testConfigPath} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestResolveExplicitMappingNoRemote(t *testing.T) {
	requireGit(t)
	tests := []struct {
		name    string
		remotes []remote
		wantURL string
	}{
		{
			name:    "https first remote",
			remotes: []remote{{"origin", "https://github.com/someone/other.git"}},
			wantURL: "https://github.com/owner/repo.git",
		},
		{
			name:    "ssh first remote",
			remotes: []remote{{"origin", "git@gitlab.com:someone/other.git"}},
			wantURL: "git@github.com:owner/repo.git",
		},
		{
			name:    "no remotes",
			remotes: nil,
			wantURL: "https://github.com/owner/repo.git",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := cloneAt(t, t.TempDir(), "fork", tt.remotes...)
			cfg := config.Config{Repos: []config.Repo{{Repository: testRepo, Path: path}}}
			_, _, err := newResolver(cfg).Resolve(context.Background(), testRepo)
			if err == nil {
				t.Fatal("Resolve() = nil, want error")
			}
			if got := exit.Code(err); got != exit.NoClone {
				t.Errorf("exit code = %d, want %d", got, exit.NoClone)
			}
			for _, want := range []string{
				path, "is a git clone but has no remote for owner/repo",
				"Run: git -C " + path + " remote add upstream " + tt.wantURL,
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), `"repos"`) {
				t.Errorf("error = %q, should not mention the repos entry", err)
			}
		})
	}
}

func TestResolveCurrentDirClone(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	clone := cloneAt(t, root, "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	sub := filepath.Join(clone, "nested", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	toplevel, err := filepath.EvalSymlinks(clone)
	if err != nil {
		t.Fatal(err)
	}

	resolver := newResolver(config.Config{Roots: []string{t.TempDir()}})
	resolver.WorkingDir = sub
	got, warnings, err := resolver.Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != toplevel || got.Remote != "origin" {
		t.Errorf("Resolve() = %+v, want path %q remote origin", got, toplevel)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestResolveCurrentDirFallsBackToScan(t *testing.T) {
	requireGit(t)
	other := cloneAt(t, t.TempDir(), "fork", remote{"origin", "https://github.com/someone/other.git"})
	root := t.TempDir()
	wanted := cloneAt(t, root, "alpha", remote{"origin", "https://github.com/owner/repo.git"})

	resolver := newResolver(config.Config{Roots: []string{root}})
	resolver.WorkingDir = other
	got, _, err := resolver.Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != wanted {
		t.Errorf("Resolve() path = %q, want scanned clone %q", got.Path, wanted)
	}
}

func TestResolveCurrentDirNoRemote(t *testing.T) {
	requireGit(t)
	clone := cloneAt(t, t.TempDir(), "fork", remote{"origin", "git@github.com:someone/other.git"})
	toplevel, err := filepath.EvalSymlinks(clone)
	if err != nil {
		t.Fatal(err)
	}

	resolver := newResolver(config.Config{Roots: []string{t.TempDir()}})
	resolver.WorkingDir = clone
	_, _, err = resolver.Resolve(context.Background(), testRepo)
	if err == nil {
		t.Fatal("Resolve() = nil, want error")
	}
	if got := exit.Code(err); got != exit.NoClone {
		t.Errorf("exit code = %d, want %d", got, exit.NoClone)
	}
	for _, want := range []string{
		"no local clone found for owner/repo",
		"If " + toplevel + " is a clone of a fork, run: git -C " + toplevel + " remote add upstream git@github.com:owner/repo.git",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestResolveEmptyConfigSkipsCurrentDir(t *testing.T) {
	requireGit(t)
	clone := cloneAt(t, t.TempDir(), "alpha", remote{"origin", "https://github.com/owner/repo.git"})

	resolver := newResolver(config.Config{})
	resolver.WorkingDir = clone
	_, _, err := resolver.Resolve(context.Background(), testRepo)
	if err == nil {
		t.Fatal("Resolve() = nil, want error")
	}
	if got := exit.Code(err); got != exit.NoClone {
		t.Errorf("exit code = %d, want %d", got, exit.NoClone)
	}
	if !strings.Contains(err.Error(), "no local clone found") {
		t.Errorf("error = %q, want no local clone found", err)
	}
}

func TestResolveMappingWinsOverCurrentDir(t *testing.T) {
	requireGit(t)
	cwdClone := cloneAt(t, t.TempDir(), "alpha", remote{"origin", "https://github.com/owner/repo.git"})
	explicit := cloneAt(t, t.TempDir(), "beta", remote{"origin", "git@github.com:owner/repo.git"})

	cfg := config.Config{Repos: []config.Repo{{Repository: testRepo, Path: explicit}}}
	resolver := newResolver(cfg)
	resolver.WorkingDir = cwdClone
	got, _, err := resolver.Resolve(context.Background(), testRepo)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}
	if got.Path != explicit {
		t.Errorf("Resolve() path = %q, want mapped clone %q", got.Path, explicit)
	}
}

func TestResolveNoClone(t *testing.T) {
	root := t.TempDir()
	_, _, err := newResolver(config.Config{Roots: []string{root}}).Resolve(context.Background(), testRepo)
	if err == nil {
		t.Fatal("Resolve() = nil, want error")
	}
	if got := exit.Code(err); got != exit.NoClone {
		t.Errorf("exit code = %d, want %d", got, exit.NoClone)
	}
	for _, want := range []string{"no local clone found", `"owner/repo"`, "[repos]", testConfigPath, "fork clone works once it has a remote for the target"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestResolveShallow(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := &run.Fake{Responses: map[string]run.Result{
		run.Key("git", "remote", "-v"): {
			Stdout: []byte("origin\thttps://github.com/owner/repo.git (fetch)\n" +
				"origin\thttps://github.com/owner/repo.git (push)\n"),
		},
		run.Key("git", "rev-parse", "--is-shallow-repository"): {Stdout: []byte("true\n")},
	}}
	cfg := config.Config{Repos: []config.Repo{{Repository: testRepo, Path: dir}}}
	resolver := &Resolver{Runner: fake, Config: cfg, Paths: config.Paths{Config: testConfigPath}}

	_, _, err := resolver.Resolve(context.Background(), testRepo)
	if err == nil {
		t.Fatal("Resolve() = nil, want error")
	}
	if got := exit.Code(err); got != exit.Usage {
		t.Errorf("exit code = %d, want %d", got, exit.Usage)
	}
	for _, want := range []string{"shallow", "git fetch --unshallow origin"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestRemoteMatches(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"git@github.com:owner/repo.git", true},
		{"git@github.com:Owner/Repo", true},
		{"ssh://git@github.com/owner/repo.git", true},
		{"https://github.com/owner/repo", true},
		{"https://github.com/owner/repo.git", true},
		{"https://github.com/owner/repo.git/", true},
		{"http://github.com/owner/repo", true},
		{"git://github.com/owner/repo.git", true},
		{"https://user@github.com/owner/repo.git", true},
		{"https://github.com:443/owner/repo.git", true},
		{"https://user@example.com/mirror/owner/repo.git", false},
		{"https://gitlab.com/owner/repo.git", false},
		{"git@gitlab.com:owner/repo.git", false},
		{"git@gh:owner/repo.git", false},
		{"https://github.com/OWNER/REPO.git", true},
		{"https://github.com/notowner/repo", false},
		{"git@github.com:owner/other.git", false},
		{"https://github.com/owner/repo2", false},
		{"/home/u/code/owner/repo", false},
		{"../owner/repo", false},
		{"https://github.com/owner/repo.git?x=1", false},
		{"", false},
		{"https://github.com/owner", false},
	}
	for _, tt := range tests {
		if got := remoteMatches(tt.url, testRepo); got != tt.want {
			t.Errorf("remoteMatches(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestParseRemoteLine(t *testing.T) {
	tests := []struct {
		line     string
		wantName string
		wantURL  string
		wantOK   bool
	}{
		{"origin\thttps://github.com/owner/repo.git (fetch)", "origin", "https://github.com/owner/repo.git", true},
		{"origin\thttps://github.com/owner/repo.git (fetch) [blob:none]", "origin", "https://github.com/owner/repo.git", true},
		{"origin\tgit@github.com:owner/repo.git (fetch) [blob:none]", "origin", "git@github.com:owner/repo.git", true},
		{"upstream\tgit@github.com:owner/repo.git (push)", "", "", false},
		{"origin\thttps://github.com/owner/repo.git (fetch)extra", "", "", false},
		{"no tabs", "", "", false},
		{"\t (fetch)", "", "", false},
		{"origin\t (fetch)", "", "", false},
	}
	for _, tt := range tests {
		name, url, ok := parseRemoteLine(tt.line)
		if name != tt.wantName || url != tt.wantURL || ok != tt.wantOK {
			t.Errorf("parseRemoteLine(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tt.line, name, url, ok, tt.wantName, tt.wantURL, tt.wantOK)
		}
	}
}

func TestNoRemoteCommandQuotesPath(t *testing.T) {
	tests := map[string]string{
		"/home/me/code/repo": "git -C /home/me/code/repo remote add upstream https://github.com/owner/repo.git",
		"/home/me/my code":   "git -C '/home/me/my code' remote add upstream https://github.com/owner/repo.git",
		"/home/me/it's":      `git -C '/home/me/it'\''s' remote add upstream https://github.com/owner/repo.git`,
	}
	for path, want := range tests {
		e := &noRemoteError{Path: path, Repository: testRepo}
		if got := e.command(); got != want {
			t.Errorf("command(%q) = %q, want %q", path, got, want)
		}
	}
}
