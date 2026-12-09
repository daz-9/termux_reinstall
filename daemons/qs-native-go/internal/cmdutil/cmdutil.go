package cmdutil

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// Output runs name with args inside its own process group so that context
// cancellation or timeout kills the entire process group (preventing orphaned
// child processes when invoking shell wrappers like termux-battery-status).
func Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 500 * time.Millisecond
	return cmd.Output()
}
