//go:build windows

package gitcli

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW stops child git processes from flashing console windows
// in the GUI build (the GUI is a windowed/subsystem process with no console).
const createNoWindow = 0x08000000

func setSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
