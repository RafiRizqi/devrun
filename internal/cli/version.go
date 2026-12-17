package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

var (
	// Version is the semantic version of devrun, overridable via -ldflags.
	Version = "0.1.0"
	// Commit is the git commit hash, overridable via -ldflags.
	Commit = "dev"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print devrun version and Go runtime information",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "devrun %s (commit: %s, go: %s)\n", Version, Commit, runtime.Version())
		},
	}
}
