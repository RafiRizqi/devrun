package scaffold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Result describes detected stacks and the generated devrun.yaml content.
type Result struct {
	Stacks        []string
	HasEnvExample bool
	YAML          string
}

type toolSpec struct {
	Name       string
	MinVersion string
}

type fileSpec struct {
	Path     string
	Desc     string
	Required *bool
	Fix      string
}

type taskSpec struct {
	Stack    string
	Name     string
	Desc     string
	Deps     []string
	Parallel bool
	Watch    []string
	Cmds     []string
}

type packageJSON struct {
	Scripts map[string]string `json:"scripts"`
}

func boolPtr(v bool) *bool { return &v }

// Detect inspects dir for project files and generates a tailored devrun.yaml.
func Detect(dir string) (Result, error) {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return Result{}, fmt.Errorf("get working directory: %w", err)
		}
		dir = wd
	}

	var res Result
	var tools []toolSpec
	var files []fileSpec
	var tasks []taskSpec

	seenTools := make(map[string]bool)
	seenFiles := make(map[string]bool)

	addTool := func(t toolSpec) {
		if seenTools[t.Name] {
			return
		}
		seenTools[t.Name] = true
		tools = append(tools, t)
	}
	addFile := func(f fileSpec) {
		if seenFiles[f.Path] {
			return
		}
		seenFiles[f.Path] = true
		files = append(files, f)
	}

	hasEnvExample := fileExists(filepath.Join(dir, ".env.example")) || fileExists(filepath.Join(dir, ".env.sample"))
	res.HasEnvExample = hasEnvExample
	if hasEnvExample {
		addFile(fileSpec{
			Path: ".env",
			Desc: "Local environment file (from .env.example)",
		})
	}

	// Go detection
	if fileExists(filepath.Join(dir, "go.mod")) {
		res.Stacks = append(res.Stacks, "go")
		addTool(toolSpec{Name: "go", MinVersion: "1.21"})
		addTool(toolSpec{Name: "git"})
		addFile(fileSpec{Path: "go.mod", Desc: "Go module manifest"})

		tasks = append(tasks,
			taskSpec{
				Stack: "go",
				Name:  "fmt",
				Desc:  "Format Go source files",
				Cmds:  []string{"gofmt -w ."},
			},
			taskSpec{
				Stack: "go",
				Name:  "vet",
				Desc:  "Run go vet static analysis",
				Cmds:  []string{"go vet ./..."},
			},
			taskSpec{
				Stack: "go",
				Name:  "test",
				Desc:  "Run unit test suite",
				Watch: []string{"**/*.go"},
				Cmds:  []string{"go test -v ./..."},
			},
			taskSpec{
				Stack:    "go",
				Name:     "check",
				Desc:     "Run static analysis and tests in parallel",
				Deps:     []string{"vet", "test"},
				Parallel: true,
			},
			taskSpec{
				Stack: "go",
				Name:  "build",
				Desc:  "Compile Go packages",
				Deps:  []string{"check"},
				Cmds:  []string{"go build ./..."},
			},
		)
	}

	// Node/JS/TS detection
	pkgPath := filepath.Join(dir, "package.json")
	if fileExists(pkgPath) {
		res.Stacks = append(res.Stacks, "node")
		pm := detectNodePM(dir)
		addTool(toolSpec{Name: "node", MinVersion: "18.0"})
		if pm != "npm" {
			addTool(toolSpec{Name: pm})
		}
		addTool(toolSpec{Name: "git"})

		addFile(fileSpec{Path: "package.json", Desc: "Node package manifest"})
		addFile(fileSpec{
			Path: "node_modules",
			Desc: "Node dependencies directory",
			Fix:  pm + " install",
		})

		scripts, err := parsePackageScripts(pkgPath)
		if err != nil {
			return Result{}, err
		}

		commonOrder := []struct {
			name string
			desc string
		}{
			{"dev", "Start development server"},
			{"start", "Start application"},
			{"lint", "Run linter"},
			{"typecheck", "Run type checker"},
			{"test", "Run test suite"},
			{"build", "Build project"},
		}

		present := make(map[string]bool)
		for _, item := range commonOrder {
			if _, ok := scripts[item.name]; !ok {
				continue
			}
			present[item.name] = true
			t := taskSpec{
				Stack: "node",
				Name:  item.name,
				Desc:  item.desc,
				Cmds:  []string{fmt.Sprintf("%s run %s", pm, item.name)},
			}
			if item.name == "test" {
				t.Watch = []string{"src/**/*", "package.json"}
			}
			tasks = append(tasks, t)
		}

		if present["lint"] && present["test"] {
			tasks = append(tasks, taskSpec{
				Stack:    "node",
				Name:     "check",
				Desc:     "Run lint and tests in parallel",
				Deps:     []string{"lint", "test"},
				Parallel: true,
			})
		}
	}

	// Python detection
	hasPyProject := fileExists(filepath.Join(dir, "pyproject.toml"))
	hasReqTxt := fileExists(filepath.Join(dir, "requirements.txt"))
	if hasPyProject || hasReqTxt {
		res.Stacks = append(res.Stacks, "python")
		addTool(toolSpec{Name: "python"})

		testCmd := "pytest"
		if fileExists(filepath.Join(dir, "uv.lock")) {
			addTool(toolSpec{Name: "uv"})
			testCmd = "uv run pytest"
		} else if fileExists(filepath.Join(dir, "poetry.lock")) {
			addTool(toolSpec{Name: "poetry"})
			testCmd = "poetry run pytest"
		}
		addTool(toolSpec{Name: "git"})

		if hasPyProject {
			addFile(fileSpec{Path: "pyproject.toml", Desc: "Python project manifest"})
		} else {
			addFile(fileSpec{Path: "requirements.txt", Desc: "Python requirements"})
		}

		tasks = append(tasks, taskSpec{
			Stack: "python",
			Name:  "test",
			Desc:  "Run Python test suite",
			Watch: []string{"**/*.py"},
			Cmds:  []string{testCmd},
		})
	}

	// Generic fallback if no known stack was detected
	if len(res.Stacks) == 0 {
		addTool(toolSpec{Name: "git"})
		tasks = append(tasks, taskSpec{
			Stack: "generic",
			Name:  "hello",
			Desc:  "Sample starter task",
			Cmds:  []string{"echo Hello from devrun!"},
		})
	}

	tasks = resolveCollisions(tasks)
	res.YAML = renderYAML(hasEnvExample, tools, files, tasks)
	return res, nil
}

