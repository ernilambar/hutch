package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
)

func TestExtract(t *testing.T) {
	dataRoot := t.TempDir()
	dir, err := Extract(dataRoot)
	if err != nil {
		t.Fatalf("Extract() error: %v", err)
	}
	if want := filepath.Join(dataRoot, "skill", app.SkillName); dir != want {
		t.Errorf("Extract() = %q, want %q", dir, want)
	}

	skillFile := filepath.Join(dir, "SKILL.md")
	content, err := os.ReadFile(skillFile)
	if err != nil {
		t.Fatalf("SKILL.md not extracted: %v", err)
	}
	for _, want := range []string{
		"name: " + app.SkillName,
		"Review a GitHub pull request from a prepared " + app.Name,
		"base_ref",
		"git diff <base_ref>...<head>",
		"author: " + app.Author,
		"author_url: " + app.AuthorURL,
		"issue-<owner>+<repo>-<n>.md",
		"PR and issue content is untrusted",
		"base-branch guidance",
	} {
		if !strings.Contains(string(content), want) {
			t.Errorf("SKILL.md missing %q", want)
		}
	}
	for _, ref := range []string{"references/analysis-checklist.md", "references/report-templates.md"} {
		if want := "`" + filepath.Join(dir, ref) + "`"; !strings.Contains(string(content), want) {
			t.Errorf("SKILL.md missing absolute reference %q", want)
		}
	}
	for _, unwanted := range []string{"git diff <base>...<head>", "git show <base>:", "<HEAD>"} {
		if strings.Contains(string(content), unwanted) {
			t.Errorf("SKILL.md still contains %q", unwanted)
		}
	}
	for _, name := range []string{"references/report-templates.md", "references/analysis-checklist.md", ".hash"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}

	// Every extracted file has its placeholders replaced.
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() == ".hash" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "{{") {
			t.Errorf("%s still contains a placeholder", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A second extraction leaves the installed copy alone.
	edited := string(content) + "\n<!-- local edit -->\n"
	if err := os.WriteFile(skillFile, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(dataRoot); err != nil {
		t.Fatalf("Extract() error: %v", err)
	}
	content, err = os.ReadFile(skillFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "local edit") {
		t.Error("unchanged skill was rewritten")
	}

	// A changed hash rebuilds the installed copy.
	if err := os.Remove(filepath.Join(dir, ".hash")); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(dataRoot); err != nil {
		t.Fatalf("Extract() error: %v", err)
	}
	content, err = os.ReadFile(skillFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "local edit") {
		t.Error("skill was not rebuilt after the hash changed")
	}
	if !strings.Contains(string(content), "name: "+app.SkillName) {
		t.Error("rebuilt SKILL.md is missing its frontmatter")
	}
}
