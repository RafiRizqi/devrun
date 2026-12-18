package scaffold

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/RafiRizqi/devrun/internal/config"
)

func loadGeneratedConfig(t *testing.T, yamlContent string) *config.Config {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "devrun.yaml")
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatalf("write generated yaml: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed on generated YAML:\n%s\nerr: %v", yamlContent, err)
	}
	return cfg
}

func TestDetect_GoProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Detect(dir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}
	if !reflect.DeepEqual(res.Stacks, []string{"go"}) {
		t.Fatalf("got stacks %v, want [go]", res.Stacks)
	}
	if res.HasEnvExample {
		t.Fatal("expected HasEnvExample=false")
	}

	cfg := loadGeneratedConfig(t, res.YAML)
	for _, name := range []string{"fmt", "vet", "test", "check", "build"} {
		if _, ok := cfg.Tasks[name]; !ok {
			t.Fatalf("expected Go task %q in %+v", name, cfg.Tasks)
		}
	}
	if len(cfg.Doctor.Tools) < 2 || cfg.Doctor.Tools[0].Name != "go" {
		t.Fatalf("unexpected tools: %+v", cfg.Doctor.Tools)
	}
}

func TestDetect_NodeNPMAndPNPM(t *testing.T) {
	t.Run("npm", func(t *testing.T) {
		dir := t.TempDir()
		pkg := `{"name":"web","scripts":{"dev":"vite","lint":"eslint .","test":"vitest","build":"vite build","unused":"echo hi"}}`
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o600); err != nil {
			t.Fatal(err)
		}

		res, err := Detect(dir)
		if err != nil {
			t.Fatalf("Detect failed: %v", err)
		}
		if !reflect.DeepEqual(res.Stacks, []string{"node"}) {
			t.Fatalf("got stacks %v, want [node]", res.Stacks)
		}

		cfg := loadGeneratedConfig(t, res.YAML)
		for _, name := range []string{"dev", "lint", "test", "build", "check"} {
			if _, ok := cfg.Tasks[name]; !ok {
				t.Fatalf("expected task %q", name)
			}
		}
		if _, ok := cfg.Tasks["unused"]; ok {
			t.Fatal("did not expect non-standard script 'unused' to become a task")
		}
		if cfg.Tasks["test"].Cmds[0] != "npm run test" {
			t.Fatalf("got test cmd %q, want 'npm run test'", cfg.Tasks["test"].Cmds[0])
		}
	})

	t.Run("pnpm", func(t *testing.T) {
		dir := t.TempDir()
		pkg := `{"name":"web","scripts":{"dev":"next dev","test":"jest"}}`
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte("lockfileVersion: '9.0'\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		res, err := Detect(dir)
		if err != nil {
			t.Fatalf("Detect failed: %v", err)
		}
		cfg := loadGeneratedConfig(t, res.YAML)

		hasPNPMTool := false
		for _, tool := range cfg.Doctor.Tools {
			if tool.Name == "pnpm" {
				hasPNPMTool = true
			}
		}
		if !hasPNPMTool {
			t.Fatalf("expected pnpm in doctor.tools: %+v", cfg.Doctor.Tools)
		}
		if cfg.Tasks["dev"].Cmds[0] != "pnpm run dev" {
			t.Fatalf("got dev cmd %q, want 'pnpm run dev'", cfg.Tasks["dev"].Cmds[0])
		}
		if !strings.Contains(res.YAML, "pnpm install") {
			t.Fatalf("expected pnpm install fix hint in YAML:\n%s", res.YAML)
		}
	})
}

func TestDetect_Python(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname='demo'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "uv.lock"), []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Detect(dir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}
	if !reflect.DeepEqual(res.Stacks, []string{"python"}) {
		t.Fatalf("got stacks %v, want [python]", res.Stacks)
	}

	cfg := loadGeneratedConfig(t, res.YAML)
	if cfg.Tasks["test"].Cmds[0] != "uv run pytest" {
		t.Fatalf("got python test cmd %q, want 'uv run pytest'", cfg.Tasks["test"].Cmds[0])
	}
}

func TestDetect_MultiStackAndEnvExample(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/combo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"test":"vitest","build":"vite build"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte("PORT=8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Detect(dir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}
	if !res.HasEnvExample {
		t.Fatal("expected HasEnvExample=true")
	}
	if !reflect.DeepEqual(res.Stacks, []string{"go", "node"}) {
		t.Fatalf("got stacks %v, want [go node]", res.Stacks)
	}

	cfg := loadGeneratedConfig(t, res.YAML)
	if cfg.EnvFile != ".env" {
		t.Fatalf("expected env_file '.env', got %q", cfg.EnvFile)
	}

	// Colliding test & build tasks should be prefixed with stack name.
	for _, expected := range []string{"go-test", "node-test", "go-build", "node-build", "check"} {
		if _, ok := cfg.Tasks[expected]; !ok {
			t.Fatalf("expected task %q in %+v", expected, cfg.Tasks)
		}
	}
	if !reflect.DeepEqual(cfg.Tasks["check"].Deps, []string{"vet", "go-test"}) {
		t.Fatalf("expected Go check deps [vet go-test], got %v", cfg.Tasks["check"].Deps)
	}

	// Deduplicated git tool
	gitCount := 0
	for _, tool := range cfg.Doctor.Tools {
		if tool.Name == "git" {
			gitCount++
		}
	}
	if gitCount != 1 {
		t.Fatalf("expected deduplicated git tool count=1, got %d", gitCount)
	}
}

func TestDetect_GenericFallback(t *testing.T) {
	dir := t.TempDir()
	res, err := Detect(dir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}
	if len(res.Stacks) != 0 {
		t.Fatalf("expected empty stacks, got %v", res.Stacks)
	}
	cfg := loadGeneratedConfig(t, res.YAML)
	if _, ok := cfg.Tasks["hello"]; !ok {
		t.Fatalf("expected generic 'hello' task in %+v", cfg.Tasks)
	}
}
