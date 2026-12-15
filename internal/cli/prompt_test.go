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

func TestPromptPrintsBlocks(t *testing.T) {
	opts, home, clone := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"prompt", "owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}

	absClone, err := filepath.Abs(clone)
	if err != nil {
		t.Fatal(err)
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

	out := stdout.String()
	parts := []string{
		"# Run in terminal:\ncd '" + absClone + "'\n",
		"# Paste into your agent:\nReview PR https://github.com/owner/repo/pull/7. Follow " + absSkill + ".\n",
		"Bundle: " + absBundle + "\n",
		"Start with summary.md. Save the review to review.md in the bundle.\n",
	}
	for _, want := range parts {
		if !strings.Contains(out, want) {
			t.Errorf("prompt output missing %q:\n%s", want, out)
		}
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

func TestShellQuote(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/tmp/api", "'/tmp/api'"},
		{"/tmp/my api", "'/tmp/my api'"},
		{"/tmp/bob's api", `'/tmp/bob'\''s api'`},
	}
	for _, tt := range tests {
		if got := shellQuote(tt.path); got != tt.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestRootRunsPrompt(t *testing.T) {
	opts, _, _ := prepareOptions(t, &scriptedRunner{pr: metadataJSON("OPEN")})
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), "test", []string{"owner/repo#7"}, &stdout, &stderr, opts); err != nil {
		t.Fatalf("Run() error: %v; stderr: %s", err, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "# Run in terminal:\ncd ") {
		t.Errorf("root output = %q, want the prompt block", stdout.String())
	}
}
