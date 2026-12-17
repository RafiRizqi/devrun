package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/ui"
)

func init() {
	ui.Configure(true)
}

func appendLineCmd(file, text string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`echo %s>> "%s"`, text, file)
	}
	return fmt.Sprintf("echo %s >> %q", text, file)
}

func sleepCmd(seconds int) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("powershell -NoProfile -NonInteractive -Command \"Start-Sleep -Seconds %d\"", seconds)
	}
	return fmt.Sprintf("sleep %d", seconds)
}

func failCmd() string {
	if runtime.GOOS == "windows" {
		return "exit /b 1"
	}
	return "exit 1"
}

func printEnvCmd(key string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("echo %s=%%%s%%", key, key)
	}
	return fmt.Sprintf("echo %s=$%s", key, key)
}

func pwdCmd() string {
	if runtime.GOOS == "windows" {
		return "cd"
	}
	return "pwd"
}

func TestRun_SequentialAndDiamondRunsOnce(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "order.txt")

	cfg := &config.Config{
		Tasks: map[string]config.TaskConfig{
			"base": {Cmds: []string{appendLineCmd(logFile, "base")}},
			"a":    {Deps: []string{"base"}, Cmds: []string{appendLineCmd(logFile, "a")}},
			"b":    {Deps: []string{"base"}, Cmds: []string{appendLineCmd(logFile, "b")}},
			"app":  {Deps: []string{"a", "b"}, Cmds: []string{appendLineCmd(logFile, "app")}},
		},
	}

	var out bytes.Buffer
	results, err := Run(context.Background(), Options{
		WorkDir:  dir,
		Config:   cfg,
		FailFast: true,
		Stdout:   &out,
		Stderr:   &out,
	}, []string{"app"})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read order.txt: %v", err)
	}
	lines := strings.Fields(string(data))
	if len(lines) != 4 {
		t.Fatalf("expected 4 executions (diamond base once), got %v", lines)
	}
	if lines[0] != "base" || lines[len(lines)-1] != "app" {
		t.Fatalf("unexpected execution order: %v", lines)
	}
}

func TestRun_ParallelAndPrefixedLogs(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Tasks: map[string]config.TaskConfig{
			"p1": {Cmds: []string{sleepCmd(1), "echo hello-p1"}},
			"p2": {Cmds: []string{sleepCmd(1), "echo hello-p2"}},
			"all": {
				Deps:     []string{"p1", "p2"},
				Parallel: true,
			},
		},
	}

	var out bytes.Buffer
	_, err := Run(context.Background(), Options{
		WorkDir:  dir,
		Config:   cfg,
		FailFast: true,
		Stdout:   &out,
		Stderr:   &out,
	}, []string{"all"})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "[p1] hello-p1") {
		t.Fatalf("expected prefixed [p1] output, got:\n%s", output)
	}
	if !strings.Contains(output, "[p2] hello-p2") {
		t.Fatalf("expected prefixed [p2] output, got:\n%s", output)
	}
}

func TestRun_EnvInjectionAndTaskDir(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("FROM_DOTENV=alpha\nOVERRIDE_ME=from_dotenv\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	cfg := &config.Config{
		EnvFile: ".env",
		Env: map[string]string{
			"OVERRIDE_ME": "from_global",
		},
		Tasks: map[string]config.TaskConfig{
			"inspect": {
				Dir: "sub",
				Env: map[string]string{
					"OVERRIDE_ME": "from_task",
				},
				Cmds: []string{
					printEnvCmd("FROM_DOTENV"),
					printEnvCmd("OVERRIDE_ME"),
					pwdCmd(),
				},
			},
		},
	}

	var out bytes.Buffer
	_, err := Run(context.Background(), Options{
		WorkDir:  dir,
		Config:   cfg,
		FailFast: true,
		Stdout:   &out,
		Stderr:   &out,
	}, []string{"inspect"})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "FROM_DOTENV=alpha") {
		t.Fatalf("expected FROM_DOTENV=alpha in output:\n%s", output)
	}
	if !strings.Contains(output, "OVERRIDE_ME=from_task") {
		t.Fatalf("expected OVERRIDE_ME=from_task in output:\n%s", output)
	}
	if !strings.Contains(strings.ToLower(output), strings.ToLower(subDir)) {
		t.Fatalf("expected working dir %q in output:\n%s", subDir, output)
	}
}

func TestRun_DryRun(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "should_not_exist.txt")

	cfg := &config.Config{
		Tasks: map[string]config.TaskConfig{
			"create": {Cmds: []string{appendLineCmd(marker, "hi")}},
		},
	}

	var out bytes.Buffer
	_, err := Run(context.Background(), Options{
		WorkDir: dir,
		Config:  cfg,
		DryRun:  true,
		Stdout:  &out,
		Stderr:  &out,
	}, []string{"create"})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker file should not exist in dry-run")
	}
	if !strings.Contains(out.String(), "(dry-run)") {
		t.Fatalf("expected (dry-run) in output, got %q", out.String())
	}
}

func TestRun_FailFastCancelsSiblingsAndSkipsDependents(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Tasks: map[string]config.TaskConfig{
			"fast_fail": {Cmds: []string{failCmd()}},
			"slow":      {Cmds: []string{sleepCmd(15)}},
			"final":     {Deps: []string{"fast_fail", "slow"}, Parallel: true, Cmds: []string{"echo done"}},
		},
	}

	var out bytes.Buffer
	start := time.Now()
	results, err := Run(context.Background(), Options{
		WorkDir:  dir,
		Config:   cfg,
		FailFast: true,
		Stdout:   &out,
		Stderr:   &out,
	}, []string{"final"})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error from failing task, got nil")
	}
	if elapsed > 8*time.Second {
		t.Fatalf("fail-fast took too long (%v); sibling process was not cancelled promptly", elapsed)
	}

	var finalResult *TaskResult
	for i := range results {
		if results[i].Name == "final" {
			finalResult = &results[i]
		}
	}
	if finalResult == nil || !finalResult.Skipped {
		t.Fatalf("expected 'final' task to be skipped, got %+v", finalResult)
	}
}
