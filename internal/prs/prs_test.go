package prs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/store"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db)
}

// repoWithBranches builds: main (base) + feature (compare), feature adds
// one commit touching feature.txt only.
func repoWithBranches(t *testing.T) (path string, git *gitcli.Runner) {
	t.Helper()
	path = t.TempDir()
	git, err := gitcli.New("", path)
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := git.Run(args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "t@r.local")
	run("config", "user.name", "T")
	os.WriteFile(filepath.Join(path, "base.txt"), []byte("base\n"), 0o644)
	run("add", ".")
	run("commit", "-m", "base commit")
	run("checkout", "-b", "feature")
	os.WriteFile(filepath.Join(path, "feature.txt"), []byte("feature\n"), 0o644)
	run("add", ".")
	run("commit", "-m", "feature commit")
	run("checkout", "main")
	return path, git
}

func mustCreate(t *testing.T, s *Store, path string, base, compare string) *PR {
	t.Helper()
	pr, err := s.Create(path, 1, base, compare, "Add feature", "Notes in **markdown**")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return pr
}

func TestCreateValidation(t *testing.T) {
	s := newStore(t)
	path, _ := repoWithBranches(t)

	if _, err := s.Create(path, 1, "main", "main", "t", ""); !errors.Is(err, ErrSameBranch) {
		t.Fatalf("same branch err = %v", err)
	}
	if _, err := s.Create(path, 1, "main", "feature", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty title err = %v", err)
	}
	if _, err := s.Create(path, 1, "nope", "feature", "t", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad base err = %v", err)
	}
	if _, err := s.Create(path, 1, "main", "nope", "t", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad compare err = %v", err)
	}
	if _, err := s.Create(filepath.Join(t.TempDir(), "nogit"), 1, "main", "feature", "t", ""); err == nil {
		t.Fatal("non-repo should fail")
	}
}

func TestCRUDAndComments(t *testing.T) {
	s := newStore(t)
	path, _ := repoWithBranches(t)
	pr := mustCreate(t, s, path, "main", "feature")
	if pr.Status != StatusOpen || pr.Title != "Add feature" {
		t.Fatalf("pr = %+v", pr)
	}

	list, err := s.List(1, "")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list, _ := s.List(1, "open"); len(list) != 1 {
		t.Fatalf("open list = %v", list)
	}
	if list, _ := s.List(1, "merged"); len(list) != 0 {
		t.Fatalf("merged list = %v", list)
	}

	c, err := s.AddComment(pr.ID, "looks good")
	if err != nil {
		t.Fatal(err)
	}
	if c.Author != "local" {
		t.Fatalf("comment = %+v", c)
	}
	if _, err := s.AddComment(pr.ID, "  "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty comment err = %v", err)
	}

	got, err := s.Get(pr.ID)
	if err != nil || len(got.Comments) != 1 {
		t.Fatalf("get = %+v, %v", got, err)
	}

	updated, err := s.Update(pr.ID, "Better title", "More notes", StatusClosed)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Better title" || updated.Status != StatusClosed {
		t.Fatalf("updated = %+v", updated)
	}
	// Reopen
	updated, _ = s.Update(pr.ID, "", "", StatusOpen)
	if updated.Status != StatusOpen {
		t.Fatalf("reopen = %+v", updated)
	}
	// merged status not settable directly
	if _, err := s.Update(pr.ID, "", "", StatusMerged); !errors.Is(err, ErrInvalid) {
		t.Fatalf("merged err = %v", err)
	}

	if err := s.DeleteComment(c.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(pr.ID)
	if len(got.Comments) != 0 {
		t.Fatalf("comments = %+v", got.Comments)
	}
	if err := s.DeleteComment(c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("double delete = %v", err)
	}
}

