package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafiRizqi/devrun/internal/doctor"
	"github.com/RafiRizqi/devrun/internal/ui"
)

func setupDoctorFixture(t *testing.T) (dir string, cfgPath string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte("APP_KEY=ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgYAML := `version: 1
doctor:
  files:
    - path: .env
    - path: ready.txt
      fix: "echo ready > ready.txt"
`
	cfgPath = filepath.Join(dir, "devrun.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, cfgPath
}

func runDoctorTestCmd(cfgPath string, stdin string, args ...string) (string, error) {
	ui.Configure(true)
	cmd := newDoctorCmd(&rootOptions{configPath: cfgPath})
	var out bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

func TestDoctorFix_JSONRequiresYes(t *testing.T) {
	dir, cfgPath := setupDoctorFixture(t)

	_, err := runDoctorTestCmd(cfgPath, "", "--fix", "--json")
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected error mentioning --yes, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(statErr) {
		t.Fatal("expected .env not to be created when --json without --yes fails")
	}
}

func TestDoctorFix_DeclinePromptSkipsFixes(t *testing.T) {
	dir, cfgPath := setupDoctorFixture(t)

	out, err := runDoctorTestCmd(cfgPath, "n\n", "--fix")
	if err == nil {
		t.Fatal("expected failing doctor error when fixes are declined")
	}
	if !strings.Contains(out, "Planned fixes:") || !strings.Contains(out, "Fixes skipped.") {
		t.Fatalf("expected confirmation prompt and skip message, got:\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(statErr) {
		t.Fatal("expected .env not to be created when user declines")
	}
}

func TestDoctorFix_ConfirmPromptAppliesFixes(t *testing.T) {
	dir, cfgPath := setupDoctorFixture(t)

	out, err := runDoctorTestCmd(cfgPath, "y\n", "--fix")
	if err != nil {
		t.Fatalf("expected doctor --fix to succeed after confirmation, got err=%v\nout:\n%s", err, out)
	}
	if !strings.Contains(out, "[applied fixes]") || !strings.Contains(out, "FIXED") {
		t.Fatalf("expected applied fixes in output, got:\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".env")); statErr != nil {
		t.Fatalf("expected .env to exist after fix: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ready.txt")); statErr != nil {
		t.Fatalf("expected ready.txt to exist after fix: %v", statErr)
	}
}

func TestDoctorFix_YesFlagAppliesNonInteractively(t *testing.T) {
	dir, cfgPath := setupDoctorFixture(t)

	out, err := runDoctorTestCmd(cfgPath, "", "--fix", "--yes", "--json")
	if err != nil {
		t.Fatalf("expected doctor --fix --yes --json to succeed, got err=%v\nout:\n%s", err, out)
	}

	var report doctor.Report
	if jsonErr := json.Unmarshal([]byte(out), &report); jsonErr != nil {
		t.Fatalf("invalid json output: %v\n%s", jsonErr, out)
	}
	if !report.OK || len(report.Fixes) != 2 {
		t.Fatalf("expected report.OK=true and 2 fixes, got %+v", report)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".env")); statErr != nil {
		t.Fatalf("expected .env to exist: %v", statErr)
	}
}
