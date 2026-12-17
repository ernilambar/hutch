package run

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
)

func TestCheckAllowed(t *testing.T) {
	commands := [][]string{
		{"gh", "--version"},
		{"gh", "auth", "status"},
		{"gh", "pr", "view", "1", "--repo", "o/r", "--json", "title"},
		{"gh", "pr", "checks", "1", "--repo", "o/r", "--required"},
		{"gh", "issue", "view", "1", "--repo", "o/r", "--json", "title"},
		{"gh", "api", "repos/o/r"},
		{"gh", "api", "-X", "GET", "repos/o/r"},
		{"gh", "api", "--method=GET", "repos/o/r"},
		{"gh", "api", "-XGET", "repos/o/r"},
		{"gh", "api", "graphql", "-f", "query=query{viewer{login}}"},
		{"gh", "api", "graphql", "-f", `query=query { repository(owner: "o", name: "graphql-mutations") { name } }`},
		{"gh", "api", "graphql", "-f", "query=# mutation\nquery{viewer{login}}"},
		{"gh", "api", "graphql", "-f", "query=query ($mutationCount: Int){viewer{login}}"},
		{"gh", "api", "graphql", "-f", "query={ mutation }"},
		{"gh", "api", "graphql", "-f", "query=query{x}", "-f", "note=mutation"},
		{"gh", "api", "graphql?query=query{viewer{login}}"},
		{"gh", "api", "graphql", "--raw-field=query=query{viewer{login}}"},
		{"gh", "api", "graphql", "-fquery=query{viewer{login}}"},
		{"gh", "api", "graphql", "-f=query=query{viewer{login}}"},
		{"gh", "api", "graphql", "--raw-field", "query=query{viewer{login}}"},
		{"gh", "api", "graphql", "-f", "query=query A { viewer { login } } query B { viewer { name } }"},
		{"gh", "api", "graphql", "-f", `query=query { search(query: "} mutation {") { issueCount } }`},
		{"gh", "api", "graphql", "-f", "query=query { search(query: \"\"\"mutation\"\"\") { issueCount } }"},
		{"gh", "api", "graphql", "-f", "query=fragment F on Repository { name } query { viewer { login } }"},
		{"gh", "api", "-Haccept: application/json", "repos/o/r"},
		{"git", "--version"},
		{"git", "remote", "-v"},
		{"git", "remote", "--verbose"},
		{"git", "fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules", "--refmap=", "origin",
			"+refs/heads/main:" + app.RefNamespace + "base/main",
			"+refs/pull/7/head:" + app.RefNamespace + "pr/7/abcdef0"},
		{"git", "fetch", "--no-tags", "origin", "+refs/heads/main:" + app.RefNamespace + "base/main"},
		{"git", "update-ref", "-d", app.RefNamespace + "pr/7/abcdef012345"},
		{"git", "rev-parse", "--is-shallow-repository"},
		{"git", "rev-parse", "--show-toplevel"},
		{"git", "cat-file", "-e", "abc^{commit}"},
		{"git", "diff", "--numstat", "a...b"},
		{"git", "show", "base:path"},
		{"git", "ls-tree", "-r", "--name-only", "base"},
		{"git", "merge-base", "a", "b"},
		{"git", "check-attr", "--source=HEAD", "linguist-generated", "f"},
		{"git", "check-ref-format", "--branch", "main"},
		{"git", "grep", "-n", "pattern"},
		{"git", "log", "-1"},
	}
	for _, command := range commands {
		if err := check(command[0], command[1:]); err != nil {
			t.Errorf("check(%q) error: %v", command, err)
		}
	}
}

