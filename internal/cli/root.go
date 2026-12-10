package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/ernilambar/tern/internal/app"
	"github.com/ernilambar/tern/internal/exit"
)

func newRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   app.Name + " <ref>",
		Short: "Prepare a GitHub pull request for AI-assisted review",
		Long: `Prepare a GitHub pull request for AI-assisted review.

With a ref, runs "` + app.Name + ` prompt <ref>". With no arguments, prints this help.

Ref formats:
  https://github.com/<owner>/<repo>/pull/<N>
  <owner>/<repo>#<N>

Exit codes:
  0  success
  1  invalid arguments, ref or local state
  2  gh or git missing, outdated or not authenticated
  3  pull request is merged or closed
  4  no local clone found for the repository
  5  unexpected gh or git failure`,
		Args:          cobra.MaximumNArgs(1),
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return runPrompt(args[0])
		},
	}

	root.CompletionOptions.DisableDefaultCmd = true
	// Defined here so cobra does not add a -v shorthand.
	root.Flags().Bool("version", false, "print version")
	root.SetVersionTemplate(app.Name + " {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return exit.Wrap(exit.Usage, err)
	})

	root.AddCommand(newPrepareCmd(), newPromptCmd())
	return root
}

// checkRef rejects arguments that cannot be a PR ref, so a mistyped
// subcommand fails as an invalid ref.
func checkRef(ref string) error {
	if !strings.Contains(ref, "#") && !strings.Contains(ref, "/pull/") {
		return exit.Errorf(exit.Usage, "invalid ref %q", ref)
	}
	return nil
}

func errNotImplemented(name string) error {
	return exit.Errorf(exit.Usage, "%s: not implemented", name)
}
