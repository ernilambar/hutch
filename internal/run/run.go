// Package run executes external commands through a single allowlisted runner.
package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ernilambar/hutch/internal/exit"
)

// Timeouts applied to every command.
const (
	defaultTimeout   = 60 * time.Second
	fetchTimeout     = 5 * time.Minute
	commandWaitDelay = 5 * time.Second
)

// Result is the outcome of a command that ran. A nonzero exit code is data:
// the caller decides whether it is a failure.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Fail returns an exit 5 error describing a command that exited nonzero,
// including its exit code and stderr. It returns nil for a zero exit, for
// callers where a nonzero exit is data.
func Fail(name string, args []string, result Result) error {
	if result.ExitCode == 0 {
		return nil
	}
	stderr := strings.TrimSpace(string(result.Stderr))
	if stderr == "" {
		return exit.Errorf(exit.Failure, "%s: exit %d", commandLine(name, args), result.ExitCode)
	}
	return exit.Errorf(exit.Failure, "%s: exit %d: %s", commandLine(name, args), result.ExitCode, stderr)
}

// Runner runs external commands. Every gh and git call in the program goes
// through one.
type Runner interface {
	// Run executes name with args in dir and returns its output and exit code.
	// The returned error reports a rejected, missing or timed out command; a
	// nonzero exit is returned in Result.
	Run(ctx context.Context, dir, name string, args ...string) (Result, error)
}

// Exec is the Runner that starts real processes. It never uses a shell.
type Exec struct{}

var _ Runner = Exec{}

// Run executes an allowlisted command under the per-command timeout.
func (Exec) Run(ctx context.Context, dir, name string, args ...string) (Result, error) {
	if err := check(name, args); err != nil {
		return Result{}, err
	}
	return execute(ctx, dir, timeoutFor(name, args), name, args...)
}

// timeoutFor returns the timeout for a command.
func timeoutFor(name string, args []string) time.Duration {
	if name == "git" && len(args) > 0 && args[0] == "fetch" {
		return fetchTimeout
	}
	return defaultTimeout
}

// execute runs name with args, killing it when timeout expires.
func execute(ctx context.Context, dir string, timeout time.Duration, name string, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = environment()
	cmd.WaitDelay = commandWaitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Result{}, commandError(name, args, timeout, ctxErr)
	}

	result := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return Result{}, exit.Errorf(exit.Failure, "%s: %v", commandLine(name, args), err)
		}
		result.ExitCode = exitErr.ExitCode()
	}
	return result, nil
}

// commandError converts a timeout or cancellation into an exit 5 error naming
// the command.
func commandError(name string, args []string, timeout time.Duration, ctxErr error) error {
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return exit.Errorf(exit.Failure, "%s: timed out after %s", commandLine(name, args), timeout)
	}
	return exit.Errorf(exit.Failure, "%s: %v", commandLine(name, args), ctxErr)
}

// LookPath reports the path of an executable, as exec.LookPath does. It keeps
// executable lookup inside this package.
func LookPath(name string) (string, error) { return exec.LookPath(name) }

// environment returns the process environment with prompts disabled and any
// ambient values for them replaced.
func environment() []string {
	env := os.Environ()
	kept := env[:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, "GIT_TERMINAL_PROMPT=") || strings.HasPrefix(kv, "GH_PROMPT_DISABLED=") {
			continue
		}
		kept = append(kept, kv)
	}
	return append(kept, "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1")
}

// commandLine renders a command for messages.
func commandLine(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}

// check rejects commands that are not allowlisted.
func check(name string, args []string) error {
	var err error
	switch name {
	case "gh":
		err = checkGH(args)
	case "git":
		err = checkGit(args)
	default:
		err = fmt.Errorf("%s is not an allowed command", name)
	}
	if err != nil {
		return exit.Errorf(exit.Failure, "%s: %v", commandLine(name, args), err)
	}
	return nil
}
