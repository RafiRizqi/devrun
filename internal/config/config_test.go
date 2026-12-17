package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestLoad_DefaultsAndValidation(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "devrun.yaml")
	content := `
version: 1
env_file: .env
doctor:
  tools:
    - name: go
      min_version: "1.21"
    - name: docker
      required: false
  env:
    - name: DATABASE_URL
      desc: Postgres DSN
  files:
    - path: go.mod
  ports:
    - port: 8080
      label: API
    - port: 5432
      expect: listening
  commands:
    - name: ping
      cmd: echo ok
tasks:
  vet:
    cmds:
      - go vet ./...
  build:
    deps: [vet]
    cmds:
      - go build ./...
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if !IsRequired(cfg.Doctor.Tools[0].Required) {
		t.Fatal("expected go tool to default Required=true")
	}
	if IsRequired(cfg.Doctor.Tools[1].Required) {
		t.Fatal("expected docker tool to have Required=false")
	}
	if cfg.Doctor.Ports[0].Host != "127.0.0.1" {
		t.Fatalf("expected default port host 127.0.0.1, got %q", cfg.Doctor.Ports[0].Host)
	}
	if cfg.Doctor.Ports[0].Expect != "free" {
		t.Fatalf("expected default port expect free, got %q", cfg.Doctor.Ports[0].Expect)
	}
	if cfg.Doctor.Ports[1].Expect != "listening" {
		t.Fatalf("expected listening, got %q", cfg.Doctor.Ports[1].Expect)
	}
}

func TestLoad_ValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "invalid port range",
			yaml: "doctor:\n  ports:\n    - port: 70000\n",
			want: "out of range",
		},
		{
			name: "invalid port expect",
			yaml: "doctor:\n  ports:\n    - port: 8080\n      expect: open\n",
			want: "must be \"free\" or \"listening\"",
		},
		{
			name: "missing dependency",
			yaml: "tasks:\n  build:\n    deps: [nonexistent]\n    cmds: [echo hi]\n",
			want: "unknown dependency \"nonexistent\"",
		},
		{
			name: "empty tool name",
			yaml: "doctor:\n  tools:\n    - min_version: '1.0'\n",
			want: "name must not be empty",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "devrun.yaml")
			if err := os.WriteFile(p, []byte(tc.yaml), 0o600); err != nil {
				t.Fatalf("write file: %v", err)
			}
			_, err := Load(p)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestParseDotEnvReader(t *testing.T) {
	input := `
# full line comment
PLAIN=hello world
export EXPORTED=value123
INLINE=abc # trailing comment
URL_WITH_HASH=http://example.com#section
SINGLE='keep # literal and \n raw'
DOUBLE="line1\nline2\t\"quoted\"\\end"
EMPTY=
`
	got, err := ParseDotEnvReader(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseDotEnvReader failed: %v", err)
	}

	want := map[string]string{
		"PLAIN":         "hello world",
		"EXPORTED":      "value123",
		"INLINE":        "abc",
		"URL_WITH_HASH": "http://example.com#section",
		"SINGLE":        `keep # literal and \n raw`,
		"DOUBLE":        "line1\nline2\t\"quoted\"\\end",
		"EMPTY":         "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestMergeEnv_PrecedenceAndWindowsCaseInsensitivity(t *testing.T) {
	base := []string{"FOO=base", "Path=C:\\Windows\\System32"}
	layer1 := map[string]string{"FOO": "layer1", "BAR": "1"}
	layer2 := map[string]string{"BAR": "2", "PATH": "C:\\Go\\bin"}

	merged := MergeEnv(base, layer1, layer2)
	m := EnvSliceToMap(merged)

	if m["FOO"] != "layer1" {
		t.Fatalf("expected FOO=layer1, got %q", m["FOO"])
	}
	if m["BAR"] != "2" {
		t.Fatalf("expected BAR=2, got %q", m["BAR"])
	}

	if runtime.GOOS == "windows" {
		pathCount := 0
		for _, item := range merged {
			k, _, _ := strings.Cut(item, "=")
			if strings.EqualFold(k, "PATH") {
				pathCount++
			}
		}
		if pathCount != 1 {
			t.Fatalf("expected single case-insensitive PATH entry on Windows, got %d (%v)", pathCount, merged)
		}
	}
}
