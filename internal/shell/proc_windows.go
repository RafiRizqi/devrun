//go:build windows

package shell

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

func newWindowsCmd(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd", "/C", command)
	// Bypass Go's C-runtime argument escaping (which turns " into \") and let
	// cmd.exe strip only the outer quotes per Windows cmd /C parsing rules.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd /C "` + command + `"`,
	}
	return cmd
}

// ConfigureProcess ensures canceling a command terminates its entire Windows process tree.
func ConfigureProcess(cmd *exec.Cmd) {
	cmd.WaitDelay = 3 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := strconv.Itoa(cmd.Process.Pid)
		killCmd := exec.Command("taskkill", "/T", "/F", "/PID", pid)
		if err := killCmd.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
