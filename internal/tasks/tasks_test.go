package tasks

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newTestRunner(t *testing.T) *Runner {
	t.Helper()
	r, err := NewRunner(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func waitState(t *testing.T, r *Runner, id string, want State) *Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		run, err := r.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if run.State == want {
			return run
		}
		if run.State == StateSuccess || run.State == StateFailed || run.State == StateStopped {
			log, _ := r.Log(id, 4096)
			t.Fatalf("terminal state %s (wanted %s), err=%s exit=%d log=%q", run.State, want, run.Err, run.ExitCode, log)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for state %s", want)
	return nil
}

func TestLoadDefs(t *testing.T) {
	dir := t.TempDir()
	// Missing file -> no tasks, no error.
	defs, err := LoadDefs(dir)
	if err != nil || defs != nil {
		t.Fatalf("missing: %v %v", defs, err)
	}

	os.WriteFile(filepath.Join(dir, "repohub.toml"), []byte(`
[[task]]
name = "build"
command = "gradle assembleDebug"
artifacts = ["app/build/outputs/apk/*.apk"]

[[task]]
name = "test"
command = "go test ./..."
cwd = "backend"
env = { CGO_ENABLED = "0" }
`), 0o644)
	defs, err = LoadDefs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 2 {
		t.Fatalf("defs = %+v", defs)
	}
	if defs[0].Name != "build" || defs[0].Command != "gradle assembleDebug" {
		t.Fatalf("def0 = %+v", defs[0])
	}
	if len(defs[0].Artifacts) != 1 {
		t.Fatalf("artifacts = %+v", defs[0].Artifacts)
	}
	if defs[1].Cwd != "backend" || defs[1].Env["CGO_ENABLED"] != "0" {
		t.Fatalf("def1 = %+v", defs[1])
	}

	// Malformed file errors.
	os.WriteFile(filepath.Join(dir, "repohub.toml"), []byte("not [ valid toml"), 0o644)
	if _, err := LoadDefs(dir); err == nil || !strings.Contains(err.Error(), "repohub.toml") {
		t.Fatalf("err = %v", err)
	}

	// Duplicate names error.
	os.WriteFile(filepath.Join(dir, "repohub.toml"), []byte(`
[[task]]
name = "x"
command = "echo 1"
[[task]]
name = "x"
command = "echo 2"
`), 0o644)
	if _, err := LoadDefs(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunSuccessAndLog(t *testing.T) {
	r := newTestRunner(t)
	run, err := r.Start(t.TempDir(), Def{Name: "hello", Command: "echo hello-from-task"})
	if err != nil {
		t.Fatal(err)
	}
	if run.State != StateRunning {
		t.Fatalf("state = %s", run.State)
	}
	got := waitState(t, r, run.ID, StateSuccess)
	if got.ExitCode != 0 || got.FinishedAt == nil {
		t.Fatalf("run = %+v", got)
	}
	log, err := r.Log(run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "hello-from-task") {
		t.Fatalf("log = %q", log)
	}
	if !strings.Contains(log, "$ echo hello-from-task") {
		t.Fatalf("log missing command line: %q", log)
	}
	// List contains it, newest first.
	list := r.List()
	if len(list) != 1 || list[0].ID != run.ID {
		t.Fatalf("list = %+v", list)
	}
}

func TestRunFailure(t *testing.T) {
	r := newTestRunner(t)
	run, err := r.Start(t.TempDir(), Def{Name: "boom", Command: "echo about-to-fail >&2; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, r, run.ID, StateFailed)
	if got.ExitCode != 3 {
		t.Fatalf("exit = %d", got.ExitCode)
	}
	log, _ := r.Log(run.ID, 0)
	if !strings.Contains(log, "about-to-fail") {
		t.Fatalf("log = %q", log)
	}
}

func TestStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep via sh")
	}
	r := newTestRunner(t)
	run, err := r.Start(t.TempDir(), Def{Name: "sleep", Command: "sleep 30"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := r.Stop(run.ID); err != nil {
		t.Fatal(err)
	}
	got := waitState(t, r, run.ID, StateStopped)
	if got.Err != "stopped by user" {
		t.Fatalf("run = %+v", got)
	}
	// Stopping again fails.
	if err := r.Stop(run.ID); err == nil {
		t.Fatal("double stop should fail")
	}
	// Unknown run.
	if err := r.Stop("nope"); err == nil {
		t.Fatal("expected error")
	}
}

func TestArtifacts(t *testing.T) {
	r := newTestRunner(t)
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, "out"), 0o755)
	run, err := r.Start(repo, Def{
		Name:      "fake-build",
		Command:   "echo built",
		Artifacts: []string{"out/*.apk"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Create the artifact while the task "runs" (before it finishes is
	// fine: resolution happens at completion).
	os.WriteFile(filepath.Join(repo, "out", "app-debug.apk"), []byte("PK..."), 0o644)
	got := waitState(t, r, run.ID, StateSuccess)
	if len(got.Artifacts) != 1 {
		t.Fatalf("artifacts = %+v", got.Artifacts)
	}
	if got.Artifacts[0].Size != int64(len("PK...")) {
		t.Fatalf("size = %d", got.Artifacts[0].Size)
	}
}

func TestEnvAndCwd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh syntax")
	}
	r := newTestRunner(t)
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, "sub"), 0o755)
	run, err := r.Start(repo, Def{
		Name:    "envtest",
		Command: `echo "dir=$(basename $PWD) var=$TEST_VAR"`,
		Cwd:     "sub",
		Env:     map[string]string{"TEST_VAR": "42"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, r, run.ID, StateSuccess)
	log, _ := r.Log(got.ID, 0)
	if !strings.Contains(log, "dir=sub var=42") {
		t.Fatalf("log = %q", log)
	}
}
