package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/bundle"
	"github.com/ernilambar/hutch/internal/exit"
	runpkg "github.com/ernilambar/hutch/internal/run"
)

func runWithOptions(t *testing.T, opts Options, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(context.Background(), testVersion, args, &out, &errb, opts)
	return out.String(), errb.String(), exit.Code(err)
}

func bundleDirOptions(t *testing.T) (Options, *runpkg.Fake, string) {
	t.Helper()
	home := t.TempDir()
	runner := &runpkg.Fake{}
	opts := Options{
		Runner:   runner,
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Getenv: func(key string) string {
			if key == app.EnvHome {
				return home
			}
			return ""
		},
	}
	return opts, runner, home
}

func writeBundleDir(t *testing.T, dataRoot, key string) string {
	t.Helper()
	dir := bundle.PRDir(dataRoot, "owner", "repo", 7)
	head := filepath.Join(dir, key)
	if err := os.MkdirAll(head, 0o755); err != nil {
		t.Fatal(err)
	}
	return head
}

func pointLatest(t *testing.T, dataRoot, key string) {
	t.Helper()
	latest := filepath.Join(bundle.PRDir(dataRoot, "owner", "repo", 7), "latest")
	if err := os.Remove(latest); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Symlink(key, latest); err != nil {
		t.Fatal(err)
	}
}

func resolvedDir(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestBundleDirPrintsExistingBundle(t *testing.T) {
	opts, runner, home := bundleDirOptions(t)
	dataRoot := filepath.Join(home, "data")
	head := "111111111111"
	dir := writeBundleDir(t, dataRoot, head)
	if err := os.WriteFile(filepath.Join(dir, "review.md"), []byte("review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pointLatest(t, dataRoot, head)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testVersion, []string{"--bundle-dir", "owner/repo#7"}, &stdout, &stderr, opts)
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if want := resolvedDir(t, dir) + "\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	if len(runner.Calls) != 0 {
		t.Errorf("runner calls = %q, want none", runner.Calls)
	}
}

func TestBundleDirWithoutReview(t *testing.T) {
	opts, _, home := bundleDirOptions(t)
	dataRoot := filepath.Join(home, "data")
	head := "111111111111"
	dir := writeBundleDir(t, dataRoot, head)
	pointLatest(t, dataRoot, head)

	stdout, stderr, code := runWithOptions(t, opts, "--bundle-dir", "owner/repo#7")
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, stderr)
	}
	if want := resolvedDir(t, dir) + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestBundleDirFollowsLatest(t *testing.T) {
	opts, _, home := bundleDirOptions(t)
	dataRoot := filepath.Join(home, "data")
	oldDir := writeBundleDir(t, dataRoot, "111111111111")
	newDir := writeBundleDir(t, dataRoot, "222222222222")
	pointLatest(t, dataRoot, "222222222222")

	stdout, stderr, code := runWithOptions(t, opts, "--bundle-dir", "owner/repo#7")
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, stderr)
	}
	if want := resolvedDir(t, newDir) + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if strings.Contains(stdout, resolvedDir(t, oldDir)) {
		t.Errorf("stdout = %q, want the newest bundle", stdout)
	}
}

func TestBundleDirFlagAfterRef(t *testing.T) {
	opts, _, home := bundleDirOptions(t)
	dataRoot := filepath.Join(home, "data")
	head := "111111111111"
	dir := writeBundleDir(t, dataRoot, head)
	pointLatest(t, dataRoot, head)

	stdout, stderr, code := runWithOptions(t, opts, "owner/repo#7", "--bundle-dir")
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, stderr)
	}
	if want := resolvedDir(t, dir) + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestBundleDirErrors(t *testing.T) {
	opts, runner, home := bundleDirOptions(t)
	refText := "owner/repo#7"
	noBundle := "no bundle for " + refText + "; run " + app.Name + " --build-dir " + refText + " first"
	tests := []struct {
		name   string
		args   []string
		want   string
		noHint bool
	}{
		{"no ref", []string{"--bundle-dir"}, "--bundle-dir requires a pull request reference", false},
		{"invalid ref", []string{"--bundle-dir", "nope"}, "invalid ref", false},
		{"with build-dir", []string{"--bundle-dir", "--build-dir", refText}, "none of the others can be", false},
		{"no bundle", []string{"--bundle-dir", refText}, noBundle, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := runWithOptions(t, opts, tt.args...)
			if code != exit.Usage {
				t.Errorf("code = %d, want %d", code, exit.Usage)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.want)
			}
			hasHint := strings.Contains(stderr, "see '"+app.Name+" --help'")
			if tt.noHint && hasHint {
				t.Errorf("stderr has unexpected help hint: %q", stderr)
			}
			if !tt.noHint && !hasHint {
				t.Errorf("stderr missing help hint: %q", stderr)
			}
		})
	}
	if len(runner.Calls) != 0 {
		t.Errorf("runner calls = %q, want none", runner.Calls)
	}
	if _, err := os.Stat(filepath.Join(home, "data")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("data root exists after failed bundle-dir: %v", err)
	}
}

func TestBundleDirIgnoresBrokenConfig(t *testing.T) {
	opts, runner, home := bundleDirOptions(t)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("roots = [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dataRoot := filepath.Join(home, "data")
	head := "111111111111"
	dir := writeBundleDir(t, dataRoot, head)
	pointLatest(t, dataRoot, head)

	stdout, stderr, code := runWithOptions(t, opts, "--bundle-dir", "owner/repo#7")
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, stderr)
	}
	if want := resolvedDir(t, dir) + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if len(runner.Calls) != 0 {
		t.Errorf("runner calls = %q, want none", runner.Calls)
	}
}
