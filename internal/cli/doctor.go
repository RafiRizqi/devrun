package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/config"
	"github.com/RafiRizqi/devrun/internal/doctor"
	"github.com/RafiRizqi/devrun/internal/ui"
)

func newDoctorCmd(root *rootOptions) *cobra.Command {
	var (
		asJSON    bool
		autoFix   bool
		assumeYes bool
	)

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Validate required tools, environment variables, files, ports, and commands",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workDir, err := loadConfigAndWorkDir(root.configPath)
			if err != nil {
				return err
			}

			opts, err := buildDoctorOptions(cfg, workDir, root.envFile)
			if err != nil {
				return err
			}
			report := doctor.Run(cmd.Context(), cfg, opts)

			if autoFix && (report.Failed > 0 || report.Warnings > 0) {
				planned := doctor.PlanFixes(report, workDir)
				if len(planned) > 0 {
					proceed := assumeYes
					if !proceed {
						if asJSON {
							return fmt.Errorf("cannot prompt for confirmation with --json; pass --yes to apply fixes non-interactively")
						}
						proceed, err = confirmFixes(cmd.InOrStdin(), cmd.OutOrStdout(), planned)
						if err != nil {
							return err
						}
						if !proceed {
							fmt.Fprintln(cmd.OutOrStdout(), ui.Dim("Fixes skipped."))
							fmt.Fprintln(cmd.OutOrStdout())
						}
					}

					if proceed {
						fixes := doctor.Fix(cmd.Context(), report, opts)
						if len(fixes) > 0 {
							recheck, err := executeDoctor(cmd.Context(), cfg, workDir, root.envFile)
							if err != nil {
								return err
							}
							recheck.Fixes = fixes
							report = recheck
						}
					}
				}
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
	cmd.Flags().BoolVar(&autoFix, "fix", false, "attempt to automatically fix failing checks")
	cmd.Flags().BoolVarP(&assumeYes, "yes", "y", false, "apply doctor fixes without confirmation prompt")
	return cmd
}

func confirmFixes(in io.Reader, out io.Writer, planned []doctor.PlannedFix) (bool, error) {
	fmt.Fprintln(out, ui.Bold("Planned fixes:"))
	for _, p := range planned {
		fmt.Fprintf(out, "  - [%s] %s: %s\n", p.Category, p.Name, p.Action)
	}
	fmt.Fprintf(out, "Apply %d fix(es)? [y/N]: ", len(planned))

	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read confirmation: %w", err)
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

func buildDoctorOptions(cfg *config.Config, workDir, extraEnvFile string) (doctor.Options, error) {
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
				return doctor.Options{}, err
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
			return doctor.Options{}, err
		}
		layers = append(layers, m)
	}

	merged := config.MergeEnv(os.Environ(), layers...)
	return doctor.Options{
		WorkDir: workDir,
		Env:     config.EnvSliceToMap(merged),
		Shell:   cfg.Shell,
	}, nil
}

func executeDoctor(ctx context.Context, cfg *config.Config, workDir, extraEnvFile string) (doctor.Report, error) {
	opts, err := buildDoctorOptions(cfg, workDir, extraEnvFile)
	if err != nil {
		return doctor.Report{}, err
	}
	return doctor.Run(ctx, cfg, opts), nil
}

func printDoctorReport(w io.Writer, report doctor.Report) {
	fmt.Fprintln(w, ui.Bold("Environment Doctor"))
	if len(report.Fixes) > 0 {
		fmt.Fprintf(w, "\n%s\n", ui.Info("[applied fixes]"))
		for _, f := range report.Fixes {
			if f.Applied {
				fmt.Fprintf(w, "  [%s] %-24s %s\n", ui.Success("FIXED"), f.Name, ui.Dim(f.Action))
			} else {
				fmt.Fprintf(w, "  [%s] %-24s %s (%s)\n", ui.Error("ERROR"), f.Name, ui.Dim(f.Action), f.Err)
			}
		}
	}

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
			if (item.Status == doctor.StatusFail || item.Status == doctor.StatusWarn) && item.Fix != "" {
				fmt.Fprintf(w, "         %s\n", ui.Dim(fmt.Sprintf(`hint: fix with "devrun doctor --fix" (%s)`, item.Fix)))
			}
		}
	}

	fmt.Fprintf(w, "\nSummary: %s, %s, %s\n",
		ui.Success(fmt.Sprintf("%d passed", report.Passed)),
		ui.Warn(fmt.Sprintf("%d warnings", report.Warnings)),
		ui.Error(fmt.Sprintf("%d failed", report.Failed)),
	)
}
