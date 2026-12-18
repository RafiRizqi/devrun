package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/scaffold"
	"github.com/RafiRizqi/devrun/internal/ui"
)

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

			absTarget, err := filepath.Abs(target)
			if err != nil {
				return err
			}
			dir := filepath.Dir(absTarget)
			if dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return fmt.Errorf("create directory %q: %w", dir, err)
				}
			}

			res, err := scaffold.Detect(dir)
			if err != nil {
				return fmt.Errorf("detect project stack: %w", err)
			}

			if err := os.WriteFile(target, []byte(res.YAML), 0o644); err != nil {
				return fmt.Errorf("write %q: %w", target, err)
			}

			var detected []string
			detected = append(detected, res.Stacks...)
			if res.HasEnvExample {
				detected = append(detected, ".env.example")
			}

			summary := ""
			if len(detected) > 0 {
				summary = fmt.Sprintf(" %s", ui.Dim("(detected: "+strings.Join(detected, ", ")+")"))
			} else {
				summary = fmt.Sprintf(" %s", ui.Dim("(generic template)"))
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s Created %s%s\n", ui.Success("✓"), ui.Bold(target), summary)
			fmt.Fprintln(cmd.OutOrStdout(), ui.Dim("Run `devrun doctor` to check your environment or `devrun list` to see available tasks."))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "overwrite existing configuration file")
	return cmd
}
