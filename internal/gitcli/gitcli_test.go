package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestRepo creates a temp repository with one committed file and returns
// its path. Uses the real git binary (no mocks), as required.
func newTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	r, err := New("", dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := r.Run("init", "-b", "main"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	// Identity for commits (global config may be absent in CI).
	if err := r.Run("config", "user.email", "test@repohub.local"); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("config", "user.name", "RepoHub Test"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("add", "."); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("commit", "-m", "initial commit"); err != nil {
		t.Fatalf("git commit: %v", err)
	}
	return dir
}

func TestDiscoverFindsGit(t *testing.T) {
	p, err := Discover()
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if p == "" {
		t.Fatal("empty git path")
	}
}

func TestOutputAndErrors(t *testing.T) {
	dir := newTestRepo(t)
	r, err := New("", dir)
	if err != nil {
		t.Fatal(err)
	}

	out, err := r.Output("rev-parse", "--is-inside-work-tree")
	if err != nil {
		t.Fatalf("rev-parse: %v", err)
	}
	if strings.TrimSpace(string(out)) != "true" {
		t.Fatalf("unexpected: %q", out)
	}

	// Failing command must carry stderr in the error.
	_, err = r.Output("status", "--definitely-bogus-flag")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "status") {
		t.Fatalf("error should name the command: %v", err)
	}
	if !strings.Contains(err.Error(), "bogus-flag") {
		t.Fatalf("error should carry stderr: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	dir := newTestRepo(t)
	r, err := New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if err := r.RunContext(ctx, "log", "--all"); err == nil {
		t.Fatal("expected context deadline error")
	}
}

func TestWithDir(t *testing.T) {
	dir := newTestRepo(t)
	r, err := New("", "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.WithDir(dir).Output("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "main" {
		t.Fatalf("got %q", out)
	}
}
