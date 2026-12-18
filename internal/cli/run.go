package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/dag"
	"github.com/RafiRizqi/devrun/internal/runner"
	"github.com/RafiRizqi/devrun/internal/ui"
	"github.com/RafiRizqi/devrun/internal/watcher"
)

func newRunCmd(root *rootOptions) *cobra.Command {
	var (
		checkFirst    bool
		parallel      bool
		dryRun        bool
		noFailFast    bool
		watchMode     bool
		watchPatterns []string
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

			runOpts := runner.Options{
				WorkDir:      workDir,
				Config:       cfg,
				ExtraEnvFile: root.envFile,
				Parallel:     parallel,
				DryRun:       dryRun,
				FailFast:     !noFailFast,
				Stdout:       cmd.OutOrStdout(),
				Stderr:       cmd.ErrOrStderr(),
			}

			if watchMode || len(watchPatterns) > 0 {
				return runWatchMode(cmd.Context(), cfg, workDir, runOpts, args, watchPatterns)
			}

			results, runErr := runner.Run(cmd.Context(), runOpts, args)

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
	cmd.Flags().BoolVarP(&watchMode, "watch", "w", false, "re-run tasks automatically when matching files change")
	cmd.Flags().StringSliceVar(&watchPatterns, "watch-pattern", nil, "glob pattern(s) to watch (implies --watch)")
	return cmd
}

type runOutcome struct {
	results []runner.TaskResult
	err     error
}

func runWatchMode(ctx context.Context, cfg *config.Config, workDir string, runOpts runner.Options, args []string, cliPatterns []string) error {
	plan, err := dag.Plan(cfg.Tasks, args)
	if err != nil {
		return err
	}

	patterns, ignore := collectWatchConfig(cfg, plan.Order, cliPatterns)

	if runOpts.DryRun {
		results, runErr := runner.Run(ctx, runOpts, args)
		if len(results) > 0 {
			printRunSummary(runOpts.Stdout, results)
		}
		fmt.Fprintf(runOpts.Stdout, "\n%s %s\n", ui.Info("[watch]"), ui.Dim("patterns: "+strings.Join(patterns, ", ")))
		if len(ignore) > 0 {
			fmt.Fprintf(runOpts.Stdout, "%s %s\n", ui.Info("[watch]"), ui.Dim("ignore: "+strings.Join(ignore, ", ")))
		}
		return runErr
	}

	fmt.Fprintf(runOpts.Stdout, "%s Watching %s %s\n",
		ui.Info("[watch]"),
		strings.Join(patterns, ", "),
		ui.Dim("(Ctrl+C to stop)"),
	)

	changeCh := make(chan []string, 16)
	watchErrCh := make(chan error, 1)
	go func() {
		watchErrCh <- watcher.Watch(ctx, watcher.Options{
			Root:     workDir,
			Patterns: patterns,
			Ignore:   ignore,
		}, func(changed []string) {
			select {
			case changeCh <- changed:
			case <-ctx.Done():
			}
		})
	}()

	var (
		active   bool
		cancel   context.CancelFunc
		doneCh   chan runOutcome
	)

	startRun := func() {
		var runCtx context.Context
		runCtx, cancel = context.WithCancel(ctx)
		doneCh = make(chan runOutcome, 1)
		active = true
		go func() {
			results, err := runner.Run(runCtx, runOpts, args)
			doneCh <- runOutcome{results: results, err: err}
		}()
	}

	startRun()

	for {
		select {
		case <-ctx.Done():
			if active {
				cancel()
				<-doneCh
			}
			return nil

		case wErr := <-watchErrCh:
			if active {
				cancel()
				<-doneCh
			}
			return wErr

		case out := <-doneCh:
			active = false
			if len(out.results) > 0 {
				printRunSummary(runOpts.Stdout, out.results)
			}
			if out.err != nil {
				fmt.Fprintf(runOpts.Stderr, "%s %v\n", ui.Error("[watch] run failed:"), out.err)
			}
			fmt.Fprintf(runOpts.Stdout, "%s %s\n", ui.Info("[watch]"), ui.Dim("waiting for file changes..."))

		case changed := <-changeCh:
			summary := summarizeChanged(changed)
			if active {
				fmt.Fprintf(runOpts.Stdout, "\n%s change detected (%s) — restarting...\n", ui.Info("[watch]"), summary)
				cancel()
				<-doneCh
				active = false
			} else {
				fmt.Fprintf(runOpts.Stdout, "\n%s change detected (%s) — running...\n", ui.Info("[watch]"), summary)
			}
			startRun()
		}
	}
}

func collectWatchConfig(cfg *config.Config, order []string, cliPatterns []string) (patterns []string, ignore []string) {
	seenPat := make(map[string]bool)
	seenIgn := make(map[string]bool)

	addPat := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !seenPat[p] {
			seenPat[p] = true
			patterns = append(patterns, p)
		}
	}
	addIgn := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !seenIgn[p] {
			seenIgn[p] = true
			ignore = append(ignore, p)
		}
	}

	for _, p := range cliPatterns {
		addPat(p)
	}

	for _, name := range order {
		task := cfg.Tasks[name]
		if len(cliPatterns) == 0 {
			for _, p := range task.Watch {
				addPat(prefixTaskPattern(task.Dir, p))
			}
		}
		for _, p := range task.Ignore {
			addIgn(prefixTaskPattern(task.Dir, p))
		}
	}

	if len(patterns) == 0 {
		patterns = []string{"**/*"}
	}
	return patterns, ignore
}

func prefixTaskPattern(taskDir, pattern string) string {
	if taskDir == "" || filepath.IsAbs(taskDir) {
		return filepath.ToSlash(pattern)
	}
	return filepath.ToSlash(filepath.Join(taskDir, pattern))
}

func summarizeChanged(changed []string) string {
	if len(changed) <= 3 {
		return strings.Join(changed, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(changed[:3], ", "), len(changed)-3)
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
