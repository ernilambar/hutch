package cli

import "github.com/spf13/cobra"

func newPrepareCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "prepare <ref>",
		Short: "Build the review bundle and print its path",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := checkRef(args[0]); err != nil {
				return err
			}
			return errNotImplemented("prepare")
		},
	}
}
