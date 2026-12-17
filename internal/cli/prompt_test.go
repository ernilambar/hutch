package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
)

func TestPromptUsesCanonicalRepositoryCasing(t *testing.T) {
	prJSON := strings.Replace(metadataJSON("OPEN"),
		`"title"`, `"url":"https://github.com/Owner/Repo/pull/7","title"`, 1)
	opts, home := prepareOptions(t, &scriptedRunner{pr: prJSON})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if want := "Review PR https://github.com/Owner/Repo/pull/7."; !strings.Contains(stdout.String(), want) {
		t.Errorf("stdout = %q, want it to contain %q", stdout.String(), want)
	}
	summaryPath := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12], "summary.md")
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# PR Owner/Repo#7"; !strings.Contains(string(summary), want) {
		t.Errorf("summary.md missing %q:\n%s", want, summary)
	}
}

func TestPromptPrintsBlock(t *testing.T) {
	opts, home := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}

	bundlePath := filepath.Join(home, "data", "reviews", "owner", "repo", "pr-7", prepareHead[:12])
	absBundle, err := filepath.Abs(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(home, "data", "skill", app.SkillName, "SKILL.md")
	absSkill, err := filepath.Abs(skillPath)
	if err != nil {
		t.Fatal(err)
	}

	want := "Review PR https://github.com/owner/repo/pull/7. Follow " + absSkill + ".\n" +
		"Bundle: " + absBundle + "\n" +
		"Start with summary.md. Save the review to review.md and maintainer notes to notes.md in the bundle.\n"
	if out := stdout.String(); out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}

	if _, err := os.Stat(absBundle); err != nil {
		t.Errorf("bundle not written: %v", err)
	}
	content, err := os.ReadFile(absSkill)
	if err != nil {
		t.Fatalf("skill not extracted: %v", err)
	}
	if !strings.Contains(string(content), "name: "+app.SkillName) {
		t.Errorf("SKILL.md frontmatter missing the skill name:\n%s", content)
	}
	if strings.Contains(string(content), "{{") {
		t.Error("SKILL.md still contains a placeholder")
	}
}
