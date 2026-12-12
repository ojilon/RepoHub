// Package forkinx implements fork synchronisation: comparing a fork
// against its upstream remote, fetching incoming commits, maintaining a
// dedicated sync branch, and merging it on explicit action.
//
// Safety rules (from the design spec):
//   - Never touch the user's working branches without explicit action —
//     the sync branch (repohub-sync/<base>) is updated with a fetch
//     refspec, which never checks anything out.
//   - Sync is disabled while the working tree has local edits; the reason
//     names the blocking files.
//   - All comparisons work offline against the last fetched remote-tracking
//     refs; only Fetch needs the network.
package forkinx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/gitread"
)

// SyncBranchPrefix is the namespace for RepoHub-managed sync branches.
const SyncBranchPrefix = "repohub-sync/"

// Status is the fork/upstream comparison for the current branch.
type Status struct {
	RepoPath     string    `json:"repoPath"`
	UpstreamURL  string    `json:"upstreamUrl"` // "" = no upstream remote
	UpstreamRef  string    `json:"upstreamRef"` // e.g. upstream/main ("" = never fetched)
	Fetched      bool      `json:"fetched"`     // upstream tracking ref exists
	LastFetch    time.Time `json:"lastFetch"`   // FETCH_HEAD mtime
	LocalBranch  string    `json:"localBranch"`
	SyncBranch   string    `json:"syncBranch"` // repohub-sync/<base>
	SyncExists   bool      `json:"syncExists"`
	Ahead        int       `json:"ahead"`  // local commits not upstream (-1 = unknown)
	Behind       int       `json:"behind"` // upstream commits not local (-1 = unknown)
	Diverged     bool      `json:"diverged"`
	LocalEdits   bool      `json:"localEdits"`
	DirtyFiles   []string  `json:"dirtyFiles"` // blocking files (first 20)
	CanSync      bool      `json:"canSync"`
	BlockReason  string    `json:"blockReason,omitempty"`
	OfflineStale bool      `json:"offlineStale"` // counts from last fetch, not now
}

// ConflictError reports a merge that stopped with conflicts.
type ConflictError struct {
	Files []string
	Msg   string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("merge conflicts in %d file(s): %s", len(e.Files), strings.Join(e.Files, ", "))
}

// NoUpstreamError means the repository has no upstream remote configured.
type NoUpstreamError struct{}

func (NoUpstreamError) Error() string {
	return "no upstream remote configured (add a remote named 'upstream')"
}

// findUpstream returns the upstream remote URL (prefers remote "upstream",
// falls back to any non-origin remote for convenience).
func findUpstream(path string) (name, url string, err error) {
	gr, err := gitread.Open(path)
	if err != nil {
		return "", "", err
	}
	remotes, err := gr.Remotes()
	if err != nil {
		return "", "", err
	}
	var fallbackName, fallbackURL string
	for _, rm := range remotes {
		u := ""
		if len(rm.URLs) > 0 {
			u = rm.URLs[0]
		}
		if rm.Name == "upstream" {
			return rm.Name, u, nil
		}
		if rm.Name != "origin" && fallbackName == "" {
			fallbackName, fallbackURL = rm.Name, u
		}
	}
	if fallbackName != "" {
		return fallbackName, fallbackURL, nil
	}
	return "", "", NoUpstreamError{}
}

// upstreamTrackingRef resolves upstream/<default>. Sources, in order:
// the symbolic refs/remotes/<remote>/HEAD (written by clone or
// `remote set-head`), then the conventional main/master remote-tracking
// refs. "" when the upstream was never fetched.
func upstreamTrackingRef(git *gitcli.Runner, remote string) string {
	if out, err := git.Output("symbolic-ref", "--short", "refs/remotes/"+remote+"/HEAD"); err == nil {
		if ref := strings.TrimSpace(string(out)); ref != "" && strings.HasPrefix(ref, remote+"/") {
			return ref
		}
	}
	for _, branch := range []string{"main", "master"} {
		ref := remote + "/" + branch
		if _, err := git.Output("show-ref", "--verify", "--quiet", "refs/remotes/"+ref); err == nil {
			return ref
		}
	}
	return ""
}

