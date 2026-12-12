// Package prs stores LOCAL pull requests in SQLite: base and compare
// branch, title, markdown notes, comments and status. Nothing here ever
// talks to GitHub — a RepoHub PR is an app-local review object. Merging is
// a plain local `git merge` through internal/gitcli (see the design spec:
// "Local pull requests" interaction rules).
package prs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/gitread"
	"github.com/ojilon/RepoHub/internal/store"
)

// PR status values.
const (
	StatusOpen   = "open"
	StatusClosed = "closed"
	StatusMerged = "merged"
)

// Mergeability states for the badge.
const (
	MergeClean    = "clean"    // merge would succeed
	MergeConflict = "conflict" // merge would conflict
	MergeUnknown  = "unknown"  // cannot preview (old git, missing branches)
)

// Errors.
var (
	ErrNotFound   = errors.New("pull request not found")
	ErrInvalid    = errors.New("invalid pull request")
	ErrDirtyTree  = errors.New("working tree has uncommitted changes; commit or stash before merging")
	ErrSameBranch = errors.New("base and compare branches must differ")
)

// Comment is a local PR comment.
type Comment struct {
	ID        int64     `json:"id"`
	PRID      int64     `json:"prId"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

// PR is one local pull request.
type PR struct {
	ID          int64     `json:"id"`
	RepoID      int64     `json:"repoId"`
	Base        string    `json:"base"`
	Compare     string    `json:"compare"`
	Title       string    `json:"title"`
	Notes       string    `json:"notes"` // markdown
	Status      string    `json:"status"`
	MergeCommit string    `json:"mergeCommit"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Comments    []Comment `json:"comments"`
	// Mergeability is filled on demand (needs the repo path).
	Mergeability string   `json:"mergeability,omitempty"`
	Conflicts    []string `json:"conflicts,omitempty"`
}

// ConflictError reports a merge that stopped with conflicts; the repo is
// left in the standard conflicted state for the conflict-resolver UI and
// the PR stays open.
type ConflictError struct {
	Files []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("merge conflicts in: %s", strings.Join(e.Files, ", "))
}

// Store reads/writes the prs tables.
type Store struct {
	db *store.DB
}

// New wraps a database handle.
func New(db *store.DB) *Store { return &Store{db: db} }

// Create validates branches against the repository and inserts the PR.
func (s *Store) Create(repoPath string, repoID int64, base, compare, title, notes string) (*PR, error) {
	base, compare = strings.TrimSpace(base), strings.TrimSpace(compare)
	if base == "" || compare == "" {
		return nil, fmt.Errorf("%w: base and compare are required", ErrInvalid)
	}
	if base == compare {
		return nil, ErrSameBranch
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrInvalid)
	}
	gr, err := gitread.Open(repoPath)
	if err != nil {
		return nil, err
	}
	branches, err := gr.Branches()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, b := range branches {
		known[b.Name] = true
	}
	if !known[base] {
		return nil, fmt.Errorf("%w: base branch %q does not exist", ErrInvalid, base)
	}
	if !known[compare] {
		return nil, fmt.Errorf("%w: compare branch %q does not exist", ErrInvalid, compare)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.SQL().Exec(
		`INSERT INTO prs(repo_id, base, compare, title, notes, status, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		repoID, base, compare, title, notes, StatusOpen, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.Get(id)
}

// List returns PRs for a repo (newest first). filter: "", "open",
// "closed", "merged".
func (s *Store) List(repoID int64, filter string) ([]PR, error) {
	query := `SELECT id, repo_id, base, compare, title, notes, status, merge_commit, created_at, updated_at
	          FROM prs WHERE repo_id = ?`
	args := []any{repoID}
	if filter != "" && filter != "all" {
		query += ` AND status = ?`
		args = append(args, filter)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := s.db.SQL().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PR
	for rows.Next() {
		pr, err := scanPR(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *pr)
	}
	return out, rows.Err()
}

// Get returns one PR with its comments.
func (s *Store) Get(id int64) (*PR, error) {
	row := s.db.SQL().QueryRow(
		`SELECT id, repo_id, base, compare, title, notes, status, merge_commit, created_at, updated_at
		 FROM prs WHERE id = ?`, id)
	pr, err := scanPR(row)
	if err != nil {
		return nil, err
	}
	comments, err := s.comments(id)
	if err != nil {
		return nil, err
	}
	pr.Comments = comments
	return pr, nil
}

// Update edits title/notes/status (status: open|closed; merged only via
// Merge).
func (s *Store) Update(id int64, title, notes, status string) (*PR, error) {
	pr, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if title != "" {
		pr.Title = title
	}
	if notes != "" {
		pr.Notes = notes
	}
	if status != "" {
		if status != StatusOpen && status != StatusClosed {
			return nil, fmt.Errorf("%w: status must be open or closed (merge via Merge)", ErrInvalid)
		}
		pr.Status = status
	}
	_, err = s.db.SQL().Exec(
		`UPDATE prs SET title = ?, notes = ?, status = ?, updated_at = ? WHERE id = ?`,
		pr.Title, pr.Notes, pr.Status, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return nil, err
	}
	return s.Get(id)
}

// AddComment appends a local comment.
func (s *Store) AddComment(prID int64, body string) (*Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, fmt.Errorf("%w: comment body required", ErrInvalid)
	}
	if _, err := s.Get(prID); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.SQL().Exec(
		`INSERT INTO pr_comments(pr_id, body, author, created_at) VALUES(?, ?, 'local', ?)`,
		prID, body, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	c := &Comment{ID: id, PRID: prID, Body: body, Author: "local"}
	if t, e := time.Parse(time.RFC3339, now); e == nil {
		c.CreatedAt = t
	}
	return c, nil
}

// DeleteComment removes a local comment.
func (s *Store) DeleteComment(id int64) error {
	res, err := s.db.SQL().Exec(`DELETE FROM pr_comments WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) comments(prID int64) ([]Comment, error) {
	rows, err := s.db.SQL().Query(
		`SELECT id, pr_id, body, author, created_at FROM pr_comments WHERE pr_id = ? ORDER BY created_at, id`, prID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		var c Comment
		var created string
		if err := rows.Scan(&c.ID, &c.PRID, &c.Body, &c.Author, &created); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, c)
	}
	return out, rows.Err()
}

