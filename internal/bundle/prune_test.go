package bundle

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
)

// writePruneBundle writes a head bundle in clone /clone with meta.json and the
// given agent-written files, all modified at mod.
func writePruneBundle(t *testing.T, dataRoot, owner, repo string, number int, key, base string, mod time.Time, authored ...string) {
	t.Helper()
	dir := filepath.Join(PRDir(dataRoot, owner, repo, number), key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(Meta{ClonePath: "/clone", BaseRef: app.RefNamespace + "base/" + base})
	if err != nil {
		t.Fatal(err)
	}
	files := append([]string{"meta.json"}, authored...)
	for _, name := range files {
		path := filepath.Join(dir, name)
		data := []byte("x\n")
		if name == "meta.json" {
			data = meta
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{dir, filepath.Dir(dir)} {
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPruneOlder(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour)
	recent := now.Add(-time.Hour)
	cutoff := now.Add(-30 * 24 * time.Hour)
	headA, headB, headC := strings.Repeat("a", 12), strings.Repeat("b", 12), strings.Repeat("c", 12)

	setup := func(t *testing.T) string {
		dataRoot := t.TempDir()
		// Stale, reviewed; base main is still used by pr-2.
		writePruneBundle(t, dataRoot, "owner", "repo", 1, headA, "main", old, "review.md", "notes.md")
		// Fresh: keeps pr-2 and base main.
		writePruneBundle(t, dataRoot, "owner", "repo", 2, headB, "main", recent)
		// Stale, alone in its owner; no kept bundle uses base release.
		writePruneBundle(t, dataRoot, "other", "tool", 3, headC, "release", old)
		// Old bundle, but notes.md edited recently: kept.
		writePruneBundle(t, dataRoot, "owner", "repo", 4, headA, "dev", old)
		notes := filepath.Join(PRDir(dataRoot, "owner", "repo", 4), headA, "notes.md")
		if err := os.WriteFile(notes, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(notes, recent, recent); err != nil {
			t.Fatal(err)
		}
		return dataRoot
	}
	// base/main stays because pr-2 still uses it.
	wantRefs := []string{
		app.RefNamespace + "base/release",
		app.RefNamespace + "pr/1/" + headA,
		app.RefNamespace + "pr/3/" + headC,
	}

	check := func(t *testing.T, dataRoot string, stale []StalePR, refs map[string][]string) {
		t.Helper()
		if len(stale) != 2 {
			t.Fatalf("stale = %+v, want pr-1 and pr-3", stale)
		}
		if stale[0].Dir != PRDir(dataRoot, "other", "tool", 3) || stale[1].Dir != PRDir(dataRoot, "owner", "repo", 1) {
			t.Errorf("stale dirs = %q, %q", stale[0].Dir, stale[1].Dir)
		}
		if got := strings.Join(stale[1].Authored, ","); got != "review.md,notes.md" {
			t.Errorf("pr-1 authored = %q", got)
		}
		if len(stale[0].Authored) != 0 || stale[1].Bytes == 0 {
			t.Errorf("stale = %+v", stale)
		}
		if got, want := strings.Join(refs["/clone"], " "), strings.Join(wantRefs, " "); got != want || len(refs) != 1 {
			t.Errorf("refs = %q, want /clone: %q", refs, want)
		}
	}

	t.Run("dry run", func(t *testing.T) {
		dataRoot := setup(t)
		stale, refs, err := PruneOlder(dataRoot, cutoff, now, true)
		if err != nil {
			t.Fatalf("PruneOlder() error: %v", err)
		}
		check(t, dataRoot, stale, refs)
		for _, item := range stale {
			if _, err := os.Stat(item.Dir); err != nil {
				t.Errorf("dry run removed %s: %v", item.Dir, err)
			}
		}
	})

	t.Run("remove", func(t *testing.T) {
		dataRoot := setup(t)
		stale, refs, err := PruneOlder(dataRoot, cutoff, now, false)
		if err != nil {
			t.Fatalf("PruneOlder() error: %v", err)
		}
		check(t, dataRoot, stale, refs)
		for _, gone := range []string{
			PRDir(dataRoot, "owner", "repo", 1),
			filepath.Join(dataRoot, "reviews", "other"),
		} {
			if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s still exists: %v", gone, err)
			}
		}
		for _, number := range []int{2, 4} {
			if _, err := os.Stat(PRDir(dataRoot, "owner", "repo", number)); err != nil {
				t.Errorf("pr-%d missing: %v", number, err)
			}
		}
	})
}
