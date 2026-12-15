// Package cli builds the command tree.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

// Options are the process dependencies of the commands.
type Options struct {
	Runner   run.Runner
	LookPath func(string) (string, error)
	Getenv   func(string) string
	Now      func() time.Time
}

// DefaultOptions returns the dependencies used in normal runs.
func DefaultOptions() Options {
	return Options{
		Runner:   run.Exec{},
		LookPath: run.LookPath,
		Getenv:   os.Getenv,
		Now:      time.Now,
	}
}

// Run executes the command tree with args, writing output to stdout and
// messages to stderr. A returned error has already been printed.
func Run(ctx context.Context, version string, args []string, stdout, stderr io.Writer, opts Options) error {
	if args == nil {
		// cobra falls back to os.Args when args is nil.
		args = []string{}
	}
	root := newRootCmd(version, opts)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.ExecuteContext(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", app.Name, err)
		if exit.Code(err) == exit.Usage && !exit.SuppressHint(err) {
			_, _ = fmt.Fprintf(stderr, "see '%s --help'\n", app.Name)
		}
	}
	return err
}
