// Package tasks is RepoHub's local CI: it runs owner-configured commands
// (from repohub.toml in the repository) as background processes, captures
// their logs, and reports artifacts. It DELEGATES — RepoHub never builds
// anything itself; it runs gradle/gradlew/make/whatever the owner wrote.
// This is independent of .github workflows (which never run offline).
package tasks

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/ojilon/RepoHub/internal/procattr"
)

// Def is one task definition from repohub.toml.
type Def struct {
	// Name is the display name (unique per file).
	Name string `toml:"name"`
	// Command is executed via the platform shell (cmd /C on Windows,
	// /bin/sh -c elsewhere) so pipes and globs work.
	Command string `toml:"command"`
	// Cwd is relative to the repository root ("" = repo root).
	Cwd string `toml:"cwd"`
	// Env is merged over the parent environment.
	Env map[string]string `toml:"env"`
	// Artifacts are glob patterns resolved after a successful run
	// (filepath.Glob syntax, relative to the repo root).
	Artifacts []string `toml:"artifacts"`
}

// State of a run.
type State string

const (
	StatePending State = "pending"
	StateRunning State = "running"
	StateSuccess State = "success"
	StateFailed  State = "failed"
	StateStopped State = "stopped"
)

// Artifact is a discovered build output.
type Artifact struct {
	Path string `json:"path"` // absolute
	Size int64  `json:"size"`
}

