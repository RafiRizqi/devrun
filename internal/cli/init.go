package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/ui"
)

const starterConfigTemplate = `version: 1
# env_file: .env
# shell: "" # defaults to cmd on Windows, sh on Unix

env:
  APP_ENV: development

doctor:
  tools:
    - name: go
      min_version: "1.21"
    - name: git
  env:
    - name: APP_ENV
      desc: Application environment mode
  files:
    - path: go.mod
      required: false
      desc: Go module manifest
  ports:
    - port: 8080
      host: 127.0.0.1
      expect: free
      label: App Server
  commands:
    - name: git-status
      cmd: git --version

tasks:
  fmt:
    desc: Format Go source files
    cmds:
      - gofmt -w .

  vet:
    desc: Run go vet static analysis
    cmds:
      - go vet ./...

  test:
    desc: Run unit test suite
    cmds:
      - go test -v ./...

  check:
    desc: Run static analysis and tests in parallel
    deps: [vet, test]
    parallel: true

  build:
    desc: Compile application binary
    deps: [check]
    cmds:
      - go build ./...
`

func newInitCmd(root *rootOptions) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a starter devrun.yaml configuration file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			target := root.configPath
			if !force {
				if _, err := os.Stat(target); err == nil {
					return fmt.Errorf("%s already exists (use --force to overwrite)", target)
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}

			if dir := filepath.Dir(target); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return fmt.Errorf("create directory %q: %w", dir, err)
				}
			}

			if err := os.WriteFile(target, []byte(starterConfigTemplate), 0o644); err != nil {
				return fmt.Errorf("write %q: %w", target, err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s Created %s\n", ui.Success("✓"), ui.Bold(target))
			fmt.Fprintln(cmd.OutOrStdout(), ui.Dim("Run `devrun doctor` to check your environment or `devrun list` to see available tasks."))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "overwrite existing configuration file")
	return cmd
}
