package stats

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/store"
)

// initRepo creates a real git repository with commits.
func initRepo(t *testing.T, dir string) *gitcli.Runner {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := gitcli.New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	must := func(args ...string) {
		t.Helper()
		if err := r.Run(args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	must("init", "-b", "main")
	must("config", "user.email", "t@r.local")
	must("config", "user.name", "T")
	return r
}

func commitFile(t *testing.T, r *gitcli.Runner, name, content, msg string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(r.Dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("add", "."); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("commit", "-m", msg); err != nil {
		t.Fatal(err)
	}
}

func TestComputeLanguagesAndSize(t *testing.T) {
	dir := t.TempDir()
	r := initRepo(t, dir)
	commitFile(t, r, "main.go", strings.Repeat("package main\n", 10), "go") // 130 bytes
	commitFile(t, r, "app.ts", strings.Repeat("export {}\n", 5), "ts")      // 50 bytes
	// .git dir gets counted in GitDirBytes only.
	if err := os.MkdirAll(filepath.Join(dir, ".git", "extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "extra", "blob"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := Compute(1, dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Languages) != 2 {
		t.Fatalf("languages = %+v", snap.Languages)
	}
	if snap.Languages[0].Name != "Go" { // Go is bigger
		t.Fatalf("sorted wrong: %+v", snap.Languages)
	}
	if snap.SizeBytes != 130+50 {
		t.Fatalf("size = %d", snap.SizeBytes)
	}
	if snap.GitDirBytes < 5 {
		t.Fatalf("git dir bytes = %d", snap.GitDirBytes)
	}
	if snap.Languages[0].Percent <= snap.Languages[1].Percent {
		t.Fatalf("percentages = %+v", snap.Languages)
	}
	if snap.Clean != true {
		t.Fatalf("clean = %+v", snap)
	}
	if snap.BranchCount != 1 || snap.HeadBranch != "main" {
		t.Fatalf("branches = %+v", snap)
	}
	if snap.LastCommit.IsZero() {
		t.Fatal("last commit not set")
	}
	if snap.CommitCount != 2 {
		t.Fatalf("commit count = %d", snap.CommitCount)
	}
}

func TestComputeDirtyState(t *testing.T) {
	dir := t.TempDir()
	r := initRepo(t, dir)
	commitFile(t, r, "a.txt", "one\n", "c1")

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := Compute(1, dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Clean {
		t.Fatal("expected dirty")
	}
	if snap.DirtyFiles != 1 {
		t.Fatalf("dirty = %d", snap.DirtyFiles)
	}
	if snap.Untracked != 1 {
		t.Fatalf("untracked = %d", snap.Untracked)
	}
}

func TestAheadBehind(t *testing.T) {
	dir := t.TempDir()
	r := initRepo(t, dir)
	commitFile(t, r, "a.txt", "one\n", "c1")

	// Bare remote + push to establish upstream.
	remote := t.TempDir()
	rr, err := gitcli.New("", remote)
	if err != nil {
		t.Fatal(err)
	}
	if err := rr.Run("init", "--bare", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("remote", "add", "origin", remote); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("push", "-u", "origin", "main"); err != nil {
		t.Fatal(err)
	}

	// In sync.
	snap, err := Compute(1, dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if snap.AheadBehind == nil || snap.AheadBehind.Ahead != 0 || snap.AheadBehind.Behind != 0 {
		t.Fatalf("in-sync ab = %+v", snap.AheadBehind)
	}

	// Local commit -> ahead 1.
	commitFile(t, r, "b.txt", "two\n", "c2")
	snap, _ = Compute(1, dir, r)
	if snap.AheadBehind == nil || snap.AheadBehind.Ahead != 1 || snap.AheadBehind.Behind != 0 {
		t.Fatalf("ahead ab = %+v", snap.AheadBehind)
	}

	// Remote commit -> behind 1: clone the bare remote elsewhere, push a
	// commit, then fetch here.
	tmpClone := filepath.Join(t.TempDir(), "c")
	cloneRunner, _ := gitcli.New("", "")
	if err := cloneRunner.Run("clone", remote, tmpClone); err != nil {
		t.Fatal(err)
	}
	cr := cloneRunner.WithDir(tmpClone)
	if err := cr.Run("config", "user.email", "t@r.local"); err != nil {
		t.Fatal(err)
	}
	if err := cr.Run("config", "user.name", "T"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpClone, "remote.txt"), []byte("r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cr.Run("add", "."); err != nil {
		t.Fatal(err)
	}
	if err := cr.Run("commit", "-m", "remote commit"); err != nil {
		t.Fatal(err)
	}
	if err := cr.Run("push", "origin", "main"); err != nil {
		t.Fatal(err)
	}

	if err := r.Run("fetch", "origin"); err != nil {
		t.Fatal(err)
	}
	snap, _ = Compute(1, dir, r)
	if snap.AheadBehind == nil || snap.AheadBehind.Ahead != 1 || snap.AheadBehind.Behind != 1 {
		t.Fatalf("diverged ab = %+v", snap.AheadBehind)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	snap := &Snapshot{
		RepoID:     7,
		ComputedAt: time.Now().UTC(),
		Languages:  []Language{{Name: "Go", Bytes: 10, Percent: 100}},
	}
	if err := Save(db, snap); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCached(db, 7, time.Minute)
	if err != nil {
		t.Fatalf("fresh load: %v", err)
	}
	if len(got.Languages) != 1 || got.Languages[0].Name != "Go" {
		t.Fatalf("got = %+v", got)
	}

	// Stale entry reports ErrStale but still returns data.
	snap.ComputedAt = time.Now().Add(-2 * time.Hour)
	if err := Save(db, snap); err != nil {
		t.Fatal(err)
	}
	got, err = LoadCached(db, 7, time.Minute)
	if err != ErrStale {
		t.Fatalf("err = %v", err)
	}
	if got == nil {
		t.Fatal("stale data should still be returned")
	}

	if err := Invalidate(db, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCached(db, 7, time.Minute); err == nil {
		t.Fatal("expected cache miss")
	}
}

func TestDiskUsage(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	os.WriteFile(filepath.Join(a, "f1"), make([]byte, 100), 0o644)
	os.WriteFile(filepath.Join(b, "f2"), make([]byte, 250), 0o644)
	if got := DiskUsage([]string{a, b, filepath.Join(a, "missing")}); got != 350 {
		t.Fatalf("got = %d", got)
	}
}