func detectNodePM(dir string) string {
	switch {
	case fileExists(filepath.Join(dir, "pnpm-lock.yaml")):
		return "pnpm"
	case fileExists(filepath.Join(dir, "yarn.lock")):
		return "yarn"
	case fileExists(filepath.Join(dir, "bun.lockb")), fileExists(filepath.Join(dir, "bun.lock")):
		return "bun"
	default:
		return "npm"
	}
}

func parsePackageScripts(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	var pkg packageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("parse %q: %w", path, err)
	}
	if pkg.Scripts == nil {
		return map[string]string{}, nil
	}
	return pkg.Scripts, nil
}

func resolveCollisions(tasks []taskSpec) []taskSpec {
	counts := make(map[string]int, len(tasks))
	for _, t := range tasks {
		counts[t.Name]++
	}

	renamesByStack := make(map[string]map[string]string)
	for i := range tasks {
		if counts[tasks[i].Name] > 1 {
			oldName := tasks[i].Name
			newName := tasks[i].Stack + "-" + oldName
			if renamesByStack[tasks[i].Stack] == nil {
				renamesByStack[tasks[i].Stack] = make(map[string]string)
			}
			renamesByStack[tasks[i].Stack][oldName] = newName
			tasks[i].Name = newName
		}
	}

	for i := range tasks {
		renames := renamesByStack[tasks[i].Stack]
		if len(renames) == 0 || len(tasks[i].Deps) == 0 {
			continue
		}
		updatedDeps := make([]string, len(tasks[i].Deps))
		for j, dep := range tasks[i].Deps {
			if renamed, ok := renames[dep]; ok {
				updatedDeps[j] = renamed
			} else {
				updatedDeps[j] = dep
			}
		}
		tasks[i].Deps = updatedDeps
	}

	return tasks
}

func renderYAML(hasEnvExample bool, tools []toolSpec, files []fileSpec, tasks []taskSpec) string {
	var b strings.Builder
	b.WriteString("version: 1\n")
	if hasEnvExample {
		b.WriteString("env_file: .env\n")
	} else {
		b.WriteString("# env_file: .env\n")
	}
	b.WriteString("# shell: \"\" # defaults to cmd on Windows, sh on Unix\n")

	b.WriteString("\ndoctor:\n")
	if len(tools) > 0 {
		b.WriteString("  tools:\n")
		for _, t := range tools {
			fmt.Fprintf(&b, "    - name: %s\n", yamlScalar(t.Name))
			if t.MinVersion != "" {
				fmt.Fprintf(&b, "      min_version: %q\n", t.MinVersion)
			}
		}
	}
	if len(files) > 0 {
		b.WriteString("  files:\n")
		for _, f := range files {
			fmt.Fprintf(&b, "    - path: %s\n", yamlScalar(f.Path))
			if f.Desc != "" {
				fmt.Fprintf(&b, "      desc: %s\n", yamlScalar(f.Desc))
			}
			if f.Required != nil && !*f.Required {
				b.WriteString("      required: false\n")
			}
			if f.Fix != "" {
				fmt.Fprintf(&b, "      fix: %s\n", yamlScalar(f.Fix))
			}
		}
	}

	b.WriteString("\ntasks:\n")
	for i, t := range tasks {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "  %s:\n", t.Name)
		if t.Desc != "" {
			fmt.Fprintf(&b, "    desc: %s\n", yamlScalar(t.Desc))
		}
		if len(t.Deps) > 0 {
			fmt.Fprintf(&b, "    deps: [%s]\n", strings.Join(t.Deps, ", "))
		}
		if t.Parallel {
			b.WriteString("    parallel: true\n")
		}
		if len(t.Watch) > 0 {
			quoted := make([]string, len(t.Watch))
			for j, w := range t.Watch {
				quoted[j] = fmt.Sprintf("%q", w)
			}
			fmt.Fprintf(&b, "    watch: [%s]\n", strings.Join(quoted, ", "))
		}
		if len(t.Cmds) > 0 {
			b.WriteString("    cmds:\n")
			for _, cmd := range t.Cmds {
				fmt.Fprintf(&b, "      - %s\n", yamlScalar(cmd))
			}
		}
	}

	return b.String()
}

func yamlScalar(s string) string {
	out, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSpace(string(out))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
