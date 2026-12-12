//go:build windows

package tasks

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

// hiddenWindowAttr mirrors procattr on windows (taskkill must not flash a
// console either).
func hiddenWindowAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

// setupKill makes Stop terminate the whole process tree on Windows:
// taskkill /T kills child processes (cmd -> gradle.bat -> java.exe),
// because killing only the shell would leave the build running. WaitDelay
// is the fallback if taskkill is unavailable.
func setupKill(cmd *exec.Cmd) {
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := strconv.Itoa(cmd.Process.Pid)
		killer := exec.Command("taskkill", "/PID", pid, "/T", "/F")
		killer.SysProcAttr = hiddenWindowAttr()
		if err := killer.Run(); err == nil {
			return nil
		}
		// Fallback: kill the shell itself.
		if err := cmd.Process.Kill(); err != nil {
			if errors.Is(err, os.ErrProcessDone) {
				return os.ErrProcessDone
			}
			return err
		}
		return nil
	}
}
