package cli

import "github.com/spf13/cobra"

func newPromptCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "prompt <ref>",
		Short: "Build the review bundle and print a paste-ready agent prompt",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runPrompt(args[0])
		},
	}
}

func runPrompt(ref string) error {
	if err := checkRef(ref); err != nil {
		return err
	}
	return errNotImplemented("prompt")
}
