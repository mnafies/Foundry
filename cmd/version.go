package cmd

import (
	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/version"
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the Foundry version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			cmd.Printf("%s %s\n", version.Name, version.Version)
		},
	}
}