func TestCheckRejected(t *testing.T) {
	commands := [][]string{
		{"gh"},
		{"gh", "--version", "extra"},
		{"gh", "pr"},
		{"gh", "pr", "merge", "1"},
		{"gh", "pr", "checkout", "1"},
		{"gh", "pr", "review", "1"},
		{"gh", "pr", "close", "1"},
		{"gh", "issue", "comment", "1"},
		{"gh", "repo", "view", "o/r"},
		{"gh", "auth", "login"},
		{"gh", "search", "prs"},
		{"gh", "api"},
		{"gh", "api", "repos/o/r", "-X", "POST"},
		{"gh", "api", "repos/o/r", "-XPOST"},
		{"gh", "api", "repos/o/r", "-X=DELETE"},
		{"gh", "api", "repos/o/r", "--method", "DELETE"},
		{"gh", "api", "repos/o/r", "--method=PATCH"},
		{"gh", "api", "repos/o/r", "-f", "a=b"},
		{"gh", "api", "repos/o/r", "--input", "body.json"},
		{"gh", "api", "graphql", "--input", "q.json"},
		{"gh", "api", "graphql", "-F", "query=@q.graphql"},
		{"gh", "api", "graphql", "-f", "query=mutation{doIt}"},
		{"gh", "api", "graphql", "-f", "query=# comment\nmutation{doIt}"},
		{"gh", "api", "graphql", "-f", "query=\n  # comment\n  mutation{doIt}"},
		{"gh", "api", "graphql?query=mutation{a}"},
		{"gh", "api", "graphql", "-fquery=mutation{doIt}"},
		{"gh", "api", "graphql", "-f=query=mutation{doIt}"},
		{"gh", "api", "graphql", "--raw-field=query=mutation{doIt}"},
		{"gh", "api", "graphql", "--field=query=@q.graphql"},
		{"gh", "api", "graphql", "-F=query=@q.graphql"},
		{"gh", "api", "graphql", "-Fquery=@q.graphql"},
		{"gh", "api", "graphql", "-Fa=b"},
		{"gh", "api", "repos/o/r", "--raw-field=a=b"},
		{"gh", "api", "repos/o/r", "--field=a=b"},
		{"gh", "api", "repos/o/r", "-fa=b"},
		{"gh", "api", "repos/o/r", "-Fa=b"},
		{"gh", "api", "repos/o/r", "-f=a=b"},
		{"gh", "api", "repos/o/r", "-F=a=b"},
		{"gh", "api", "repos/o/r", "--raw-field", "a=b"},
		{"gh", "api", "repos/o/r", "--field", "a=b"},
		{"gh", "api", "repos/o/r/issues", "-if", "title=x"},
		{"gh", "api", "repos/o/r/issues", "-iF", "title=x"},
		{"gh", "api", "repos/o/r/issues", "-iXPOST"},
		{"gh", "api", "repos/o/r/issues", "-iX", "POST"},
		{"gh", "api", "graphql", "-f", "query={ viewer { login } }", "-iF", "x=@/etc/passwd"},
		{"gh", "api", "graphql", "-f", "query=query A { viewer { login } } mutation B { doIt }", "-f", "operationName=B"},
		{"gh", "api", "graphql", "-f", "query=query A { viewer { login } }\n# note\nmutation B { doIt }"},
		{"gh", "api", "graphql", "-f", `query=query A { a(x: "s") } mutation B { doIt }`},
		{"gh", "api", "graphql", "-f", "query=query A { a(x: \"\"\"s\\\"\"\"\"\"\") } mutation B { doIt }"},
		{"gh", "api", "graphql", "-f", "query=query A { a(x: \"\"\"unterminated) }"},
		{"git"},
		{"git", "checkout", "main"},
		{"git", "switch", "main"},
		{"git", "stash"},
		{"git", "reset", "--hard"},
		{"git", "pull"},
		{"git", "merge", "main"},
		{"git", "rebase", "main"},
		{"git", "commit", "-m", "x"},
		{"git", "push"},
		{"git", "clone", "url"},
		{"git", "-v"},
		{"git", "remote"},
		{"git", "remote", "add", "origin", "url"},
		{"git", "remote", "set-url", "origin", "url"},
		{"git", "remote", "remove", "origin"},
		{"git", "remote", "update"},
		{"git", "remote", "show", "origin"},
		{"git", "remote", "-v", "extra"},
		{"git", "fetch"},
		{"git", "fetch", "origin"},
		{"git", "fetch", "--no-tags", "origin"},
		{"git", "fetch", "origin", "--upload-pack=sh"},
		{"git", "fetch", "origin", "--upload-pack"},
		{"git", "fetch", "origin", "-u"},
		{"git", "fetch", "origin", "--exec=sh"},
		{"git", "fetch", "origin", "--prune"},
		{"git", "fetch", "origin", "+refs/heads/main:refs/heads/x"},
		{"git", "fetch", "origin", "+refs/heads/main:refs/tags/v9"},
		{"git", "fetch", "origin", "main"},
		{"git", "fetch", "origin", "+refs/heads/main:"},
		{"git", "fetch", "--refmap=+refs/heads/main:refs/remotes/origin/main", "origin"},
		{"git", "update-ref", "refs/heads/main", "HEAD"},
		{"git", "update-ref", "-d", "refs/heads/main"},
		{"git", "update-ref", "-d", "refs/remotes/origin/main"},
		{"git", "update-ref", "-d"},
		{"git", "diff", "--output=pwn"},
		{"git", "diff", "--output", "pwn"},
		{"git", "log", "--output=pwn"},
		{"git", "show", "--output=pwn"},
		{"git", "diff", "--ext-diff"},
		{"git", "show", "--textconv"},
		{"git", "grep", "-O"},
		{"git", "grep", "-Oless"},
		{"git", "grep", "-nO"},
		{"git", "grep", "-n", "pattern", "-O"},
		{"git", "grep", "--open-files-in-pager"},
		{"git", "grep", "--open-files-in-pager=less"},
		{"git", "grep", "--open-files", "x"},
		{"git", "grep", "--open", "x"},
		{"git", "grep", "--op=less", "x"},
		{"git", "diff", "--outp=pwn"},
		{"git", "log", "--out", "pwn"},
		{"rm", "-rf", "/"},
	}
	for _, command := range commands {
		err := check(command[0], command[1:])
		if err == nil {
			t.Errorf("check(%q) = nil, want error", command)
			continue
		}
		if got := exit.Code(err); got != exit.Failure {
			t.Errorf("check(%q) exit code = %d, want %d", command, got, exit.Failure)
		}
	}
}

