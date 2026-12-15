package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/bundle"
	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
)

// runBundleDir prints the existing bundle folder for a pull request without
// rebuilding it.
func runBundleDir(opts Options, arg string, stdout io.Writer) error {
	pr, err := ref.ParsePR(arg)
	if err != nil {
		return exit.Wrap(exit.Usage, err)
	}
	paths, err := config.Resolve(opts.Getenv)
	if err != nil {
		return err
	}
	prDir := bundle.PRDir(paths.Data, pr.Owner, pr.Repo, pr.Number)
	resolved, err := filepath.EvalSymlinks(filepath.Join(prDir, "latest"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			refText := fmt.Sprintf("%s#%d", pr.Repository, pr.Number)
			return exit.NoHintErrorf(exit.Usage,
				"no bundle for %s; run %s --build-dir %s first", refText, app.Name, refText)
		}
		return exit.Errorf(exit.Failure, "resolve bundle: %v", err)
	}
	_, err = fmt.Fprintln(stdout, resolved)
	return err
}
