package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/dag"
	"github.com/RafiRizqi/devrun/internal/shell"
	"github.com/RafiRizqi/devrun/internal/ui"
)

// Options configures task execution.
type Options struct {
	WorkDir      string
	Config       *config.Config
	ExtraEnvFile string
	Parallel     bool
	DryRun       bool
	FailFast     bool
	Stdout       io.Writer
	Stderr       io.Writer
}

// TaskResult captures the execution outcome of a single task.
type TaskResult struct {
	Name     string
	Duration time.Duration
	Err      error
	Skipped  bool
}

type taskDone struct {
	name     string
	duration time.Duration
	err      error
}

// Run plans and executes the target tasks and their dependencies.
func Run(ctx context.Context, opts Options, targets []string) ([]TaskResult, error) {
	if opts.Config == nil {
		return nil, fmt.Errorf("config is required")
	}
	if opts.WorkDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("get working directory: %w", err)
		}
		opts.WorkDir = wd
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	plan, err := dag.Plan(opts.Config.Tasks, targets)
	if err != nil {
		return nil, err
	}

	colorIdx := make(map[string]int, len(plan.Order))
	for i, name := range plan.Order {
		colorIdx[name] = i
	}

	remainingDeps := make(map[string]int, len(plan.Order))
	status := make(map[string]string, len(plan.Order))
	for _, name := range plan.Order {
		remainingDeps[name] = len(plan.Deps[name])
		status[name] = "pending"
	}

	var ready []string
	for _, name := range plan.Order {
		if remainingDeps[name] == 0 {
			ready = append(ready, name)
		}
	}
	sort.Strings(ready)

	canParallel := func(name string) bool {
		if opts.Parallel {
			return true
		}
		for _, parent := range plan.Dependents[name] {
			if opts.Config.Tasks[parent].Parallel {
				return true
			}
		}
		return false
	}

	var outMu sync.Mutex
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	doneCh := make(chan taskDone, len(plan.Order))
	resultsByName := make(map[string]TaskResult, len(plan.Order))

	active := 0
	sequentialRunning := false
	aborted := false
	var firstErr error

	launch := func(name string) {
		status[name] = "running"
		active++
		idx := colorIdx[name]
		go func() {
			start := time.Now()
			execErr := executeTask(runCtx, opts, name, idx, &outMu)
			doneCh <- taskDone{
				name:     name,
				duration: time.Since(start),
				err:      execErr,
			}
		}()
	}

	var markSkippedTransitive func(name string)
	markSkippedTransitive = func(name string) {
		for _, parent := range plan.Dependents[name] {
			if status[parent] == "pending" {
				status[parent] = "skipped"
				markSkippedTransitive(parent)
			}
		}
	}

	for active > 0 || (!aborted && runCtx.Err() == nil && len(ready) > 0) {
		if !aborted && runCtx.Err() == nil && !sequentialRunning && len(ready) > 0 {
			var nextReady []string
			for _, name := range ready {
				if status[name] != "pending" {
					continue
				}
				if active == 0 {
					if !canParallel(name) {
						sequentialRunning = true
					}
					launch(name)
					if sequentialRunning {
						// Do not launch more tasks alongside a sequential task.
						for _, rem := range ready {
							if status[rem] == "pending" {
								nextReady = append(nextReady, rem)
							}
						}
						break
					}
				} else if canParallel(name) {
					launch(name)
				} else {
					nextReady = append(nextReady, name)
				}
			}
			ready = nextReady
		}

		if active == 0 {
			break
		}

		ev := <-doneCh
		active--
		sequentialRunning = false

		resultsByName[ev.name] = TaskResult{
			Name:     ev.name,
			Duration: ev.duration,
			Err:      ev.err,
		}

		if ev.err != nil {
			status[ev.name] = "failed"
			if firstErr == nil {
				firstErr = ev.err
			}
			markSkippedTransitive(ev.name)
			if opts.FailFast {
				aborted = true
				cancel()
			}
			continue
		}

		status[ev.name] = "done"
		if !aborted && runCtx.Err() == nil {
			for _, parent := range plan.Dependents[ev.name] {
				if status[parent] != "pending" {
					continue
				}
				remainingDeps[parent]--
				if remainingDeps[parent] == 0 {
					ready = append(ready, parent)
				}
			}
			sort.Strings(ready)
		}
	}

	orderedResults := make([]TaskResult, 0, len(plan.Order))
	for _, name := range plan.Order {
		if res, ok := resultsByName[name]; ok {
			orderedResults = append(orderedResults, res)
		} else {
			orderedResults = append(orderedResults, TaskResult{
				Name:    name,
				Skipped: true,
			})
		}
	}

	if firstErr != nil {
		return orderedResults, firstErr
	}
	if ctx.Err() != nil {
		return orderedResults, ctx.Err()
	}
	return orderedResults, nil
}