func TestTimeoutFor(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want time.Duration
	}{
		{"git", []string{"fetch", "origin"}, fetchTimeout},
		{"git", []string{"diff"}, defaultTimeout},
		{"gh", []string{"pr", "view"}, defaultTimeout},
		{"git", nil, defaultTimeout},
	}
	for _, tt := range tests {
		if got := timeoutFor(tt.name, tt.args); got != tt.want {
			t.Errorf("timeoutFor(%q, %q) = %s, want %s", tt.name, tt.args, got, tt.want)
		}
	}
}

func TestExecuteTimeout(t *testing.T) {
	_, err := execute(context.Background(), t.TempDir(), 50*time.Millisecond, "sleep", "5")
	if err == nil {
		t.Fatal("execute() = nil, want timeout error")
	}
	if got := exit.Code(err); got != exit.Failure {
		t.Errorf("exit code = %d, want %d", got, exit.Failure)
	}
	if !strings.Contains(err.Error(), "timed out after") || !strings.Contains(err.Error(), "sleep") {
		t.Errorf("error = %q, want it to name the command and the timeout", err)
	}
}

func TestExecuteWaitDelay(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not installed")
	}
	start := time.Now()
	_, err := execute(context.Background(), t.TempDir(), 50*time.Millisecond, "sh", "-c", "sleep 8 & wait")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("execute() = nil, want timeout error")
	}
	if !strings.Contains(err.Error(), "timed out after") {
		t.Errorf("error = %q, want a timeout error", err)
	}
	if limit := commandWaitDelay + time.Second; elapsed > limit {
		t.Errorf("execute() took %s, want at most %s", elapsed, limit)
	}
}

func TestExecRuns(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	result, err := Exec{}.Run(context.Background(), t.TempDir(), "git", "--version")
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if result.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0; stderr: %s", result.ExitCode, result.Stderr)
	}
	if !strings.Contains(string(result.Stdout), "git version") {
		t.Errorf("Stdout = %q, want a git version", result.Stdout)
	}
}

