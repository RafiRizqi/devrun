package shell

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
)

// BuildCommand constructs an exec.Cmd for the given shell (or platform default)
// and configures process-tree cancellation.
func BuildCommand(ctx context.Context, shellName, command string) *exec.Cmd {
	name := strings.ToLower(strings.TrimSpace(shellName))
	if name == "" {
		if runtime.GOOS == "windows" {
			name = "cmd"
		} else {
			name = "sh"
		}
	}

	var cmd *exec.Cmd
	switch name {
	case "cmd", "cmd.exe":
		cmd = newWindowsCmd(ctx, command)
	case "powershell", "powershell.exe":
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	case "pwsh", "pwsh.exe":
		cmd = exec.CommandContext(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-Command", command)
	case "bash":
		cmd = exec.CommandContext(ctx, "bash", "-c", command)
	case "sh":
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	default:
		cmd = exec.CommandContext(ctx, shellName, "-c", command)
	}

	ConfigureProcess(cmd)
	return cmd
}
