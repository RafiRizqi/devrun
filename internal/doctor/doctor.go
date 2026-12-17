package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/shell"
)

// CheckStatus represents the outcome of a single doctor check.
type CheckStatus string

const (
	StatusPass CheckStatus = "pass"
	StatusFail CheckStatus = "fail"
	StatusWarn CheckStatus = "warn"
)

// CheckResult records the outcome of one environment check.
type CheckResult struct {
	Category string      `json:"category"`
	Name     string      `json:"name"`
	Status   CheckStatus `json:"status"`
	Message  string      `json:"message"`
	Required bool        `json:"required"`
}

// Report aggregates all doctor check results.
type Report struct {
	Passed   int           `json:"passed"`
	Failed   int           `json:"failed"`
	Warnings int           `json:"warnings"`
	OK       bool          `json:"ok"`
	Results  []CheckResult `json:"results"`
}

// Options configures doctor execution.
type Options struct {
	WorkDir string
	Env     map[string]string
	Shell   string
}

// Run executes all configured doctor checks concurrently and returns a deterministic Report.
func Run(ctx context.Context, cfg *config.Config, opts Options) Report {
	if opts.WorkDir == "" {
		if wd, err := os.Getwd(); err == nil {
			opts.WorkDir = wd
		}
	}
	if opts.Env == nil {
		opts.Env = config.EnvSliceToMap(os.Environ())
	}

	var tasks []func() CheckResult

	for _, t := range cfg.Doctor.Tools {
		tool := t
		tasks = append(tasks, func() CheckResult {
			return checkTool(ctx, tool, opts)
		})
	}
	for _, e := range cfg.Doctor.Env {
		envCheck := e
		tasks = append(tasks, func() CheckResult {
			return checkEnv(envCheck, opts.Env)
		})
	}
	for _, f := range cfg.Doctor.Files {
		fileCheck := f
		tasks = append(tasks, func() CheckResult {
			return checkFile(fileCheck, opts.WorkDir)
		})
	}
	for _, p := range cfg.Doctor.Ports {
		portCheck := p
		tasks = append(tasks, func() CheckResult {
			return checkPortItem(ctx, portCheck)
		})
	}
	for _, c := range cfg.Doctor.Commands {
		cmdCheck := c
		tasks = append(tasks, func() CheckResult {
			return checkCommand(ctx, cmdCheck, opts)
		})
	}

	results := make([]CheckResult, len(tasks))
	var wg sync.WaitGroup
	for i, fn := range tasks {
		wg.Add(1)
		go func(idx int, runFn func() CheckResult) {
			defer wg.Done()
			results[idx] = runFn()
		}(i, fn)
	}
	wg.Wait()

	report := Report{
		Results: results,
	}
	for _, r := range results {
		switch r.Status {
		case StatusPass:
			report.Passed++
		case StatusWarn:
			report.Warnings++
		case StatusFail:
			report.Failed++
		}
	}
	report.OK = report.Failed == 0
	return report
}

func failOrWarn(required bool) CheckStatus {
	if required {
		return StatusFail
	}
	return StatusWarn
}

func checkTool(ctx context.Context, t config.ToolCheck, opts Options) CheckResult {
	req := config.IsRequired(t.Required)
	res := CheckResult{
		Category: "tools",
		Name:     t.Name,
		Required: req,
	}

	binPath, err := exec.LookPath(t.Name)
	if err != nil {
		res.Status = failOrWarn(req)
		res.Message = fmt.Sprintf("%q not found in PATH", t.Name)
		return res
	}

	if strings.TrimSpace(t.MinVersion) == "" {
		res.Status = StatusPass
		res.Message = fmt.Sprintf("found at %s", binPath)
		return res
	}

	wantVer, ok := ExtractSemver(t.MinVersion)
	if !ok {
		res.Status = failOrWarn(req)
		res.Message = fmt.Sprintf("invalid min_version %q", t.MinVersion)
		return res
	}

	args := t.VersionArgs
	if len(args) == 0 {
		if strings.EqualFold(t.Name, "go") {
			args = []string{"version"}
		} else {
			args = []string{"--version"}
		}
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, binPath, args...)
	cmd.Dir = opts.WorkDir
	if len(opts.Env) > 0 {
		cmd.Env = mapToEnvSlice(opts.Env)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		res.Status = failOrWarn(req)
		res.Message = fmt.Sprintf("failed to inspect version (%v)", err)
		return res
	}

	gotVer, ok := ExtractSemver(string(out))
	if !ok {
		res.Status = failOrWarn(req)
		res.Message = fmt.Sprintf("could not parse version from %q", strings.TrimSpace(string(out)))
		return res
	}

	if Compare(gotVer, wantVer) < 0 {
		res.Status = failOrWarn(req)
		res.Message = fmt.Sprintf("found v%s, requires >= v%s", gotVer, wantVer)
		return res
	}

	res.Status = StatusPass
	res.Message = fmt.Sprintf("v%s (>= v%s)", gotVer, wantVer)
	return res
}