func TestDiffAndCommits(t *testing.T) {
	s := newStore(t)
	path, git := repoWithBranches(t)
	pr := mustCreate(t, s, path, "main", "feature")

	commits, err := Commits(path, git, pr)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Subject != "feature commit" {
		t.Fatalf("commits = %+v", commits)
	}

	diff, err := Diff(git, pr)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(diff, "+feature") || !contains(diff, "feature.txt") {
		t.Fatalf("diff = %q", diff)
	}
	stat, err := DiffStat(git, pr)
	if err != nil || !contains(stat, "feature.txt") {
		t.Fatalf("stat = %q, %v", stat, err)
	}
}

func TestMergeabilityCleanAndConflict(t *testing.T) {
	s := newStore(t)
	path, git := repoWithBranches(t)
	pr := mustCreate(t, s, path, "main", "feature")

	state, conflicts, err := Mergeability(git, pr)
	if err != nil {
		t.Fatal(err)
	}
	if state != MergeClean || len(conflicts) != 0 {
		t.Fatalf("state = %s conflicts = %v", state, conflicts)
	}

	// Make both sides touch base.txt differently -> conflict.
	os.WriteFile(filepath.Join(path, "base.txt"), []byte("main version\n"), 0o644)
	if err := git.Run("commit", "-am", "main change"); err != nil {
		t.Fatal(err)
	}
	if err := git.Run("checkout", "feature"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(path, "base.txt"), []byte("feature version\n"), 0o644)
	if err := git.Run("commit", "-am", "feature change"); err != nil {
		t.Fatal(err)
	}
	if err := git.Run("checkout", "main"); err != nil {
		t.Fatal(err)
	}

	state, conflicts, err = Mergeability(git, pr)
	if err != nil {
		t.Fatal(err)
	}
	if state != MergeConflict {
		t.Fatalf("state = %s", state)
	}
	if len(conflicts) != 1 || conflicts[0] != "base.txt" {
		t.Fatalf("conflicts = %v", conflicts)
	}

	// Merge attempt: dirty tree refused first.
	os.WriteFile(filepath.Join(path, "dirty.txt"), []byte("x"), 0o644)
	if _, err := s.Merge(path, git, pr.ID); !errors.Is(err, ErrDirtyTree) {
		t.Fatalf("dirty err = %v", err)
	}
	os.Remove(filepath.Join(path, "dirty.txt"))

	// Conflict merge: PR stays open, repo left conflicted.
	result, err := s.Merge(path, git, pr.ID)
	if err == nil {
		t.Fatal("expected conflict error")
	}
	var ce *ConflictError
	if !errors.As(err, &ce) || len(ce.Files) != 1 || ce.Files[0] != "base.txt" {
		t.Fatalf("err = %#v", err)
	}
	if result.Status != StatusOpen {
		t.Fatalf("PR status after failed merge = %s", result.Status)
	}
	// Resolve: take ours, continue merge.
	if err := git.Run("checkout", "--ours", "base.txt"); err != nil {
		t.Fatal(err)
	}
	if err := git.Run("add", "base.txt"); err != nil {
		t.Fatal(err)
	}
	if err := git.Run("commit", "--no-edit"); err != nil {
		t.Fatal(err)
	}
}

func TestMergeSuccess(t *testing.T) {
	s := newStore(t)
	path, git := repoWithBranches(t)
	pr := mustCreate(t, s, path, "main", "feature")

	merged, err := s.Merge(path, git, pr.ID)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if merged.Status != StatusMerged || merged.MergeCommit == "" {
		t.Fatalf("merged = %+v", merged)
	}
	// feature.txt now exists on main.
	if _, err := os.Stat(filepath.Join(path, "feature.txt")); err != nil {
		t.Fatalf("file missing after merge: %v", err)
	}
	// Mergeability of a merged PR reports clean.
	state, _, _ := Mergeability(git, merged)
	if state != MergeClean {
		t.Fatalf("state = %s", state)
	}
	// Double merge refused.
	if _, err := s.Merge(path, git, pr.ID); err == nil {
		t.Fatal("double merge should fail")
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