// Run is one execution record.
type Run struct {
	ID         string     `json:"id"`
	TaskName   string     `json:"taskName"`
	RepoPath   string     `json:"repoPath"`
	Command    string     `json:"command"`
	State      State      `json:"state"`
	ExitCode   int        `json:"exitCode"`
	Err        string     `json:"err,omitempty"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	LogPath    string     `json:"logPath"`
	Artifacts  []Artifact `json:"artifacts"`
}

// LoadDefs reads repohub.toml from the repository root. Missing file ->
// (nil, nil); malformed file -> error naming the file.
func LoadDefs(repoPath string) ([]Def, error) {
	return LoadFile(filepath.Join(repoPath, "repohub.toml"))
}

// LoadFile parses a task definition file.
func LoadFile(path string) ([]Def, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var file struct {
		Tasks []Def `toml:"task"`
	}
	if err := toml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	seen := map[string]bool{}
	for i, d := range file.Tasks {
		if strings.TrimSpace(d.Name) == "" {
			return nil, fmt.Errorf("%s: task #%d needs a name", filepath.Base(path), i+1)
		}
		if strings.TrimSpace(d.Command) == "" {
			return nil, fmt.Errorf("%s: task %q needs a command", filepath.Base(path), d.Name)
		}
		if seen[d.Name] {
			return nil, fmt.Errorf("%s: duplicate task %q", filepath.Base(path), d.Name)
		}
		seen[d.Name] = true
	}
	return file.Tasks, nil
}

// Runner manages background executions. Safe for concurrent use.
type Runner struct {
	logDir string
	// shell allows tests to override the shell binary; empty = platform
	// default (cmd on Windows, /bin/sh elsewhere).
	shell string

	mu   sync.Mutex
	seq  int
	runs map[string]*liveRun
}

type liveRun struct {
	Run
	mu      sync.Mutex
	cancel  context.CancelFunc
	cmd     *exec.Cmd
	logF    *os.File
	bw      *bufio.Writer
	stopped bool
}

// NewRunner creates a runner that stores logs under logDir (created).
func NewRunner(logDir string) (*Runner, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, err
	}
	return &Runner{logDir: logDir, runs: map[string]*liveRun{}}, nil
}

// shellCmd returns the argv prefix used to run task commands.
func (r *Runner) shellCmd() []string {
	if r.shell != "" {
		if runtime.GOOS == "windows" {
			return []string{r.shell, "/C"}
		}
		return []string{r.shell, "-c"}
	}
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/C"}
	}
	return []string{"/bin/sh", "-c"}
}

// Start spawns a task in the background and returns immediately with a
// running Run record.
func (r *Runner) Start(repoPath string, def Def) (*Run, error) {
	r.mu.Lock()
	r.seq++
	id := fmt.Sprintf("run-%s-%03d", time.Now().UTC().Format("20060102-150405"), r.seq)
	logPath := filepath.Join(r.logDir, id+".log")
	r.mu.Unlock()

	logF, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(logF, "$ %s\n(cwd: %s)\n", def.Command, repoPath)

	cwd := repoPath
	if def.Cwd != "" {
		cwd = filepath.Join(repoPath, def.Cwd)
	}
	shell := r.shellCmd()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, shell[0], append(shell[1:], def.Command)...)
	cmd.Dir = cwd
	cmd.Env = os.Environ()
	for k, v := range def.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	procattr.Set(cmd)
	setupKill(cmd)
	writer := bufio.NewWriter(logF)
	cmd.Stdout = writer
	cmd.Stderr = writer

	if err := cmd.Start(); err != nil {
		cancel()
		logF.Close()
		return nil, fmt.Errorf("start %q: %w", def.Name, err)
	}
	lr := &liveRun{cancel: cancel, cmd: cmd, logF: logF, bw: writer}
	lr.Run = Run{
		ID: id, TaskName: def.Name, RepoPath: repoPath, Command: def.Command,
		State: StateRunning, StartedAt: time.Now().UTC(), LogPath: logPath,
	}
	r.mu.Lock()
	r.runs[id] = lr
	r.mu.Unlock()

	go r.wait(lr, def)
	cp := lr.Run
	return &cp, nil
}

func (r *Runner) wait(lr *liveRun, def Def) {
	err := lr.cmd.Wait()
	// Wait() returned => exec finished copying child output into bw;
	// flush it to the file before syncing/closing.
	_ = lr.bw.Flush()
	_ = lr.logF.Sync()
	_ = lr.logF.Close()

	now := time.Now().UTC()
	lr.mu.Lock()
	defer lr.mu.Unlock()
	lr.FinishedAt = &now
	switch {
	case err == nil:
		lr.State = StateSuccess
		lr.ExitCode = 0
		lr.Artifacts = resolveArtifacts(lr.RepoPath, def.Artifacts)
	case lr.stopped:
		lr.State = StateStopped
		lr.Err = "stopped by user"
		lr.ExitCode = -1
	default:
		lr.State = StateFailed
		lr.Err = err.Error()
		lr.ExitCode = -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			lr.ExitCode = ee.ExitCode()
		}
	}
}

// Get returns the current record of a run.
func (r *Runner) Get(id string) (*Run, error) {
	r.mu.Lock()
	lr, ok := r.runs[id]
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("run %q not found", id)
	}
	lr.mu.Lock()
	defer lr.mu.Unlock()
	cp := lr.Run
	return &cp, nil
}

// List returns all runs, newest first.
func (r *Runner) List() []*Run {
	r.mu.Lock()
	live := make([]*liveRun, 0, len(r.runs))
	for _, lr := range r.runs {
		live = append(live, lr)
	}
	r.mu.Unlock()
	out := make([]*Run, 0, len(live))
	for _, lr := range live {
		lr.mu.Lock()
		cp := lr.Run
		out = append(out, &cp)
		lr.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out
}

// Stop terminates a running task.
func (r *Runner) Stop(id string) error {
	r.mu.Lock()
	lr, ok := r.runs[id]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	lr.mu.Lock()
	if lr.State != StateRunning {
		state := lr.State
		lr.mu.Unlock()
		return fmt.Errorf("run %q is not running (state=%s)", id, state)
	}
	lr.stopped = true
	lr.mu.Unlock()
	lr.cancel() // CommandContext kills the process on cancel
	return nil
}

// Log returns the tail of a run's log (up to maxBytes from the end).
func (r *Runner) Log(id string, maxBytes int64) (string, error) {
	r.mu.Lock()
	lr, ok := r.runs[id]
	r.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("run %q not found", id)
	}
	return tailFile(lr.LogPath, maxBytes)
}

func tailFile(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := fi.Size()
	if maxBytes <= 0 || size <= maxBytes {
		data, err := os.ReadFile(path)
		return string(data), err
	}
	if _, err := f.Seek(size-maxBytes, 0); err != nil {
		return "", err
	}
	buf := make([]byte, maxBytes)
	n, err := f.Read(buf)
	if err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}

func resolveArtifacts(repoPath string, patterns []string) []Artifact {
	var out []Artifact
	seen := map[string]bool{}
	for _, pat := range patterns {
		full := pat
		if !filepath.IsAbs(pat) {
			full = filepath.Join(repoPath, pat)
		}
		matches, err := filepath.Glob(full)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if seen[m] {
				continue
			}
			fi, err := os.Stat(m)
			if err != nil || fi.IsDir() {
				continue
			}
			seen[m] = true
			out = append(out, Artifact{Path: m, Size: fi.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
