package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the root devrun.yaml configuration.
type Config struct {
	Version int                   `yaml:"version"`
	EnvFile string                `yaml:"env_file"`
	Env     map[string]string     `yaml:"env"`
	Shell   string                `yaml:"shell"`
	Doctor  DoctorConfig          `yaml:"doctor"`
	Tasks   map[string]TaskConfig `yaml:"tasks"`
}

// DoctorConfig defines environment checks run by `devrun doctor`.
type DoctorConfig struct {
	Tools    []ToolCheck    `yaml:"tools"`
	Env      []EnvCheck     `yaml:"env"`
	Files    []FileCheck    `yaml:"files"`
	Ports    []PortCheck    `yaml:"ports"`
	Commands []CommandCheck `yaml:"commands"`
}

// ToolCheck verifies a CLI tool exists in PATH and optionally satisfies a minimum version.
type ToolCheck struct {
	Name        string   `yaml:"name"`
	MinVersion  string   `yaml:"min_version"`
	VersionArgs []string `yaml:"version_args"`
	Required    *bool    `yaml:"required"`
	Fix         string   `yaml:"fix"`
}

// EnvCheck verifies an environment variable is present and non-empty.
type EnvCheck struct {
	Name     string `yaml:"name"`
	Required *bool  `yaml:"required"`
	Desc     string `yaml:"desc"`
	Fix      string `yaml:"fix"`
}

// FileCheck verifies a required file or directory exists on disk.
type FileCheck struct {
	Path     string `yaml:"path"`
	Required *bool  `yaml:"required"`
	Desc     string `yaml:"desc"`
	Fix      string `yaml:"fix"`
}

// PortCheck verifies a TCP port is either free or listening.
type PortCheck struct {
	Port     int    `yaml:"port"`
	Host     string `yaml:"host"`
	Expect   string `yaml:"expect"`
	Label    string `yaml:"label"`
	Required *bool  `yaml:"required"`
	Fix      string `yaml:"fix"`
}

// CommandCheck runs a custom shell command and expects exit code 0.
type CommandCheck struct {
	Name     string `yaml:"name"`
	Cmd      string `yaml:"cmd"`
	Dir      string `yaml:"dir"`
	Required *bool  `yaml:"required"`
	Fix      string `yaml:"fix"`
}

// TaskConfig defines a runnable task, its dependencies, environment, and commands.
type TaskConfig struct {
	Desc     string            `yaml:"desc"`
	Dir      string            `yaml:"dir"`
	Shell    string            `yaml:"shell"`
	EnvFile  string            `yaml:"env_file"`
	Env      map[string]string `yaml:"env"`
	Deps     []string          `yaml:"deps"`
	Parallel bool              `yaml:"parallel"`
	Watch    []string          `yaml:"watch"`
	Ignore   []string          `yaml:"ignore"`
	Cmds     []string          `yaml:"cmds"`
}

// IsRequired reports whether an optional *bool check flag defaults to or is explicitly true.
func IsRequired(req *bool) bool {
	if req == nil {
		return true
	}
	return *req
}

func boolPtr(v bool) *bool {
	return &v
}

// Load reads, applies defaults to, and validates a devrun YAML configuration file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	applyDefaults(&cfg)
	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", path, err)
	}
	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Env == nil {
		cfg.Env = map[string]string{}
	}
	if cfg.Tasks == nil {
		cfg.Tasks = map[string]TaskConfig{}
	}

	for i := range cfg.Doctor.Tools {
		if cfg.Doctor.Tools[i].Required == nil {
			cfg.Doctor.Tools[i].Required = boolPtr(true)
		}
	}
	for i := range cfg.Doctor.Env {
		if cfg.Doctor.Env[i].Required == nil {
			cfg.Doctor.Env[i].Required = boolPtr(true)
		}
	}
	for i := range cfg.Doctor.Files {
		if cfg.Doctor.Files[i].Required == nil {
			cfg.Doctor.Files[i].Required = boolPtr(true)
		}
	}
	for i := range cfg.Doctor.Ports {
		if strings.TrimSpace(cfg.Doctor.Ports[i].Host) == "" {
			cfg.Doctor.Ports[i].Host = "127.0.0.1"
		}
		expect := strings.ToLower(strings.TrimSpace(cfg.Doctor.Ports[i].Expect))
		if expect == "" {
			expect = "free"
		}
		cfg.Doctor.Ports[i].Expect = expect
		if cfg.Doctor.Ports[i].Required == nil {
			cfg.Doctor.Ports[i].Required = boolPtr(true)
		}
	}
	for i := range cfg.Doctor.Commands {
		if cfg.Doctor.Commands[i].Required == nil {
			cfg.Doctor.Commands[i].Required = boolPtr(true)
		}
	}
}

func validate(cfg *Config) error {
	for i, t := range cfg.Doctor.Tools {
		if strings.TrimSpace(t.Name) == "" {
			return fmt.Errorf("doctor.tools[%d]: name must not be empty", i)
		}
	}
	for i, e := range cfg.Doctor.Env {
		if strings.TrimSpace(e.Name) == "" {
			return fmt.Errorf("doctor.env[%d]: name must not be empty", i)
		}
	}
	for i, f := range cfg.Doctor.Files {
		if strings.TrimSpace(f.Path) == "" {
			return fmt.Errorf("doctor.files[%d]: path must not be empty", i)
		}
	}
	for i, p := range cfg.Doctor.Ports {
		if p.Port < 1 || p.Port > 65535 {
			return fmt.Errorf("doctor.ports[%d]: port %d out of range (1-65535)", i, p.Port)
		}
		if p.Expect != "free" && p.Expect != "listening" {
			return fmt.Errorf("doctor.ports[%d]: expect must be \"free\" or \"listening\", got %q", i, p.Expect)
		}
	}
	for i, c := range cfg.Doctor.Commands {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("doctor.commands[%d]: name must not be empty", i)
		}
		if strings.TrimSpace(c.Cmd) == "" {
			return fmt.Errorf("doctor.commands[%d]: cmd must not be empty", i)
		}
	}

	for name, task := range cfg.Tasks {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("tasks: task name must not be empty")
		}
		for _, dep := range task.Deps {
			if _, ok := cfg.Tasks[dep]; !ok {
				return fmt.Errorf("task %q: unknown dependency %q", name, dep)
			}
		}
	}
	return nil
}
