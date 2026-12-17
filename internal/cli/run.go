package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/runner"
	"github.com/RafiRizqi/devrun/internal/ui"
)

func newRunCmd(root *rootOptions) *cobra.Command {
	var (
		checkFirst bool
		parallel   bool
		dryRun     bool
		noFailFast bool
	)

	cmd := &cobra.Command{
		Use:   "run <task...>",
		Short: "Run one or more tasks and their DAG dependencies",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workDir, err := loadConfigAndWorkDir(root.configPath)
			if err != nil {
				return err
			}

			if checkFirst {
				report, err := executeDoctor(cmd.Context(), cfg, workDir, root.envFile)
				if err != nil {
					return err
				}
				printDoctorReport(cmd.OutOrStdout(), report)
				fmt.Fprintln(cmd.OutOrStdout())
				if !report.OK {
					return fmt.Errorf("pre-run doctor check failed (%d failing check(s))", report.Failed)
				}
			}

			results, runErr := runner.Run(cmd.Context(), runner.Options{
				WorkDir:      workDir,
				Config:       cfg,
				ExtraEnvFile: root.envFile,
				Parallel:     parallel,
				DryRun:       dryRun,
				FailFast:     !noFailFast,
				Stdout:       cmd.OutOrStdout(),
				Stderr:       cmd.ErrOrStderr(),
			}, args)

			if len(results) > 0 {
				printRunSummary(cmd.OutOrStdout(), results)
			}
			return runErr
		},
	}

	cmd.Flags().BoolVar(&checkFirst, "check", false, "run environment doctor before executing tasks")
	cmd.Flags().BoolVarP(&parallel, "parallel", "p", false, "run ready tasks concurrently")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print commands without executing them")
	cmd.Flags().BoolVar(&noFailFast, "no-fail-fast", false, "continue independent branches when a task fails")
	return cmd
}

func printRunSummary(w io.Writer, results []runner.TaskResult) {
	fmt.Fprintf(w, "\n%s\n", ui.Bold("Execution Summary"))
	maxLen := 0
	for _, r := range results {
		if len(r.Name) > maxLen {
			maxLen = len(r.Name)
		}
	}

	for _, r := range results {
		var status string
		dur := r.Duration.Round(time.Millisecond).String()
		switch {
		case r.Skipped:
			status = ui.Warn("SKIP")
			dur = "-"
		case r.Err != nil:
			status = ui.Error("FAIL")
		default:
			status = ui.Success("PASS")
		}
		fmt.Fprintf(w, "  [%s] %-*s  %s\n", status, maxLen, r.Name, ui.Dim(dur))
	}
}
