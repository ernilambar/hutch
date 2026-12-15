package cli

import (
	"github.com/spf13/cobra"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
)

func newRootCmd(version string, opts Options) *cobra.Command {
	root := &cobra.Command{
		Use:   app.Name + " <pr-ref>",
		Short: "Prepare a GitHub pull request for AI-assisted review",
		Long: `Prepare a GitHub pull request for AI-assisted review.

With a pull request reference, runs "` + app.Name + ` prompt <ref>". With no arguments, prints this help.

Pull request reference:
  https://github.com/<owner>/<repo>/pull/<N>
  <owner>/<repo>#<N>

Exit codes:
  0  success
  1  invalid arguments, pull request reference, or local state
  2  gh or git missing, outdated or not authenticated, or a doctor check failed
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
			return runPrompt(cmd.Context(), opts, args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	root.CompletionOptions.DisableDefaultCmd = true
	// Defined here so cobra does not add a -v shorthand.
	root.Flags().Bool("version", false, "print version")
	root.SetVersionTemplate(app.Name + " {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return exit.Wrap(exit.Usage, err)
	})

	root.AddCommand(newPrepareCmd(opts), newPromptCmd(opts), newDoctorCmd(opts))
	return root
}
