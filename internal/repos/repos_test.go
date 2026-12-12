package repos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/store"
)

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db)
}

// initRepo creates a real git repository at dir.
func initRepo(t *testing.T, dir string, remotes map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := gitcli.New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Run("init", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("config", "user.email", "t@r.local"); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("config", "user.name", "T"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("add", "."); err != nil {
		t.Fatal(err)
	}
	if err := r.Run("commit", "-m", "c1"); err != nil {
		t.Fatal(err)
	}
	for name, url := range remotes {
		if err := r.Run("remote", "add", name, url); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAddListGetRemove(t *testing.T) {
	reg := newRegistry(t)
	dir := filepath.Join(t.TempDir(), "myproject")
	initRepo(t, dir, map[string]string{"origin": "https://example.com/x.git"})

	repo, err := reg.Add(dir)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if repo.Name != "myproject" || repo.Kind != KindPersonal {
		t.Fatalf("repo = %+v", repo)
	}
	if repo.RemoteURL != "https://example.com/x.git" {
		t.Fatalf("remote = %q", repo.RemoteURL)
	}
	if repo.ID == 0 {
		t.Fatal("expected id")
	}

	// Duplicate add fails.
	if _, err := reg.Add(dir); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("dup err = %v", err)
	}
	// Non-repo path fails.
	if _, err := reg.Add(t.TempDir()); !errors.Is(err, ErrNotARepository) {
		t.Fatalf("non-repo err = %v", err)
	}

	list, err := reg.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	got, err := reg.Get(repo.ID)
	if err != nil || got.Path != dir {
		t.Fatalf("get = %+v, %v", got, err)
	}
	got2, err := reg.GetByPath(dir)
	if err != nil || got2.ID != repo.ID {
		t.Fatalf("getByPath = %+v, %v", got2, err)
	}

	if err := reg.Remove(repo.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Get(repo.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after remove: %v", err)
	}
	if err := reg.Remove(repo.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove: %v", err)
	}
	// Removing must not touch the files on disk.
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf("files were deleted: %v", err)
	}
}

func TestForkDetection(t *testing.T) {
	reg := newRegistry(t)
	dir := filepath.Join(t.TempDir(), "forked")
	initRepo(t, dir, map[string]string{
		"origin":   "https://github.com/me/forked.git",
		"upstream": "https://github.com/other/original.git",
	})
	repo, err := reg.Add(dir)
	if err != nil {
		t.Fatal(err)
	}
	if repo.Kind != KindFork {
		t.Fatalf("kind = %s", repo.Kind)
	}
	if repo.Upstream != "https://github.com/other/original.git" {
		t.Fatalf("upstream = %q", repo.Upstream)
	}
}

func TestKindAndTags(t *testing.T) {
	reg := newRegistry(t)
	dir := filepath.Join(t.TempDir(), "p")
	initRepo(t, dir, nil)
	repo, err := reg.Add(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SetKind(repo.ID, KindReference); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetKind(repo.ID, "bogus"); err == nil {
		t.Fatal("expected kind validation error")
	}
	if err := reg.SetTags(repo.ID, []string{"android", "side"}); err != nil {
		t.Fatal(err)
	}
	got, err := reg.Get(repo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != KindReference || len(got.Tags) != 2 || got.Tags[0] != "android" {
		t.Fatalf("got %+v", got)
	}
}

func TestMove(t *testing.T) {
	reg := newRegistry(t)
	base := t.TempDir()
	oldPath := filepath.Join(base, "oldname")
	initRepo(t, oldPath, nil)
	repo, err := reg.Add(oldPath)
	if err != nil {
		t.Fatal(err)
	}

	newPath := filepath.Join(base, "newname")
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	moved, err := reg.Move(repo.ID, newPath)
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if moved.Path != newPath || moved.Name != "newname" {
		t.Fatalf("moved = %+v", moved)
	}
	if _, err := reg.GetByPath(oldPath); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old path still registered: %v", err)
	}

	// Moving to a non-repository must fail and keep the row intact.
	if _, err := reg.Move(repo.ID, t.TempDir()); err == nil {
		t.Fatal("expected error moving to non-repo")
	}
	again, err := reg.Get(repo.ID)
	if err != nil || again.Path != newPath {
		t.Fatalf("row damaged: %+v %v", again, err)
	}
}

func TestScanFolders(t *testing.T) {
	reg := newRegistry(t)
	base := t.TempDir()

	// layout: base/{repoA, group/repoB, group/deep/repoC, plain/}
	initRepo(t, filepath.Join(base, "repoA"), nil)
	initRepo(t, filepath.Join(base, "group", "repoB"), nil)
	initRepo(t, filepath.Join(base, "group", "deep", "repoC"), nil)
	if err := os.MkdirAll(filepath.Join(base, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := reg.ScanFolders([]string{base}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 3 {
		t.Fatalf("added = %+v", res.Added)
	}
	if n, _ := reg.Count(); n != 3 {
		t.Fatalf("count = %d", n)
	}

	// Second scan adds nothing.
	res, err = reg.ScanFolders([]string{base}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 || res.Skipped != 3 {
		t.Fatalf("rescan = %+v", res)
	}
}

func TestScanDepthLimit(t *testing.T) {
	reg := newRegistry(t)
	base := t.TempDir()
	initRepo(t, filepath.Join(base, "top"), nil)
	initRepo(t, filepath.Join(base, "a", "b", "deep"), nil)

	// Depth 1: base/top only (base=a/b/deep needs depth 3).
	res, err := reg.ScanFolders([]string{base}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 1 || res.Added[0].Name != "top" {
		t.Fatalf("added = %+v", res.Added)
	}
}

func TestScanRootDefaultsDepthStopsAtReposAndAppliesHints(t *testing.T) {
	reg := newRegistry(t)
	root := t.TempDir()
	if _, err := reg.ScanRoot(" "); err == nil {
		t.Fatal("expected an empty scan root to fail")
	}
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.ScanRoot(file); err == nil {
		t.Fatal("expected a non-directory scan root to fail")
	}

	deepPath := filepath.Join(root, "ref", "a", "b", "c", "d", "e", "f", "deep")
	initRepo(t, deepPath, nil)
	vendorPath := filepath.Join(root, "vendor", "vendored")
	initRepo(t, vendorPath, nil)
	forkPath := filepath.Join(root, "forks", "my-fork")
	initRepo(t, forkPath, nil)

	outerPath := filepath.Join(root, "outer")
	initRepo(t, outerPath, nil)
	initRepo(t, filepath.Join(outerPath, "nested"), nil)

	res, err := reg.ScanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 4 {
		t.Fatalf("added = %+v", res.Added)
	}

	got := make(map[string]Repo, len(res.Added))
	for _, repo := range res.Added {
		got[repo.Name] = repo
	}
	if _, ok := got["nested"]; ok {
		t.Fatal("scanner descended into a registered repository")
	}
	if repo := got["deep"]; repo.Kind != KindReference || len(repo.Tags) != 1 || repo.Tags[0] != "reference" {
		t.Fatalf("deep repo hints = %+v", repo)
	}
	if repo := got["vendored"]; repo.Kind != KindReference || len(repo.Tags) != 1 || repo.Tags[0] != "vendor" {
		t.Fatalf("vendor repo hints = %+v", repo)
	}
	if repo := got["my-fork"]; repo.Kind != KindFork || len(repo.Tags) != 1 || repo.Tags[0] != "fork" {
		t.Fatalf("fork repo hints = %+v", repo)
	}
}
