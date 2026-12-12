//go:build !windows

package gitcli

import "os/exec"

func setSysProcAttr(cmd *exec.Cmd) {
	// Nothing needed on unix; inherits stdio cleanly and never opens a console.
	_ = cmd
}
