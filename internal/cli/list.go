package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/RafiRizqi/devrun/internal/ui"
)

type taskListItem struct {
	Name     string   `json:"name"`
	Desc     string   `json:"desc,omitempty"`
	Deps     []string `json:"deps,omitempty"`
	Parallel bool     `json:"parallel,omitempty"`
	Dir      string   `json:"dir,omitempty"`
	Cmds     []string `json:"cmds,omitempty"`
}

func newListCmd(root *rootOptions) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List configured tasks",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := loadConfigAndWorkDir(root.configPath)
			if err != nil {
				return err
			}

			names := make([]string, 0, len(cfg.Tasks))
			for name := range cfg.Tasks {
				names = append(names, name)
			}
			sort.Strings(names)

			items := make([]taskListItem, 0, len(names))
			for _, name := range names {
				t := cfg.Tasks[name]
				items = append(items, taskListItem{
					Name:     name,
					Desc:     t.Desc,
					Deps:     t.Deps,
					Parallel: t.Parallel,
					Dir:      t.Dir,
					Cmds:     t.Cmds,
				})
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(items)
			}

			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), ui.Warn("No tasks configured."))
				return nil
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s (%d tasks)\n", ui.Bold("Available Tasks"), len(items))
			maxLen := 0
			for _, item := range items {
				if len(item.Name) > maxLen {
					maxLen = len(item.Name)
				}
			}

			for _, item := range items {
				padded := fmt.Sprintf("%-*s", maxLen, item.Name)
				var meta []string
				if len(item.Deps) > 0 {
					meta = append(meta, fmt.Sprintf("deps: [%s]", strings.Join(item.Deps, ", ")))
				}
				if item.Parallel {
					meta = append(meta, "parallel")
				}
				if item.Dir != "" {
					meta = append(meta, fmt.Sprintf("dir: %s", item.Dir))
				}

				desc := item.Desc
				if desc == "" {
					desc = ui.Dim("(no description)")
				}
				suffix := ""
				if len(meta) > 0 {
					suffix = " " + ui.Dim("("+strings.Join(meta, "; ")+")")
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %s  %s%s\n", ui.Info(padded), desc, suffix)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "output task list as JSON")
	return cmd
}
