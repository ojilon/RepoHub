// Package ghbridge is a thin wrapper that runs the `gh` CLI with
// user-supplied arguments and returns its output. It deliberately does NOT
// reimplement GitHub: RepoHub stays offline-first and only invokes gh when
// the owner explicitly runs a custom command (see Settings).

package ghbridge
