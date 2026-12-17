package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/doctor"
	"github.com/RafiRizqi/devrun/internal/ui"
)

func newDoctorCmd(root *rootOptions) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Validate required tools, environment variables, files, ports, and commands",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workDir, err := loadConfigAndWorkDir(root.configPath)
			if err != nil {
				return err
			}

			report, err := executeDoctor(cmd.Context(), cfg, workDir, root.envFile)
			if err != nil {
				return err
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return err
				}
			} else {
				printDoctorReport(cmd.OutOrStdout(), report)
			}

			if !report.OK {
				return fmt.Errorf("environment doctor found %d failing check(s)", report.Failed)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "output doctor report as JSON")
	return cmd
}

func executeDoctor(ctx context.Context, cfg *config.Config, workDir, extraEnvFile string) (doctor.Report, error) {
	var layers []map[string]string

	if cfg.EnvFile != "" {
		p := cfg.EnvFile
		if !filepath.IsAbs(p) {
			p = filepath.Join(workDir, p)
		}
		m, err := config.ParseDotEnv(p)
		if err != nil {
			// Ignore missing cfg.EnvFile so doctor's own file/env checks can report it cleanly.
			if !errors.Is(err, os.ErrNotExist) {
				return doctor.Report{}, err
			}
		} else {
			layers = append(layers, m)
		}
	}

	if len(cfg.Env) > 0 {
		layers = append(layers, cfg.Env)
	}

	if extraEnvFile != "" {
		p := extraEnvFile
		if !filepath.IsAbs(p) {
			p = filepath.Join(workDir, p)
		}
		m, err := config.ParseDotEnv(p)
		if err != nil {
			return doctor.Report{}, err
		}
		layers = append(layers, m)
	}

	merged := config.MergeEnv(os.Environ(), layers...)
	return doctor.Run(ctx, cfg, doctor.Options{
		WorkDir: workDir,
		Env:     config.EnvSliceToMap(merged),
		Shell:   cfg.Shell,
	}), nil
}

func printDoctorReport(w io.Writer, report doctor.Report) {
	fmt.Fprintln(w, ui.Bold("Environment Doctor"))
	if len(report.Results) == 0 {
		fmt.Fprintln(w, ui.Dim("  No doctor checks configured."))
		return
	}

	categories := []string{"tools", "env", "files", "ports", "commands"}
	grouped := make(map[string][]doctor.CheckResult, len(categories))
	for _, r := range report.Results {
		grouped[r.Category] = append(grouped[r.Category], r)
	}

	for _, cat := range categories {
		items := grouped[cat]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s\n", ui.Info("["+cat+"]"))
		for _, item := range items {
			var badge string
			switch item.Status {
			case doctor.StatusPass:
				badge = ui.Success("PASS")
			case doctor.StatusWarn:
				badge = ui.Warn("WARN")
			case doctor.StatusFail:
				badge = ui.Error("FAIL")
			}
			fmt.Fprintf(w, "  [%s] %-24s %s\n", badge, item.Name, ui.Dim(item.Message))
		}
	}

	fmt.Fprintf(w, "\nSummary: %s, %s, %s\n",
		ui.Success(fmt.Sprintf("%d passed", report.Passed)),
		ui.Warn(fmt.Sprintf("%d warnings", report.Warnings)),
		ui.Error(fmt.Sprintf("%d failed", report.Failed)),
	)
}
