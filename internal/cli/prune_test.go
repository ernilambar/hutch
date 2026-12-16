package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/bundle"
	"github.com/ernilambar/hutch/internal/exit"
	runpkg "github.com/ernilambar/hutch/internal/run"
)

// writeStaleBundle writes a 40-day-old bundle for pr-<number> whose meta.json
// points at clone.
func writeStaleBundle(t *testing.T, home string, number int, key, clone string) string {
	t.Helper()
	dataRoot := filepath.Join(home, ".local", "share", app.DirName)
	prDir := bundle.PRDir(dataRoot, "owner", "repo", number)
	dir := filepath.Join(prDir, key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(bundle.Meta{ClonePath: clone, BaseRef: app.RefNamespace + "base/main"})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	for name, data := range map[string][]byte{"meta.json": meta, "review.md": []byte("review\n")} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{dir, prDir} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return prDir
}

func runPruneCLI(t *testing.T, opts Options, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(context.Background(), testVersion, append([]string{"prune"}, args...), &out, &errb, opts)
	return out.String(), errb.String(), exit.Code(err)
}

func TestPrune(t *testing.T) {
	key := strings.Repeat("a", 12)
	headRef := app.RefNamespace + "pr/7/" + key
	baseRef := app.RefNamespace + "base/main"

	t.Run("dry run", func(t *testing.T) {
		home := t.TempDir()
		prDir := writeStaleBundle(t, home, 7, key, t.TempDir())
		fake := &runpkg.Fake{}
		opts := doctorOptions(home, nil)
		opts.Runner = fake
		out, errOut, code := runPruneCLI(t, opts, "--dry-run")
		if code != exit.OK {
			t.Fatalf("code = %d; stderr: %s", code, errOut)
		}
		if !strings.Contains(out, "would remove "+prDir+" (") || !strings.Contains(out, "; review.md)") ||
			!strings.Contains(out, "would delete 2 refs in ") || !strings.Contains(out, "would remove 1 pull request, ") {
			t.Errorf("stdout = %q", out)
		}
		if len(fake.Calls) != 0 {
			t.Errorf("dry run ran %q", fake.Calls)
		}
		if _, err := os.Stat(prDir); err != nil {
			t.Errorf("dry run removed %s: %v", prDir, err)
		}
	})

	t.Run("remove", func(t *testing.T) {
		home := t.TempDir()
		clone := t.TempDir()
		prDir := writeStaleBundle(t, home, 7, key, clone)
		fake := &runpkg.Fake{Responses: map[string]runpkg.Result{
			runpkg.Key("git", "update-ref", "-d", baseRef): {},
			runpkg.Key("git", "update-ref", "-d", headRef): {},
		}}
		opts := doctorOptions(home, nil)
		opts.Runner = fake
		out, errOut, code := runPruneCLI(t, opts)
		if code != exit.OK {
			t.Fatalf("code = %d; stderr: %s", code, errOut)
		}
		if !strings.Contains(out, "removed "+prDir) || !strings.Contains(out, "deleted 2 refs in "+clone+"\n") {
			t.Errorf("stdout = %q", out)
		}
		if len(fake.Calls) != 2 {
			t.Errorf("calls = %q, want two update-ref calls", fake.Calls)
		}
		if _, err := os.Stat(prDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists: %v", prDir, err)
		}
	})

	t.Run("missing clone", func(t *testing.T) {
		home := t.TempDir()
		missing := filepath.Join(t.TempDir(), "gone")
		prDir := writeStaleBundle(t, home, 7, key, missing)
		fake := &runpkg.Fake{}
		opts := doctorOptions(home, nil)
		opts.Runner = fake
		_, errOut, code := runPruneCLI(t, opts)
		if code != exit.OK {
			t.Fatalf("code = %d; stderr: %s", code, errOut)
		}
		if errOut != "skip refs in "+missing+": clone not found\n" {
			t.Errorf("stderr = %q", errOut)
		}
		if len(fake.Calls) != 0 {
			t.Errorf("calls = %q", fake.Calls)
		}
		if _, err := os.Stat(prDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists: %v", prDir, err)
		}
	})

	t.Run("nothing", func(t *testing.T) {
		out, errOut, code := runPruneCLI(t, doctorOptions(t.TempDir(), nil))
		if code != exit.OK || out != "nothing to prune\n" {
			t.Errorf("code = %d, stdout = %q, stderr = %q", code, out, errOut)
		}
	})
}

func TestPruneOlderThan(t *testing.T) {
	for _, arg := range []string{"0d", "-1h", "30", "xd", "1w"} {
		_, errOut, code := runPruneCLI(t, doctorOptions(t.TempDir(), nil), "--older-than", arg)
		if code != exit.Usage {
			t.Errorf("--older-than %s: code = %d, want %d; stderr: %s", arg, code, exit.Usage, errOut)
		}
	}
	for arg, want := range map[string]time.Duration{"30d": 30 * 24 * time.Hour, "12h": 12 * time.Hour} {
		got, err := parseAge(arg)
		if err != nil || got != want {
			t.Errorf("parseAge(%q) = %v, %v; want %v", arg, got, err, want)
		}
	}
}
