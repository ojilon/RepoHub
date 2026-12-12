package forkinx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/gitread"
)

// setupFork builds: original repo -> bare "network" -> fork clone, with an
// "upstream" remote on the fork pointing at the original.
func setupFork(t *testing.T) (fork string, git *gitcli.Runner, orig string) {
	t.Helper()
	base := t.TempDir()
	orig = filepath.Join(base, "original")
	if err := os.MkdirAll(orig, 0o755); err != nil {
		t.Fatal(err)
	}
	git = mustGit(t, orig)
	gitRun(t, git, "init", "-b", "main")
	gitRun(t, git, "config", "user.email", "t@r.local")
	gitRun(t, git, "config", "user.name", "T")
	write(t, orig, "README.md", "# original\n")
	write(t, orig, "shared.txt", "base content\n")
	gitRun(t, git, "add", ".")
	gitRun(t, git, "commit", "-m", "initial")

	// Bare "network" copy so clones have somewhere to fetch from.
	network := filepath.Join(base, "network.git")
	bare := mustGit(t, base)
	gitRun(t, bare, "init", "--bare", "-b", "main", network)
	gitRun(t, git, "remote", "add", "origin", network)
	gitRun(t, git, "push", "origin", "main")

	// Clone the fork.
	fork = filepath.Join(base, "fork")
	runner := mustGit(t, base)
	gitRun(t, runner, "clone", network, fork)
	fg := mustGit(t, fork)
	gitRun(t, fg, "config", "user.email", "t@r.local")
	gitRun(t, fg, "config", "user.name", "T")
	// Point upstream at the ORIGINAL (not the network mirror).
	gitRun(t, fg, "remote", "add", "upstream", orig)
	// Push a second commit to the original so the fork starts behind.
	gitRun(t, git, "commit", "--allow-empty", "-m", "original advances")
	gitRun(t, git, "push", "origin", "main")
	return fork, fg, orig
}

