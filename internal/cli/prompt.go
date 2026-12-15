package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/skill"
)

func newPromptCmd(opts Options) *cobra.Command {
	return &cobra.Command{
		Use:   "prompt <pr-url>",
		Short: "Build the review bundle and print a paste-ready agent prompt",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPrompt(cmd.Context(), opts, args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
}

// runPrompt prepares the bundle and prints the terminal and agent blocks.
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
	clone, err := filepath.Abs(result.Clone)
	if err != nil {
		return exit.Errorf(exit.Failure, "resolve clone path: %v", err)
	}
	bundlePath, err := filepath.Abs(result.Bundle)
	if err != nil {
		return exit.Errorf(exit.Failure, "resolve bundle path: %v", err)
	}
	skillPath, err := filepath.Abs(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		return exit.Errorf(exit.Failure, "resolve skill path: %v", err)
	}

	_, err = fmt.Fprintf(stdout, promptFormat, shellQuote(clone), pr.Repository, pr.Number, skillPath, bundlePath)
	return err
}

// shellQuote quotes value as one POSIX shell word.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

const promptFormat = `# Run in terminal:
cd %s

# Paste into your agent:
Review PR https://github.com/%s/pull/%d. Follow %s.
Bundle: %s
Start with summary.md. Save the review to review.md in the bundle.
`