// --- git-backed operations ---

// Commits lists commits on compare but not base (PR commit list).
func Commits(path string, git *gitcli.Runner, pr *PR) ([]gitread.Commit, error) {
	out, err := git.Output("log", "--format=%H", pr.Base+".."+pr.Compare)
	if err != nil {
		return nil, err
	}
	gr, err := gitread.Open(path)
	if err != nil {
		return nil, err
	}
	var out2 []gitread.Commit
	for _, h := range gitcli.Line(out) {
		commit, err := gr.Commit(h)
		if err != nil {
			return nil, err
		}
		out2 = append(out2, *commit)
	}
	return out2, nil
}

// Diff returns the unified diff (three-dot: changes since merge base).
func Diff(git *gitcli.Runner, pr *PR) (string, error) {
	out, err := git.Output("diff", pr.Base+"..."+pr.Compare)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// DiffStat returns `git diff --stat` for the PR.
func DiffStat(git *gitcli.Runner, pr *PR) (string, error) {
	out, err := git.Output("diff", "--stat", pr.Base+"..."+pr.Compare)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

var stageLineRe = regexp.MustCompile(`^\d{6} [0-9a-f]+ [123]\t(.+)$`)

// Mergeability previews whether merging compare into base would succeed,
// without touching the worktree (git merge-tree, git >= 2.38). Older gits
// yield MergeUnknown.
func Mergeability(git *gitcli.Runner, pr *PR) (state string, conflicts []string, err error) {
	if pr.Status == StatusMerged {
		return MergeClean, nil, nil
	}
	ctx := context.Background()
	out, stderr, runErr := git.OutputAllowFail(ctx, "merge-tree", "--write-tree", pr.Base, pr.Compare)
	if runErr == nil {
		return MergeClean, nil, nil
	}
	if exitErr, ok := runErr.(interface{ ExitCode() int }); ok {
		code := exitErr.ExitCode()
		if code == 1 {
			// Conflicted: stdout carries tree OID + stage entries.
			seen := map[string]bool{}
			for _, line := range strings.Split(string(out), "\n") {
				if m := stageLineRe.FindStringSubmatch(line); m != nil && !seen[m[1]] {
					seen[m[1]] = true
					conflicts = append(conflicts, m[1])
				}
			}
			return MergeConflict, conflicts, nil
		}
		// code 2+ (or usage errors: exit 129) => cannot preview
		_ = stderr
		return MergeUnknown, nil, nil
	}
	return MergeUnknown, nil, fmt.Errorf("merge-tree: %w", runErr)
}

// Merge merges compare into base as an EXPLICIT user action:
//  1. refuses when the working tree is dirty,
//  2. checks out base,
//  3. git merge --no-edit compare.
//
// On conflict it returns *ConflictError and leaves the repository in the
// conflicted state (the PR stays open) for the conflict-resolver UI.
// On success the PR row is marked merged.
func (s *Store) Merge(path string, git *gitcli.Runner, prID int64) (*PR, error) {
	pr, err := s.Get(prID)
	if err != nil {
		return nil, err
	}
	if pr.Status == StatusMerged {
		return pr, fmt.Errorf("%w: already merged", ErrInvalid)
	}
	gr, err := gitread.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := gr.Status()
	if err != nil {
		return nil, err
	}
	if !st.Clean {
		return nil, ErrDirtyTree
	}
	// Explicit checkout of the base branch (user asked for this merge).
	if err := git.Run("checkout", pr.Base); err != nil {
		return nil, fmt.Errorf("checkout %s: %w", pr.Base, err)
	}
	if err := git.Run("merge", "--no-edit", pr.Compare); err != nil {
		files, _ := conflictFiles(git)
		// Put the user back? No: leave the conflicted state in place —
		// the conflict resolver works on it. Report the files.
		return pr, &ConflictError{Files: files}
	}
	// Record merge commit.
	hash, err := git.Output("rev-parse", "HEAD")
	if err != nil {
		return pr, fmt.Errorf("merged but could not read HEAD: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.SQL().Exec(
		`UPDATE prs SET status = ?, merge_commit = ?, updated_at = ? WHERE id = ?`,
		StatusMerged, strings.TrimSpace(string(hash)), now, prID)
	if err != nil {
		return nil, err
	}
	return s.Get(prID)
}

func conflictFiles(git *gitcli.Runner) ([]string, error) {
	out, err := git.Output("diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	return gitcli.Line(out), nil
}

func scanPR(row interface{ Scan(dest ...any) error }) (*PR, error) {
	var (
		pr      PR
		created string
		updated string
	)
	err := row.Scan(&pr.ID, &pr.RepoID, &pr.Base, &pr.Compare, &pr.Title, &pr.Notes,
		&pr.Status, &pr.MergeCommit, &created, &updated)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	pr.CreatedAt, _ = time.Parse(time.RFC3339, created)
	pr.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return &pr, nil
}
