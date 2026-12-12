// Package gitcli wraps execution of the real `git` binary (os/exec) in one
// place. RepoHub shells out to git for the operations go-git cannot do
// reliably: merge, rebase, fetch, pull, push, clone, diff generation and
// conflict handling (see docs/decisions/git-engine.md).
//
// Everything is cross-platform: on Windows the binary is discovered as
// git.exe, paths are handled with filepath, and child processes are spawned
// without a console window (see proc_windows.go) so the GUI build never
// flashes terminal windows.

package gitcli