// Compare builds the offline-safe fork/upstream comparison. It never
// touches the network.
func Compare(path string, git *gitcli.Runner) (*Status, error) {
	gr, err := gitread.Open(path)
	if err != nil {
		return nil, err
	}
	remote, url, err := findUpstream(path)
	if err != nil {
		if _, ok := err.(NoUpstreamError); ok {
			return &Status{RepoPath: path}, err
		}
		return nil, err
	}
	st := &Status{
		RepoPath: path, UpstreamURL: url,
		Ahead: -1, Behind: -1,
	}
	if name, _, err := gr.Head(); err == nil && name != "" {
		st.LocalBranch = name
	}
	st.SyncBranch = SyncBranchPrefix + defaultBase(st.LocalBranch)

	// Last fetch time from FETCH_HEAD (rewritten on every fetch).
	if fi, err := os.Stat(filepath.Join(path, ".git", "FETCH_HEAD")); err == nil {
		st.LastFetch = fi.ModTime().UTC()
	}

	st.UpstreamRef = upstreamTrackingRef(git, remote)
	if st.UpstreamRef != "" {
		st.Fetched = true
		if out, err := git.Output("rev-list", "--left-right", "--count", "HEAD..."+st.UpstreamRef); err == nil {
			if f := strings.Fields(string(out)); len(f) == 2 {
				fmt.Sscanf(f[0], "%d", &st.Ahead)
				fmt.Sscanf(f[1], "%d", &st.Behind)
				st.Diverged = st.Ahead > 0 && st.Behind > 0
			}
		}
	}
	// Sync branch existence.
	if _, err := git.Output("rev-parse", "--verify", "--quiet", "refs/heads/"+st.SyncBranch); err == nil {
		st.SyncExists = true
	}

	// Local edits guard.
	if status, err := gr.Status(); err == nil && !status.Clean {
		st.LocalEdits = true
		for i, f := range status.Files {
			if i >= 20 {
				break
			}
			st.DirtyFiles = append(st.DirtyFiles, f.Path)
		}
	}
	st.evaluate()
	return st, nil
}

func (s *Status) evaluate() {
	switch {
	case s.UpstreamURL == "":
		s.CanSync = false
		s.BlockReason = "no upstream remote"
	case s.LocalEdits:
		s.CanSync = false
		s.BlockReason = fmt.Sprintf("local edits in %d file(s) must be committed or stashed first", len(s.DirtyFiles))
	default:
		s.CanSync = true
	}
}

func defaultBase(branch string) string {
	if branch == "" {
		return "main"
	}
	return branch
}

// Fetch fetches the upstream remote (network). Returns a refreshed Status.
// On success the caller may re-run Status; on error the previous state is
// untouched (the UI shows the failure without dropping cached counts).
func Fetch(ctx context.Context, path string, git *gitcli.Runner) (*Status, error) {
	remote, _, err := findUpstream(path)
	if err != nil {
		return nil, err
	}
	if err := git.RunContext(ctx, "fetch", remote); err != nil {
		return nil, err
	}
	// Keep the remote HEAD symbolic ref fresh (best effort; used to resolve
	// the upstream default branch offline afterwards).
	_ = git.Run("remote", "set-head", remote, "-a")
	return Compare(path, git)
}

// IncomingCommits returns up to limit commits that upstream has and the
// local branch does not (offline: uses remote-tracking refs).
func IncomingCommits(path string, git *gitcli.Runner, limit int) ([]gitread.Commit, error) {
	st, err := Compare(path, git)
	if err != nil {
		return nil, err
	}
	if !st.Fetched {
		return nil, fmt.Errorf("never fetched: %w", NoUpstreamError{})
	}
	if limit <= 0 {
		limit = 50
	}
	out, err := git.Output("log", fmt.Sprintf("--max-count=%d", limit),
		"--format=%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f%b%x1e",
		"HEAD.."+st.UpstreamRef)
	if err != nil {
		return nil, err
	}
	return parseLog(string(out)), nil
}

