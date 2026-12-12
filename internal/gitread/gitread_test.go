package gitread

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ojilon/RepoHub/internal/gitcli"
)

// newTestRepo builds a real temp repository with history using the git
// binary (no mocks), exercising gitcli as a side effect.
func newTestRepo(t *testing.T) (*Repo, *gitcli.Runner, string) {
	t.Helper()
	dir := t.TempDir()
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
	must("config", "user.email", "test@repohub.local")
	must("config", "user.name", "RepoHub Test")

	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "# demo\n")
	write("src/main.go", "package main\n")
	must("add", ".")
	must("commit", "-m", "first commit")

	write("README.md", "# demo v2\n")
	must("add", ".")
	must("commit", "-m", "second commit")

	repo, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return repo, r, dir
}

func TestHeadAndLog(t *testing.T) {
	repo, _, _ := newTestRepo(t)

	name, hash, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	if name != "main" {
		t.Fatalf("branch = %q", name)
	}
	if len(hash) != 40 {
		t.Fatalf("hash = %q", hash)
	}

	log, err := repo.Log(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 2 {
		t.Fatalf("want 2 commits, got %d", len(log))
	}
	if log[0].Subject != "second commit" || log[1].Subject != "first commit" {
		t.Fatalf("order wrong: %+v", log)
	}
	if log[0].ShortHash != log[0].Hash[:7] {
		t.Fatal("short hash mismatch")
	}
	if log[0].AuthorName != "RepoHub Test" {
		t.Fatalf("author = %q", log[0].AuthorName)
	}

	// Single commit lookup by hash.
	c, err := repo.Commit(log[1].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if c.Subject != "first commit" {
		t.Fatalf("got %q", c.Subject)
	}
}

func TestBranches(t *testing.T) {
	repo, r, dir := newTestRepo(t)
	if err := r.Run("checkout", "-b", "feature"); err != nil {
		t.Fatal(err)
	}
	branches, err := repo.Branches()
	if err != nil {
		t.Fatal(err)
	}
	if len(branches) != 2 {
		t.Fatalf("want 2 branches, got %d", len(branches))
	}
	// feature was just created from main tip: both have same commit time,
	// sort must still be deterministic by name in that case.
	var foundFeature, foundHead bool
	for _, b := range branches {
		if b.Name == "feature" {
			foundFeature = true
		}
		if b.Name == "feature" && b.IsHead {
			foundHead = true
		}
	}
	if !foundFeature || !foundHead {
		t.Fatalf("branches = %+v", branches)
	}
	_ = dir
}

func TestStatusAgainstGitPorcelain(t *testing.T) {
	repo, r, dir := newTestRepo(t)

	// Clean tree.
	st, err := repo.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Clean || len(st.Files) != 0 {
		t.Fatalf("want clean, got %+v", st)
	}
	if st.Branch != "main" {
		t.Fatalf("branch = %q", st.Branch)
	}

	// One modified, one staged, one untracked file.
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("changed\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "staged.txt"), []byte("staged\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("new\n"), 0o644)
	r.Run("add", "staged.txt")

	st, err = repo.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Clean {
		t.Fatal("expected dirty tree")
	}
	byPath := map[string]FileStatus{}
	for _, f := range st.Files {
		byPath[f.Path] = f
	}
	if f := byPath["README.md"]; f.Worktree != "M" {
		t.Fatalf("README.md = %+v", f)
	}
	if f := byPath["staged.txt"]; f.Index != "A" {
		t.Fatalf("staged.txt = %+v", f)
	}
	if f := byPath["untracked.txt"]; f.Worktree != "?" {
		t.Fatalf("untracked.txt = %+v", f)
	}
	if st.Staged != 1 || st.Untracked != 1 {
		t.Fatalf("counters: %+v", st)
	}

	// Cross-check the file set against `git status --porcelain`.
	out, err := r.Output("status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	porcelain := map[string]bool{}
	for _, line := range gitcli.Line(out) {
		if len(line) < 4 {
			continue
		}
		porcelain[strings.TrimSpace(line[3:])] = true
	}
	if len(porcelain) != len(st.Files) {
		t.Fatalf("porcelain=%v gitread=%v", porcelain, st.Files)
	}
	for p := range porcelain {
		if _, ok := byPath[p]; !ok {
			t.Fatalf("missing %q in gitread status", p)
		}
	}
}

func TestTreeAndFileContent(t *testing.T) {
	repo, _, _ := newTestRepo(t)

	root, err := repo.Tree("HEAD", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(root) != 2 {
		t.Fatalf("root entries: %+v", root)
	}
	if !root[0].IsDir || root[0].Name != "src" {
		t.Fatalf("dirs first: %+v", root[0])
	}

	src, err := repo.Tree("HEAD", "src")
	if err != nil {
		t.Fatal(err)
	}
	if len(src) != 1 || src[0].Name != "main.go" || src[0].IsDir {
		t.Fatalf("src entries: %+v", src)
	}
	if src[0].Size == 0 {
		t.Fatal("expected non-zero file size")
	}

	content, err := repo.FileContent("HEAD", "src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "package main") {
		t.Fatalf("content = %q", content)
	}

	// First commit still shows the old README.
	content, err = repo.FileContent("HEAD~1", "README.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(content)) != "# demo" {
		t.Fatalf("HEAD~1 README = %q", content)
	}

	if _, err := repo.Tree("HEAD", "nope"); err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestOpenRejectsNonRepo(t *testing.T) {
	if _, err := Open(t.TempDir()); err != ErrNotARepository {
		t.Fatalf("err = %v", err)
	}
	if IsRepository(t.TempDir()) {
		t.Fatal("IsRepository should be false")
	}
}

// TestAgainstRealRepository opens this very source tree (a real repo with
// history) and cross-checks the first log entry with `git log`.
func TestAgainstRealRepository(t *testing.T) {
	wd, err := os.Getwd() // internal/gitread inside the repo
	if err != nil {
		t.Fatal(err)
	}
	repo, err := Open(wd)
	if err != nil {
		t.Skipf("not running inside a repo: %v", err)
	}
	log, err := repo.Log(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) == 0 {
		t.Fatal("no commits read")
	}
	r, err := gitcli.New("", wd)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Output("log", "-5", "--format=%H %s")
	if err != nil {
		t.Fatal(err)
	}
	lines := gitcli.Line(out)
	if len(lines) != len(log) {
		t.Fatalf("git log lines=%d gitread=%d", len(lines), len(log))
	}
	for i, l := range lines {
		parts := strings.SplitN(l, " ", 2)
		if parts[0] != log[i].Hash {
			t.Fatalf("line %d: git=%s gitread=%s", i, parts[0], log[i].Hash)
		}
	}
}