func mustGit(t *testing.T, dir string) *gitcli.Runner {
	t.Helper()
	r, err := gitcli.New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func gitRun(t *testing.T, r *gitcli.Runner, args ...string) {
	t.Helper()
	if err := r.Run(args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatusNoUpstream(t *testing.T) {
	dir := t.TempDir()
	r := mustGit(t, dir)
	gitRun(t, r, "init", "-b", "main")
	_, err := Compare(dir, r)
	var nu NoUpstreamError
	if !errors.As(err, &nu) {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchAndBehindCount(t *testing.T) {
	fork, fg, _ := setupFork(t)

	// Before fetch: never fetched.
	st, err := Compare(fork, fg)
	if err != nil {
		t.Fatal(err)
	}
	if st.Fetched || st.Ahead != -1 {
		t.Fatalf("pre-fetch status = %+v", st)
	}

	// Fetch (local paths: no network needed).
	st, err = Fetch(context.Background(), fork, fg)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !st.Fetched {
		t.Fatalf("post-fetch status = %+v", st)
	}
	if st.Behind != 1 || st.Ahead != 0 {
		t.Fatalf("ahead/behind = %d/%d, want 0/1", st.Ahead, st.Behind)
	}
	if st.UpstreamRef == "" || !strings.HasPrefix(st.UpstreamRef, "upstream/") {
		t.Fatalf("upstream ref = %q", st.UpstreamRef)
	}
	if st.LastFetch.IsZero() {
		t.Fatal("LastFetch not set")
	}

	// Incoming commits = the one the original gained.
	commits, err := IncomingCommits(fork, fg, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Subject != "original advances" {
		t.Fatalf("incoming = %+v", commits)
	}

	// Diverged state: local commit + upstream commit.
	write(t, fork, "local.txt", "local\n")
	gitRun(t, fg, "add", ".")
	gitRun(t, fg, "commit", "-m", "local work")
	st, _ = Fetch(context.Background(), fork, fg)
	// upstream hasn't moved again; ahead=1 behind=1? behind is still 1
	// (the earlier upstream commit), ahead=1.
	if st.Ahead != 1 || st.Behind != 1 || !st.Diverged {
		t.Fatalf("diverged = %+v", st)
	}
}

func TestLocalEditsGuard(t *testing.T) {
	fork, fg, _ := setupFork(t)
	gitRun(t, fg, "fetch", "upstream")

	// Dirty the tree.
	write(t, fork, "README.md", "# dirty\n")
	st, err := Compare(fork, fg)
	if err != nil {
		t.Fatal(err)
	}
	if !st.LocalEdits || st.CanSync {
		t.Fatalf("guard failed: %+v", st)
	}
	if !strings.Contains(st.BlockReason, "local edits") {
		t.Fatalf("reason = %q", st.BlockReason)
	}
	if len(st.DirtyFiles) == 0 || st.DirtyFiles[0] != "README.md" {
		t.Fatalf("dirty files = %v", st.DirtyFiles)
	}
}

func TestUpdateSyncBranchDoesNotTouchWorktree(t *testing.T) {
	fork, fg, _ := setupFork(t)
	gitRun(t, fg, "fetch", "upstream")

	before, _ := fg.WithDir(fork).Output("rev-parse", "HEAD")
	branchBefore, _ := fg.WithDir(fork).Output("rev-parse", "--abbrev-ref", "HEAD")
	readmeBefore, _ := os.ReadFile(filepath.Join(fork, "README.md"))

	sync, err := UpdateSyncBranch(context.Background(), fork, fg)
	if err != nil {
		t.Fatalf("UpdateSyncBranch: %v", err)
	}
	if sync != "repohub-sync/main" {
		t.Fatalf("sync branch = %q", sync)
	}

	after, _ := fg.WithDir(fork).Output("rev-parse", "HEAD")
	branchAfter, _ := fg.WithDir(fork).Output("rev-parse", "--abbrev-ref", "HEAD")
	readmeAfter, _ := os.ReadFile(filepath.Join(fork, "README.md"))
	if string(before) != string(after) {
		t.Fatal("HEAD moved")
	}
	if string(branchBefore) != string(branchAfter) {
		t.Fatal("checked-out branch changed")
	}
	if string(readmeBefore) != string(readmeAfter) {
		t.Fatal("worktree file changed")
	}

	// Sync branch exists and points at the upstream tip.
	st, _ := Compare(fork, fg)
	if !st.SyncExists {
		t.Fatalf("status = %+v", st)
	}
	upHash, _ := fg.Output("rev-parse", "upstream/main")
	syncHash, _ := fg.Output("rev-parse", sync)
	if string(upHash) != string(syncHash) {
		t.Fatalf("sync tip %s != upstream %s", syncHash, upHash)
	}
}

func TestMergeSyncSuccessAndConflict(t *testing.T) {
	fork, fg, _ := setupFork(t)
	gitRun(t, fg, "fetch", "upstream")

	// Sync branch missing -> cannot merge.
	if ok, _, _ := CanMergeSync(fork, fg); ok {
		t.Fatal("should not merge without sync branch")
	}
	if _, err := UpdateSyncBranch(context.Background(), fork, fg); err != nil {
		t.Fatal(err)
	}

	// Clean merge: the incoming empty commit + README unchanged for us.
	if err := MergeSync(fork, fg); err != nil {
		t.Fatalf("MergeSync: %v", err)
	}
	// Now local main contains the upstream commit.
	out, _ := fg.Output("log", "--format=%s", "-3")
	if !strings.Contains(string(out), "original advances") {
		t.Fatalf("merge did not bring upstream commit: %s", out)
	}

	// Conflict case: modify shared.txt locally, then upstream moves the
	// same file differently and we merge again.
	write(t, fork, "shared.txt", "local version\n")
	gitRun(t, fg, "add", ".")
	gitRun(t, fg, "commit", "-m", "local change to shared")
	origDir := filepath.Join(filepath.Dir(fork), "original")
	write(t, origDir, "shared.txt", "upstream version\n")
	og := mustGit(t, origDir)
	gitRun(t, og, "add", ".")
	gitRun(t, og, "commit", "-m", "upstream change to shared")
	gitRun(t, fg, "fetch", "upstream")
	if _, err := UpdateSyncBranch(context.Background(), fork, fg); err != nil {
		t.Fatal(err)
	}
	err := MergeSync(fork, fg)
	if err == nil {
		t.Fatal("expected conflict")
	}
	var ce *ConflictError
	if !errors.As(err, &ce) {
		t.Fatalf("err type = %T: %v", err, err)
	}
	if len(ce.Files) != 1 || ce.Files[0] != "shared.txt" {
		t.Fatalf("conflict files = %v", ce.Files)
	}
	// Repo is in conflicted state; abort leaves it clean-ish (our commit).
	if err := AbortMerge(fg); err != nil {
		t.Fatalf("AbortMerge: %v", err)
	}
	status, err := gitread.Open(fork)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := status.Status()
	if st == nil {
		t.Fatal("status after abort")
	}
	// unmerged entries should be gone: shared.txt is now modified (our version)
	for _, f := range st.Files {
		if f.Index == "U" || f.Worktree == "U" {
			t.Fatalf("still unmerged: %+v", f)
		}
	}
}
