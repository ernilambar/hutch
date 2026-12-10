package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ernilambar/tern/internal/app"
	"github.com/ernilambar/tern/internal/exit"
)

const testVersion = "9.9.9"

func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(testVersion, args, &out, &errb)
	return out.String(), errb.String(), exit.Code(err)
}

func TestHelp(t *testing.T) {
	cases := [][]string{
		{},
		{"--help"},
		{"-h"},
		{"owner/repo#1", "--help"},
		{"owner/repo#1", "-h"},
		{"prepare", "--help"},
		{"prepare", "owner/repo#1", "-h"},
		{"prompt", "-h"},
		{"prompt", "owner/repo#1", "--help"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, errOut, code := run(t, args...)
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
	out, _, _ := run(t, "--help")
	for _, want := range []string{"<owner>/<repo>#<N>", "/pull/<N>", "Exit codes:", "prepare", "prompt"} {
		if !strings.Contains(out, want) {
			t.Errorf("root help missing %q", want)
		}
	}
	if strings.Contains(out, "completion") {
		t.Error("completion command should be disabled")
	}
}

func TestVersion(t *testing.T) {
	out, errOut, code := run(t, "--version")
	if code != exit.OK || errOut != "" {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	if want := app.Name + " " + testVersion + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown flag", []string{"--nope"}, "unknown flag"},
		{"unknown subcommand flag", []string{"prepare", "--nope", "owner/repo#1"}, "unknown flag"},
		{"no -v shorthand", []string{"-v"}, "unknown shorthand"},
		{"typo subcommand", []string{"prepar"}, "invalid ref"},
		{"completion disabled", []string{"completion"}, "invalid ref"},
		{"too many args", []string{"a#1", "b#2"}, "accepts at most 1 arg"},
		{"prepare missing ref", []string{"prepare"}, "accepts 1 arg"},
		{"prompt invalid ref", []string{"prompt", "nope"}, "invalid ref"},
		{"root stub", []string{"owner/repo#1"}, "not implemented"},
		{"prepare stub", []string{"prepare", "https://github.com/o/r/pull/1"}, "not implemented"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, errOut, code := run(t, tt.args...)
			if code != exit.Usage {
				t.Errorf("code = %d, want %d", code, exit.Usage)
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
			if !strings.Contains(errOut, "see '"+app.Name+" --help'") {
				t.Errorf("stderr missing help hint: %q", errOut)
			}
		})
	}
}
