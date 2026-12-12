//go:build !windows

package procattr

import "os/exec"

// Set is a no-op on unix: child processes inherit stdio cleanly and never
// open a console window.
func Set(cmd *exec.Cmd) { _ = cmd }