func TestExecNonzeroExitIsData(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	// Outside a repository this exits 128.
	result, err := Exec{}.Run(context.Background(), t.TempDir(), "git", "rev-parse", "--verify", "missing")
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if result.ExitCode == 0 {
		t.Errorf("ExitCode = 0, want nonzero")
	}
	if len(result.Stderr) == 0 {
		t.Error("Stderr is empty, want git's message")
	}
}

func TestExecRejectsBeforeRunning(t *testing.T) {
	_, err := Exec{}.Run(context.Background(), t.TempDir(), "git", "checkout", "main")
	if err == nil {
		t.Fatal("Run() = nil, want error")
	}
	if got := exit.Code(err); got != exit.Failure {
		t.Errorf("exit code = %d, want %d", got, exit.Failure)
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Errorf("error = %q, want it to mention the allowlist", err)
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	t.Setenv("GH_PROMPT_DISABLED", "0")
	env := environment()
	counts := map[string]int{}
	for _, kv := range env {
		switch kv {
		case "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1":
			counts[kv]++
		case "GIT_TERMINAL_PROMPT=1", "GH_PROMPT_DISABLED=0":
			t.Errorf("ambient %q not replaced", kv)
		}
	}
	for _, want := range []string{"GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1"} {
		if counts[want] != 1 {
			t.Errorf("%q appears %d times, want 1", want, counts[want])
		}
	}
}

func TestFake(t *testing.T) {
	fetchArgs := []string{"fetch", "origin", "+refs/heads/main:" + app.RefNamespace + "base/main"}
	fake := &Fake{Responses: map[string]Result{
		Key("gh", "pr", "view", "1"): {Stdout: []byte("{}"), Stderr: []byte("warn"), ExitCode: 0},
		Key("git", fetchArgs...):     {ExitCode: 1, Stderr: []byte("boom")},
	}}

	result, err := fake.Run(context.Background(), "/repo", "gh", "pr", "view", "1")
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if string(result.Stdout) != "{}" || string(result.Stderr) != "warn" || result.ExitCode != 0 {
		t.Errorf("Run() = %+v, want the recorded result", result)
	}

	result, err = fake.Run(context.Background(), "/repo", "git", fetchArgs...)
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if result.ExitCode != 1 || string(result.Stderr) != "boom" {
		t.Errorf("Run() = %+v, want the recorded failure", result)
	}

	if _, err := fake.Run(context.Background(), "/repo", "gh", "--version"); err == nil {
		t.Error("Run() for an unrecorded command = nil, want error")
	}
	for _, command := range [][]string{{"gh", "pr", "merge", "1"}, {"git", "push"}} {
		if _, err := fake.Run(context.Background(), "/repo", command[0], command[1:]...); err == nil {
			t.Errorf("Run(%q) = nil, want allowlist rejection", command)
		} else if exit.Code(err) != exit.Failure {
			t.Errorf("Run(%q) exit code = %d, want %d", command, exit.Code(err), exit.Failure)
		}
	}

	want := []string{
		Key("gh", "pr", "view", "1"),
		Key("git", fetchArgs...),
		Key("gh", "--version"),
	}
	if strings.Join(fake.Calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("Calls = %q, want %q", fake.Calls, want)
	}
}

func TestFail(t *testing.T) {
	if err := Fail("git", []string{"diff"}, Result{}); err != nil {
		t.Errorf("Fail() for a zero exit = %v, want nil", err)
	}

	err := Fail("git", []string{"diff", "a...b"}, Result{ExitCode: 1, Stderr: []byte("boom\n")})
	if err == nil {
		t.Fatal("Fail() = nil, want error")
	}
	if got := exit.Code(err); got != exit.Failure {
		t.Errorf("exit code = %d, want %d", got, exit.Failure)
	}
	for _, want := range []string{"git diff a...b", "exit 1", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}

	err = Fail("gh", []string{"pr", "view"}, Result{ExitCode: 4})
	if err == nil || !strings.Contains(err.Error(), "exit 4") {
		t.Errorf("Fail() with empty stderr = %v, want an exit code message", err)
	}
	if strings.Contains(err.Error(), ": \n") {
		t.Errorf("Fail() = %q, want no dangling stderr separator", err)
	}
}
