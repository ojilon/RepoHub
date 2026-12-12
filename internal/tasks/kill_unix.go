//go:build !windows

package tasks

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// setupKill makes Stop terminate the whole process tree, not just the
// shell: the task runs in its own process group and Cancel signals the
// group (gradle and friends spawn children that would otherwise survive
// and keep the log pipe open, hanging Wait forever).
func setupKill(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}