func checkEnv(e config.EnvCheck, env map[string]string) CheckResult {
	req := config.IsRequired(e.Required)
	res := CheckResult{
		Category: "env",
		Name:     e.Name,
		Required: req,
	}

	val, found := lookupEnv(env, e.Name)
	if !found || strings.TrimSpace(val) == "" {
		res.Status = failOrWarn(req)
		if e.Desc != "" {
			res.Message = fmt.Sprintf("missing or empty (%s)", e.Desc)
		} else {
			res.Message = "missing or empty"
		}
		return res
	}

	res.Status = StatusPass
	if e.Desc != "" {
		res.Message = fmt.Sprintf("set (%s)", e.Desc)
	} else {
		res.Message = "set"
	}
	return res
}

func lookupEnv(env map[string]string, key string) (string, bool) {
	if v, ok := env[key]; ok {
		return v, true
	}
	if runtime.GOOS == "windows" {
		for k, v := range env {
			if strings.EqualFold(k, key) {
				return v, true
			}
		}
	}
	return "", false
}

func checkFile(f config.FileCheck, workDir string) CheckResult {
	req := config.IsRequired(f.Required)
	res := CheckResult{
		Category: "files",
		Name:     f.Path,
		Required: req,
	}

	target := f.Path
	if !filepath.IsAbs(target) && workDir != "" {
		target = filepath.Join(workDir, target)
	}

	info, err := os.Stat(target)
	if err != nil {
		res.Status = failOrWarn(req)
		if f.Desc != "" {
			res.Message = fmt.Sprintf("missing (%s)", f.Desc)
		} else {
			res.Message = "missing"
		}
		return res
	}

	kind := "file"
	if info.IsDir() {
		kind = "directory"
	}
	res.Status = StatusPass
	res.Message = fmt.Sprintf("%s exists", kind)
	return res
}

func checkPortItem(ctx context.Context, p config.PortCheck) CheckResult {
	req := config.IsRequired(p.Required)
	host := p.Host
	if host == "" {
		host = "127.0.0.1"
	}
	name := fmt.Sprintf("%s:%d", host, p.Port)
	if p.Label != "" {
		name = fmt.Sprintf("%s (%s:%d)", p.Label, host, p.Port)
	}

	ok, msg := CheckPort(ctx, host, p.Port, p.Expect)
	status := StatusPass
	if !ok {
		status = failOrWarn(req)
	}

	return CheckResult{
		Category: "ports",
		Name:     name,
		Status:   status,
		Message:  msg,
		Required: req,
	}
}

func checkCommand(ctx context.Context, c config.CommandCheck, opts Options) CheckResult {
	req := config.IsRequired(c.Required)
	res := CheckResult{
		Category: "commands",
		Name:     c.Name,
		Required: req,
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := shell.BuildCommand(cmdCtx, opts.Shell, c.Cmd)
	dir := opts.WorkDir
	if c.Dir != "" {
		if filepath.IsAbs(c.Dir) {
			dir = c.Dir
		} else {
			dir = filepath.Join(opts.WorkDir, c.Dir)
		}
	}
	cmd.Dir = dir
	if len(opts.Env) > 0 {
		cmd.Env = mapToEnvSlice(opts.Env)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		res.Status = failOrWarn(req)
		trimmed := strings.TrimSpace(string(out))
		if trimmed != "" {
			res.Message = fmt.Sprintf("failed (%v): %s", err, trimmed)
		} else {
			res.Message = fmt.Sprintf("failed (%v)", err)
		}
		return res
	}

	res.Status = StatusPass
	res.Message = "command succeeded"
	return res
}

func mapToEnvSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}