func parseLog(s string) []gitread.Commit {
	var out []gitread.Commit
	for _, rec := range strings.Split(s, "\x1e") {
		rec = strings.Trim(rec, "\n")
		if rec == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) < 6 {
			continue
		}
		c := gitread.Commit{
			Hash: f[0], ShortHash: f[1], AuthorName: f[2], AuthorEmail: f[3],
			Subject: f[5],
		}
		if t, err := time.Parse(time.RFC3339, f[4]); err == nil {
			c.When = t
		}
		if len(f) > 6 {
			c.Message = strings.TrimSpace(f[5] + "\n\n" + strings.TrimSpace(f[6]))
		}
		out = append(out, c)
	}
	return out
}

// IncomingDiffStat returns `git diff --stat HEAD...upstream` (three-dot:
// changes since the merge base).
func IncomingDiffStat(path string, git *gitcli.Runner) (string, error) {
	st, err := Compare(path, git)
	if err != nil {
		return "", err
	}
	if !st.Fetched {
		return "", fmt.Errorf("never fetched: %w", NoUpstreamError{})
	}
	out, err := git.Output("diff", "--stat", "HEAD..."+st.UpstreamRef)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// UpdateSyncBranch force-updates the dedicated sync branch to the upstream
// tip using a fetch refspec — nothing is checked out, the working tree and
// the user's branches are untouched. Git refuses to update the currently
// checked-out branch, which keeps this safe by construction.
func UpdateSyncBranch(ctx context.Context, path string, git *gitcli.Runner) (string, error) {
	remote, _, err := findUpstream(path)
	if err != nil {
		return "", err
	}
	st, err := Compare(path, git)
	if err != nil {
		return "", err
	}
	base := defaultBase(st.LocalBranch)
	// Resolve the upstream default branch name.
	ref := upstreamTrackingRef(git, remote)
	upstreamBranch := base
	if ref != "" {
		if i := strings.Index(ref, "/"); i >= 0 && strings.HasPrefix(ref, remote+"/") {
			upstreamBranch = ref[len(remote)+1:]
		}
	}
	syncBranch := SyncBranchPrefix + upstreamBranch
	refspec := fmt.Sprintf("+refs/heads/%s:refs/heads/%s", upstreamBranch, syncBranch)
	if err := git.RunContext(ctx, "fetch", remote, refspec); err != nil {
		return "", fmt.Errorf("update sync branch: %w", err)
	}
	return syncBranch, nil
}

// CanMergeSync reports whether merging the sync branch into the current
// branch is possible right now (clean tree, sync branch exists).
func CanMergeSync(path string, git *gitcli.Runner) (bool, string, error) {
	st, err := Compare(path, git)
	if err != nil {
		return false, "", err
	}
	switch {
	case !st.SyncExists:
		return false, "sync branch not created yet (run Fetch upstream first)", nil
	case st.LocalEdits:
		return false, st.BlockReason, nil
	}
	return true, "", nil
}

// MergeSync merges the sync branch into the current branch — an explicit
// user action. On conflict it returns a *ConflictError listing the files
// and leaves the repository in the standard conflicted merge state for the
// conflict resolver UI.
func MergeSync(path string, git *gitcli.Runner) error {
	ok, reason, err := CanMergeSync(path, git)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cannot merge sync branch: %s", reason)
	}
	gr, err := gitread.Open(path)
	if err != nil {
		return err
	}
	branch, _, err := gr.Head()
	if err != nil {
		return err
	}
	syncBranch := SyncBranchPrefix + defaultBase(branch)
	// Merge without committing on conflict; --no-edit keeps it non-interactive.
	if err := git.Run("merge", "--no-edit", syncBranch); err != nil {
		files, _ := conflictFiles(git)
		return &ConflictError{Files: files, Msg: err.Error()}
	}
	return nil
}

// AbortMerge aborts a conflicted merge (safe: only during a merge).
func AbortMerge(git *gitcli.Runner) error {
	return git.Run("merge", "--abort")
}

// conflictFiles lists paths with unmerged entries.
func conflictFiles(git *gitcli.Runner) ([]string, error) {
	out, err := git.Output("diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, l := range gitcli.Line(out) {
		files = append(files, l)
	}
	return files, nil
}
