package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
)

func newRootCmd(version string, opts Options) *cobra.Command {
	root := &cobra.Command{
		Use:   app.Name + " <pr-ref>",
		Short: "Prepare a GitHub pull request for AI-assisted review",
		Long: `Prepare a GitHub pull request for AI-assisted review.

With a pull request reference, builds the bundle and prints the paste-ready agent prompt.
With --build-dir, builds the bundle and prints only its folder.
With --bundle-dir, prints the existing bundle folder without rebuilding.
With no arguments, prints this help.

With a pull request reference, hutch fetches the base and head into its private
ref namespace ` + "`" + app.RefNamespace + "`" + ` in the clone; ` + "`" + app.Name + " prune`" + ` removes them.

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
			buildDir, err := cmd.Flags().GetBool("build-dir")
			if err != nil {
				return err
			}
			bundleDir, err := cmd.Flags().GetBool("bundle-dir")
			if err != nil {
				return err
			}
			if len(args) == 0 {
				if buildDir {
					return exit.Errorf(exit.Usage, "--build-dir requires a pull request reference")
				}
				if bundleDir {
					return exit.Errorf(exit.Usage, "--bundle-dir requires a pull request reference")
				}
				return cmd.Help()
			}
			if bundleDir {
				return runBundleDir(opts, args[0], cmd.OutOrStdout())
			}
			if buildDir {
				result, err := prepare(cmd.Context(), opts, args[0], cmd.ErrOrStderr())
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), result.Bundle)
				return err
			}
			return runPrompt(cmd.Context(), opts, args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	root.CompletionOptions.DisableDefaultCmd = true
	// Defined here so cobra does not add a -v shorthand.
	root.Flags().Bool("version", false, "print version")
	root.Flags().Bool("build-dir", false, "build the bundle and print its folder")
	root.Flags().Bool("bundle-dir", false, "print the existing bundle folder without rebuilding")
	root.MarkFlagsMutuallyExclusive("build-dir", "bundle-dir")
	root.SetVersionTemplate(app.Name + " {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return exit.Wrap(exit.Usage, err)
	})

	root.AddCommand(newDoctorCmd(opts))
	root.AddCommand(newPruneCmd(opts))
	return root
}
