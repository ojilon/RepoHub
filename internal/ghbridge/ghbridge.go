// Package ghbridge is a thin wrapper that runs the `gh` CLI with
// user-supplied arguments and returns its output. It deliberately does NOT
// reimplement GitHub: RepoHub stays offline-first and only invokes gh when
// the owner explicitly runs a custom command (see Settings).
package ghbridge

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/procattr"
)

// Discover finds the gh executable (settings override via REPOHUB_GH,
// then PATH).
func Discover() (string, error) {
	if p := os.Getenv("REPOHUB_GH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("gh executable not found on PATH (set the gh path in Settings)")
}

// Bridge runs gh with explicit arguments.
type Bridge struct {
	// GhPath is the gh binary; empty = Discover().
	GhPath string
	// Timeout bounds a single invocation (0 = 2 minutes).
	Timeout time.Duration
}

// Run executes `gh <args...>` and returns stdout and stderr separately.
// Arguments are passed through verbatim — no sanitising, no GitHub API
// knowledge — because the owner supplies them (e.g. "repo list --limit 20").
func (b *Bridge) Run(ctx context.Context, args ...string) (stdout, stderr string, err error) {
	path := b.GhPath
	if path == "" {
		path, err = Discover()
		if err != nil {
			return "", "", err
		}
	}
	timeout := b.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, path, args...)
	// No interactive auth prompts: gh must fail fast when not logged in.
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	procattr.Set(cmd)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	stdout, stderr = outBuf.String(), errBuf.String()
	if runErr != nil {
		if ctx.Err() != nil {
			return stdout, stderr, fmt.Errorf("gh %s: %w", strings.Join(args, " "), ctx.Err())
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(stdout)
		}
		return stdout, stderr, fmt.Errorf("gh %s: %v: %s", strings.Join(args, " "), runErr, msg)
	}
	return stdout, stderr, nil
}
