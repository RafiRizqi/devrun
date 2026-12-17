package cli

import (
	"context"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/ui"
)

type rootOptions struct {
	configPath string
	noColor    bool
	envFile    string
}

// Execute builds the root command and runs it with the provided context.
func Execute(ctx context.Context) error {
	opts := &rootOptions{}

	rootCmd := &cobra.Command{
		Use:           "devrun",
		Short:         "DAG task runner and environment doctor for developer workflows",
		Long:          "devrun validates your local development environment and executes project tasks in parallel DAG order.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			ui.Configure(opts.noColor)
		},
	}

	rootCmd.PersistentFlags().StringVarP(&opts.configPath, "config", "c", "devrun.yaml", "path to devrun configuration file")
	rootCmd.PersistentFlags().BoolVar(&opts.noColor, "no-color", false, "disable colored output")
	rootCmd.PersistentFlags().StringVar(&opts.envFile, "env-file", "", "additional .env file to load")

	rootCmd.AddCommand(
		newInitCmd(opts),
		newListCmd(opts),
		newDoctorCmd(opts),
		newRunCmd(opts),
		newVersionCmd(),
	)

	return rootCmd.ExecuteContext(ctx)
}

func loadConfigAndWorkDir(configPath string) (*config.Config, string, error) {
	absCfg, err := filepath.Abs(configPath)
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load(absCfg)
	if err != nil {
		return nil, "", err
	}
	return cfg, filepath.Dir(absCfg), nil
}
