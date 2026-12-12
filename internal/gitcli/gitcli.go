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

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/procattr"
)

// DefaultTimeout is applied when a call passes no context deadline.
const DefaultTimeout = 2 * time.Minute

// Runner executes git commands. The zero value is not usable; use New.
type Runner struct {
	// GitPath is the absolute path of the git binary (e.g. "C:\Program Files\Git\cmd\git.exe").
	GitPath string
	// Dir is the working directory for commands (repository path). Optional.
	Dir string
	// ExtraEnv is appended to the inherited environment (e.g. GIT_TERMINAL_PROMPT=0).
	ExtraEnv []string
}

// New builds a Runner. gitPath may be empty to auto-discover git on PATH
// (or the path configured in settings). dir may be empty for commands that
// do not need a repository.
func New(gitPath, dir string) (*Runner, error) {
	if gitPath == "" {
		var err error
		gitPath, err = Discover()
		if err != nil {
			return nil, err
		}
	}
	return &Runner{GitPath: gitPath, Dir: dir}, nil
}

// Discover finds the git executable. It honours REPOHUB_GIT (settings store
// the tool path there), then PATH. On Windows we look for git.exe, git, and
// common install locations as a fallback.
func Discover() (string, error) {
	if p := os.Getenv("REPOHUB_GIT"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	names := []string{"git"}
	if runtime.GOOS == "windows" {
		names = []string{"git.exe", "git"}
	}
	if p, err := exec.LookPath(names[0]); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		for _, p := range []string{
			`C:\Program Files\Git\cmd\git.exe`,
			`C:\Program Files (x86)\Git\cmd\git.exe`,
		} {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("git executable not found on PATH (set the git path in Settings)")
}

// Output runs `git <args...>` in the runner's directory and returns stdout.
// stderr is captured and included in the error on failure.
func (r *Runner) Output(args ...string) ([]byte, error) {
	return r.OutputContext(context.Background(), args...)
}

// OutputContext is Output with a context (deadline/cancellation).
func (r *Runner) OutputContext(ctx context.Context, args ...string) ([]byte, error) {
	out, stderr, err := r.OutputAllowFail(ctx, args...)
	if err != nil {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, msg)
	}
	return out, nil
}

// OutputAllowFail runs git and returns stdout even when the command fails
// (needed for commands like `git merge-tree --write-tree` where a non-zero
// exit is an answer, not an error). The returned error still carries the
// exit status; stderr is returned separately.
func (r *Runner) OutputAllowFail(ctx context.Context, args ...string) (stdout []byte, stderr string, err error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, r.GitPath, args...)
	cmd.Dir = r.Dir
	cmd.Env = r.env()
	// Never prompt (offline-first app: a password prompt would hang).
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
	procattr.Set(cmd)

	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if runErr != nil {
		if ctx.Err() != nil {
			return outBuf.Bytes(), errBuf.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), ctx.Err())
		}
		return outBuf.Bytes(), errBuf.String(), runErr
	}
	return outBuf.Bytes(), "", nil
}

// Run is Output ignoring stdout (for mutating commands like merge/fetch).
func (r *Runner) Run(args ...string) error {
	_, err := r.Output(args...)
	return err
}

// RunContext is Run with a context.
func (r *Runner) RunContext(ctx context.Context, args ...string) error {
	_, err := r.OutputContext(ctx, args...)
	return err
}

// WithDir returns a copy of the runner bound to another directory.
func (r *Runner) WithDir(dir string) *Runner {
	cp := *r
	cp.Dir = dir
	return &cp
}

func (r *Runner) env() []string {
	// Drop inherited GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE so commands always
	// resolve the repository from the working directory (an inherited value
	// from another repo would hijack us; an empty value breaks git init).
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_DIR=") ||
			strings.HasPrefix(kv, "GIT_WORK_TREE=") ||
			strings.HasPrefix(kv, "GIT_INDEX_FILE=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, r.ExtraEnv...)
}

// Line is a helper: splits command output into trimmed, non-empty lines.
func Line(out []byte) []string {
	var result []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimRight(l, "\r")
		if strings.TrimSpace(l) != "" {
			result = append(result, l)
		}
	}
	return result
}

// AbsJoin is filepath.Join kept small for callers building git pathspecs.
func AbsJoin(elem ...string) string { return filepath.Join(elem...) }
