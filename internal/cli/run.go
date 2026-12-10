// Package cli builds the command tree.
package cli

import (
	"fmt"
	"io"

	"github.com/ernilambar/tern/internal/app"
	"github.com/ernilambar/tern/internal/exit"
)

// Run executes the command tree with args, writing output to stdout and
// messages to stderr. A returned error has already been printed.
func Run(version string, args []string, stdout, stderr io.Writer) error {
	if args == nil {
		// cobra falls back to os.Args when args is nil.
		args = []string{}
	}
	root := newRootCmd(version)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.Execute()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", app.Name, err)
		if exit.Code(err) == exit.Usage {
			_, _ = fmt.Fprintf(stderr, "see '%s --help'\n", app.Name)
		}
	}
	return err
}