func executeTask(ctx context.Context, opts Options, name string, colorIdx int, outMu *sync.Mutex) error {
	task := opts.Config.Tasks[name]

	mergedEnv, err := buildTaskEnv(opts.WorkDir, opts.Config, opts.ExtraEnvFile, task)
	if err != nil {
		return fmt.Errorf("task %q env: %w", name, err)
	}

	taskDir := opts.WorkDir
	if task.Dir != "" {
		if filepath.IsAbs(task.Dir) {
			taskDir = task.Dir
		} else {
			taskDir = filepath.Join(opts.WorkDir, task.Dir)
		}
	}

	shellName := opts.Config.Shell
	if task.Shell != "" {
		shellName = task.Shell
	}

	prefix := ui.TaskPrefix(name, colorIdx)
	stdoutPW := ui.NewPrefixWriter(opts.Stdout, outMu, prefix)
	stderrPW := ui.NewPrefixWriter(opts.Stderr, outMu, prefix)

	if opts.DryRun {
		for _, cmdStr := range task.Cmds {
			_, _ = fmt.Fprintf(stdoutPW, "(dry-run) [dir=%s] %s\n", taskDir, cmdStr)
		}
		_ = stdoutPW.Flush()
		return nil
	}

	for _, cmdStr := range task.Cmds {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		cmd := shell.BuildCommand(ctx, shellName, cmdStr)
		cmd.Dir = taskDir
		cmd.Env = mergedEnv
		cmd.Stdout = stdoutPW
		cmd.Stderr = stderrPW

		runErr := cmd.Run()
		_ = stdoutPW.Flush()
		_ = stderrPW.Flush()

		if runErr != nil {
			return fmt.Errorf("task %q failed running %q: %w", name, cmdStr, runErr)
		}
	}

	return nil
}

func buildTaskEnv(workDir string, cfg *config.Config, extraEnvFile string, task config.TaskConfig) ([]string, error) {
	var layers []map[string]string

	if cfg.EnvFile != "" {
		m, err := config.ParseDotEnv(resolvePath(workDir, cfg.EnvFile))
		if err != nil {
			return nil, err
		}
		layers = append(layers, m)
	}
	if len(cfg.Env) > 0 {
		layers = append(layers, cfg.Env)
	}
	if extraEnvFile != "" {
		m, err := config.ParseDotEnv(resolvePath(workDir, extraEnvFile))
		if err != nil {
			return nil, err
		}
		layers = append(layers, m)
	}
	if task.EnvFile != "" {
		m, err := config.ParseDotEnv(resolvePath(workDir, task.EnvFile))
		if err != nil {
			return nil, err
		}
		layers = append(layers, m)
	}
	if len(task.Env) > 0 {
		layers = append(layers, task.Env)
	}

	return config.MergeEnv(os.Environ(), layers...), nil
}

func resolvePath(base, p string) string {
	if filepath.IsAbs(p) || base == "" {
		return p
	}
	return filepath.Join(base, p)
}
