package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	runpkg "github.com/ernilambar/hutch/internal/run"
)

const testVersion = "9.9.9"

func testOptions(t *testing.T) Options {
	t.Helper()
	home := t.TempDir()
	return Options{
		Runner: &runpkg.Fake{Responses: map[string]runpkg.Result{
			runpkg.Key("gh", "--version"):      {Stdout: []byte("gh version 2.50.0\n")},
			runpkg.Key("git", "--version"):     {Stdout: []byte("git version 2.40.0\n")},
			runpkg.Key("gh", "auth", "status"): {},
		}},
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Getenv: func(key string) string {
			if key == "HOME" {
				return home
			}
			return ""
		},
		Now: func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) },
	}
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(context.Background(), testVersion, args, &out, &errb, testOptions(t))
	return out.String(), errb.String(), exit.Code(err)
}

func TestHelp(t *testing.T) {
	cases := [][]string{
		{},
		{"--help"},
		{"-h"},
		{"owner/repo#1", "--help"},
		{"owner/repo#1", "-h"},
		{"doctor", "--help"},
		{"doctor", "-h"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, errOut, code := runCLI(t, args...)
			if code != exit.OK {
				t.Fatalf("code = %d, want 0; stderr: %s", code, errOut)
			}
			if !strings.Contains(out, "Usage:") {
				t.Errorf("help not on stdout: %q", out)
			}
			if errOut != "" {
				t.Errorf("stderr not empty: %q", errOut)
			}
		})
	}
}

func TestRootHelpContent(t *testing.T) {
	out, _, _ := runCLI(t, "--help")
	for _, want := range []string{"Pull request reference:", "/pull/<N>", "<owner>/<repo>#<N>", "Exit codes:", "--build-dir", "--bundle-dir", "doctor", app.RefNamespace, "prune` removes them"} {
		if !strings.Contains(out, want) {
			t.Errorf("root help missing %q", want)
		}
	}
	if strings.Contains(out, "completion") {
		t.Error("completion command should be disabled")
	}
}

func TestConfigParseErrorHasNoHint(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("roots = [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Runner:   &runpkg.Fake{},
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Getenv: func(key string) string {
			if key == app.EnvHome {
				return home
			}
			return ""
		},
		Now: func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) },
	}
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testVersion, []string{"--build-dir", "owner/repo#1"}, &stdout, &stderr, opts)
	if exit.Code(err) != exit.Usage {
		t.Fatalf("code = %d, want %d (error %v)", exit.Code(err), exit.Usage, err)
	}
	if strings.Contains(stderr.String(), "see '"+app.Name+" --help'") {
		t.Errorf("stderr = %q, want no help hint", stderr.String())
	}
	if !strings.Contains(stderr.String(), "config.toml") {
		t.Errorf("stderr = %q, want the config path", stderr.String())
	}
}

func TestVersion(t *testing.T) {
	out, errOut, code := runCLI(t, "--version")
	if code != exit.OK || errOut != "" {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	if want := app.Name + " " + testVersion + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		code   int
		want   string
		noHint bool
	}{
		{"unknown flag", []string{"--nope"}, exit.Usage, "unknown flag", false},
		{"unknown subcommand flag", []string{"doctor", "--nope"}, exit.Usage, "unknown flag", false},
		{"build-dir flag on doctor", []string{"doctor", "--build-dir"}, exit.Usage, "unknown flag", false},
		{"bundle-dir flag on doctor", []string{"doctor", "--bundle-dir"}, exit.Usage, "unknown flag", false},
		{"path-only removed", []string{"--path-only"}, exit.Usage, "unknown flag", false},
		{"no -v shorthand", []string{"-v"}, exit.Usage, "unknown shorthand", false},
		{"typo subcommand", []string{"prepar"}, exit.Usage, "invalid ref", false},
		{"completion disabled", []string{"completion"}, exit.Usage, "invalid ref", false},
		{"too many args", []string{"a#1", "b#2"}, exit.Usage, "accepts at most 1 arg", false},
		{"removed verb with ref", []string{"prepare", "owner/repo#1"}, exit.Usage, "accepts at most 1 arg", false},
		{"removed verb alone", []string{"prompt"}, exit.Usage, "invalid ref", false},
		{"build-dir without ref", []string{"--build-dir"}, exit.Usage, "requires a pull request reference", false},
		{"bundle-dir without ref", []string{"--bundle-dir"}, exit.Usage, "requires a pull request reference", false},
		{"invalid ref", []string{"nope"}, exit.Usage, "invalid ref", false},
		{"build-dir invalid ref", []string{"--build-dir", "nope"}, exit.Usage, "invalid ref", false},
		{"bundle-dir invalid ref", []string{"--bundle-dir", "nope"}, exit.Usage, "invalid ref", false},
		{"bundle-dir with build-dir", []string{"--bundle-dir", "--build-dir", "owner/repo#1"}, exit.Usage, "none of the others can be", false},
		{"root without clone", []string{"owner/repo#1"}, exit.NoClone, "no local clone found", false},
		{"build-dir without clone", []string{"--build-dir", "https://github.com/o/r/pull/1"}, exit.NoClone, "no local clone found", false},
		{"bundle-dir without bundle", []string{"--bundle-dir", "owner/repo#1"}, exit.Usage, "no bundle for owner/repo#1", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, errOut, code := runCLI(t, tt.args...)
			if code != tt.code {
				t.Errorf("code = %d, want %d", code, tt.code)
			}
			if out != "" {
				t.Errorf("stdout not empty: %q", out)
			}
			if !strings.Contains(errOut, tt.want) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tt.want)
			}
			if n := strings.Count(errOut, app.Name+": "); n != 1 {
				t.Errorf("error printed %d times: %q", n, errOut)
			}
			if tt.code == exit.Usage && !tt.noHint && !strings.Contains(errOut, "see '"+app.Name+" --help'") {
				t.Errorf("stderr missing help hint: %q", errOut)
			}
			if tt.noHint && strings.Contains(errOut, "see '"+app.Name+" --help'") {
				t.Errorf("stderr has unexpected help hint: %q", errOut)
			}
		})
	}
}
