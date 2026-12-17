package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/skill"
)

// runPrompt prepares the bundle and prints the paste-ready agent prompt.
func runPrompt(ctx context.Context, opts Options, arg string, stdout, stderr io.Writer) error {
	pr, err := ref.ParsePR(arg)
	if err != nil {
		return exit.Wrap(exit.Usage, err)
	}
	result, err := prepare(ctx, opts, arg, stderr)
	if err != nil {
		return err
	}

	skillDir, err := skill.Extract(result.DataRoot)
	if err != nil {
		return exit.Errorf(exit.Failure, "install skill: %v", err)
	}
	bundlePath, err := filepath.Abs(result.Bundle)
	if err != nil {
		return exit.Errorf(exit.Failure, "resolve bundle path: %v", err)
	}
	skillPath, err := filepath.Abs(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		return exit.Errorf(exit.Failure, "resolve skill path: %v", err)
	}

	display := result.RepositoryDisplay
	if display == "" {
		display = pr.String()
	}
	_, err = fmt.Fprintf(stdout, promptFormat, display, pr.Number, skillPath, bundlePath)
	return err
}

const promptFormat = `Review PR https://github.com/%s/pull/%d. Follow %s.
Bundle: %s
Start with summary.md. Save the review to review.md and maintainer notes to notes.md in the bundle.
`
