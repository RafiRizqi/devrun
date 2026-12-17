package doctor

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/RafiRizqi/devrun/internal/config"
)

func boolPtr(v bool) *bool { return &v }

func TestExtractSemverAndCompare(t *testing.T) {
	cases := []struct {
		input string
		want  Semver
		ok    bool
	}{
		{"go version go1.27.5 windows/amd64", Semver{1, 27, 5}, true},
		{"v20.11.0", Semver{20, 11, 0}, true},
		{"git version 2.45.2.windows.1", Semver{2, 45, 2}, true},
		{"1.21", Semver{1, 21, 0}, true},
		{"no version here", Semver{}, false},
	}

	for _, tc := range cases {
		got, ok := ExtractSemver(tc.input)
		if ok != tc.ok {
			t.Fatalf("ExtractSemver(%q): ok=%v, want %v", tc.input, ok, tc.ok)
		}
		if ok && got != tc.want {
			t.Fatalf("ExtractSemver(%q)=%v, want %v", tc.input, got, tc.want)
		}
	}

	if Compare(Semver{1, 22, 0}, Semver{1, 21, 0}) <= 0 {
		t.Fatal("expected 1.22.0 > 1.21.0")
	}
	if Compare(Semver{1, 21, 0}, Semver{1, 21, 0}) != 0 {
		t.Fatal("expected 1.21.0 == 1.21.0")
	}
	if Compare(Semver{1, 20, 5}, Semver{1, 21, 0}) >= 0 {
		t.Fatal("expected 1.20.5 < 1.21.0")
	}
}

func TestCheckPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	port := addr.Port

	ctx := context.Background()

	// While listening: expect=listening passes, expect=free fails.
	ok, _ := CheckPort(ctx, "127.0.0.1", port, "listening")
	if !ok {
		t.Fatalf("expected listening port %d to pass", port)
	}
	ok, _ = CheckPort(ctx, "127.0.0.1", port, "free")
	if ok {
		t.Fatalf("expected listening port %d to fail 'free' check", port)
	}

	_ = ln.Close()

	// After closing: expect=free passes, expect=listening fails.
	ok, _ = CheckPort(ctx, "127.0.0.1", port, "free")
	if !ok {
		t.Fatalf("expected closed port %d to pass 'free' check", port)
	}
	ok, _ = CheckPort(ctx, "127.0.0.1", port, "listening")
	if ok {
		t.Fatalf("expected closed port %d to fail 'listening' check", port)
	}
}

func TestRun_AllCategoriesAndOptionalWarnings(t *testing.T) {
	dir := t.TempDir()
	existingFile := filepath.Join(dir, "exists.txt")
	if err := os.WriteFile(existingFile, []byte("ok"), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	// Reserve a free ephemeral port by opening and closing it.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cfg := &config.Config{
		Doctor: config.DoctorConfig{
			Tools: []config.ToolCheck{
				{Name: "go", MinVersion: "1.20", Required: boolPtr(true)},
				{Name: "definitely-not-installed-xyz-tool", Required: boolPtr(false)},
			},
			Env: []config.EnvCheck{
				{Name: "APP_ENV", Required: boolPtr(true)},
				{Name: "OPTIONAL_VAR", Required: boolPtr(false)},
			},
			Files: []config.FileCheck{
				{Path: "exists.txt", Required: boolPtr(true)},
				{Path: "optional.txt", Required: boolPtr(false)},
			},
			Ports: []config.PortCheck{
				{Port: freePort, Host: "127.0.0.1", Expect: "free", Label: "TestPort", Required: boolPtr(true)},
			},
			Commands: []config.CommandCheck{
				{Name: "echo-ok", Cmd: "echo hello", Required: boolPtr(true)},
			},
		},
	}

	report := Run(context.Background(), cfg, Options{
		WorkDir: dir,
		Env: map[string]string{
			"APP_ENV": "development",
			"PATH":    os.Getenv("PATH"),
		},
	})

	if !report.OK {
		t.Fatalf("expected report.OK=true, got failed=%d results=%+v", report.Failed, report.Results)
	}
	if report.Passed != 5 {
		t.Fatalf("expected 5 passed checks, got %d (%+v)", report.Passed, report.Results)
	}
	if report.Warnings != 3 {
		t.Fatalf("expected 3 warnings, got %d (%+v)", report.Warnings, report.Results)
	}
	if report.Failed != 0 {
		t.Fatalf("expected 0 failures, got %d", report.Failed)
	}
}

func TestRun_RequiredFailureSetsOKFalse(t *testing.T) {
	cfg := &config.Config{
		Doctor: config.DoctorConfig{
			Env: []config.EnvCheck{
				{Name: "REQUIRED_SECRET", Required: boolPtr(true)},
			},
		},
	}

	report := Run(context.Background(), cfg, Options{
		WorkDir: t.TempDir(),
		Env:     map[string]string{},
	})

	if report.OK {
		t.Fatal("expected report.OK=false when a required check fails")
	}
	if report.Failed != 1 {
		t.Fatalf("expected 1 failure, got %d", report.Failed)
	}
}
