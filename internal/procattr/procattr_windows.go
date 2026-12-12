//go:build windows

package procattr

import (
	"os/exec"
	"syscall"
)

// createNoWindow stops child processes from flashing console windows in
// the GUI build (the GUI has no console of its own).
const createNoWindow = 0x08000000

// Set applies Windows spawn attributes: hidden window, no console.
func Set(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
