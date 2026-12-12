// Package gitread performs READ-only repository operations using go-git
// (no shelling out): log, branches, tree, status, blobs and refs. Writes and
// network operations (merge, rebase, fetch, pull, push, clone, diff) go
// through internal/gitcli instead — see docs/decisions/git-engine.md.
package gitread

import (
	"container/heap"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// ErrNotARepository is returned when the path is not inside a git work tree.
var ErrNotARepository = errors.New("not a git repository")

// Repo is a read-only handle on a repository work tree.
type Repo struct {
	path string
	g    *git.Repository
}

// Open opens the repository containing path (walks up to find .git).
func Open(path string) (*Repo, error) {
	g, err := git.PlainOpenWithOptions(path, &git.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		if errors.Is(err, git.ErrRepositoryNotExists) {
			return nil, ErrNotARepository
		}
		return nil, fmt.Errorf("open repository: %w", err)
	}
	return &Repo{path: path, g: g}, nil
}

// Path returns the directory Open was called with.
func (r *Repo) Path() string { return r.path }

// Git exposes the underlying go-git repository for advanced callers.
func (r *Repo) Git() *git.Repository { return r.g }

// Commit is a UI-friendly commit record.
type Commit struct {
	Hash        string    `json:"hash"`
	ShortHash   string    `json:"shortHash"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	When        time.Time `json:"when"`
	Subject     string    `json:"subject"`
	Message     string    `json:"message"`
	Parents     []string  `json:"parents"`
}

func convertCommit(c *object.Commit) Commit {
	subject := c.Message
	if i := strings.IndexByte(subject, '\n'); i >= 0 {
		subject = subject[:i]
	}
	parents := make([]string, 0, len(c.ParentHashes))
	for _, p := range c.ParentHashes {
		parents = append(parents, p.String())
	}
	return Commit{
		Hash:        c.Hash.String(),
		ShortHash:   c.Hash.String()[:7],
		AuthorName:  c.Author.Name,
		AuthorEmail: c.Author.Email,
		When:        c.Author.When,
		Subject:     strings.TrimSpace(subject),
		Message:     strings.TrimRight(c.Message, "\n"),
		Parents:     parents,
	}
}

// Head describes the current HEAD: branch name (empty when detached) and hash.
func (r *Repo) Head() (name, hash string, err error) {
	ref, err := r.g.Head()
	if err != nil {
		return "", "", fmt.Errorf("read HEAD: %w", err)
	}
	hash = ref.Hash().String()
	if ref.Name().IsBranch() {
		name = ref.Name().Short()
	}
	return name, hash, nil
}

// Log returns up to limit commits reachable from HEAD, newest first.
func (r *Repo) Log(limit int) ([]Commit, error) {
	return r.LogFrom("", limit)
}

// LogFrom returns up to limit commits from a revision ("" = HEAD), newest
// first by committer date. The walk is shallow-clone aware: commits listed
// in .git/shallow are treated as roots (their parents do not exist locally),
// which go-git's built-in iterator does not handle — it fails with
// "object not found" at the boundary.
func (r *Repo) LogFrom(rev string, limit int) ([]Commit, error) {
	start := plumbing.ZeroHash
	if rev == "" {
		ref, err := r.g.Head()
		if err != nil {
			return nil, fmt.Errorf("read HEAD: %w", err)
		}
		start = ref.Hash()
	} else {
		h, err := r.g.ResolveRevision(plumbing.Revision(rev))
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", rev, err)
		}
		start = *h
	}
	shallow := map[plumbing.Hash]bool{}
	if hs, err := r.g.Storer.Shallow(); err == nil {
		for _, h := range hs {
			shallow[h] = true
		}
	}

	first, err := r.g.CommitObject(start)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", start.String(), err)
	}
	h := &commitHeap{}
	heapPush(h, first)
	seen := map[plumbing.Hash]bool{}
	var out []Commit
	for h.Len() > 0 && (limit <= 0 || len(out) < limit) {
		c := heapPop(h)
		if seen[c.Hash] {
			continue
		}
		seen[c.Hash] = true
		out = append(out, convertCommit(c))
		if shallow[c.Hash] {
			continue // parents are not in this clone
		}
		for _, ph := range c.ParentHashes {
			if seen[ph] {
				continue
			}
			pc, err := r.g.CommitObject(ph)
			if err != nil {
				return out, fmt.Errorf("parent %s: %w", ph.String(), err)
			}
			heapPush(h, pc)
		}
	}
	return out, nil
}

// commitHeap orders commits newest-first by committer date.
type commitHeap struct{ items []*object.Commit }

func (h *commitHeap) Len() int { return len(h.items) }
func (h *commitHeap) Less(i, j int) bool {
	return h.items[i].Committer.When.After(h.items[j].Committer.When)
}
func (h *commitHeap) Swap(i, j int)      { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *commitHeap) Push(x interface{}) { h.items = append(h.items, x.(*object.Commit)) }
func (h *commitHeap) Pop() interface{} {
	old := h.items
	n := len(old)
	x := old[n-1]
	h.items = old[:n-1]
	return x
}

func heapPush(h *commitHeap, c *object.Commit) { heap.Push(h, c) }
func heapPop(h *commitHeap) *object.Commit     { return heap.Pop(h).(*object.Commit) }

// Commit returns a single commit by revision (hash, branch, tag, HEAD...).
func (r *Repo) Commit(rev string) (*Commit, error) {
	h, err := r.g.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", rev, err)
	}
	c, err := r.g.CommitObject(*h)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, err)
	}
	out := convertCommit(c)
	return &out, nil
}

// Branch is a local branch with its tip.
type Branch struct {
	Name    string    `json:"name"`
	Hash    string    `json:"hash"`
	IsHead  bool      `json:"isHead"`
	Updated time.Time `json:"updated"`
}

// Branches lists local branches sorted by recency (newest commit first).
func (r *Repo) Branches() ([]Branch, error) {
	iter, err := r.g.Branches()
	if err != nil {
		return nil, fmt.Errorf("branches: %w", err)
	}
	defer iter.Close()
	headHash := plumbing.ZeroHash
	if href, err := r.g.Head(); err == nil {
		headHash = href.Hash()
	}
	var out []Branch
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		b := Branch{Name: ref.Name().Short(), Hash: ref.Hash().String(), IsHead: ref.Hash() == headHash}
		if c, err := r.g.CommitObject(ref.Hash()); err == nil {
			b.Updated = c.Committer.When
		}
		out = append(out, b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Updated.Equal(out[j].Updated) {
			return out[i].Name < out[j].Name
		}
		return out[i].Updated.After(out[j].Updated)
	})
	return out, nil
}

// FileStatus is one path's staged/unstaged state. Letters follow git status
// porcelain: ' ' none, M, A, D, R, C, U, ?, !.
type FileStatus struct {
	Path     string `json:"path"`
	Index    string `json:"index"`    // staged change letter (" " if none)
	Worktree string `json:"worktree"` // unstaged change letter (" " if none)
}

// WorkingTreeStatus is the working tree summary.
type WorkingTreeStatus struct {
	Files     []FileStatus `json:"files"`
	Clean     bool         `json:"clean"`
	Branch    string       `json:"branch"`
	Staged    int          `json:"staged"`
	Modified  int          `json:"modified"`
	Untracked int          `json:"untracked"`
}

// Status reads the working tree status (go-git porcelain equivalent).
func (r *Repo) Status() (*WorkingTreeStatus, error) {
	wt, err := r.g.Worktree()
	if err != nil {
		// Bare repository: treat as clean.
		return &WorkingTreeStatus{Clean: true}, nil
	}
	st, err := wt.Status()
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	out := &WorkingTreeStatus{Clean: st.IsClean()}
	if href, err := r.g.Head(); err == nil && href.Name().IsBranch() {
		out.Branch = href.Name().Short()
	}
	paths := make([]string, 0, len(st))
	for p := range st {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		fs := st[p]
		f := FileStatus{Path: p, Index: " ", Worktree: " "}
		// go-git marks untracked files in BOTH columns; only a real index
		// change counts as staged.
		if fs.Staging != git.Unmodified && fs.Staging != git.Untracked {
			f.Index = string(fs.Staging)
			out.Staged++
		}
		switch fs.Worktree {
		case git.Unmodified:
			// nothing
		case git.Untracked:
			f.Worktree = "?"
			out.Untracked++
		default:
			f.Worktree = string(fs.Worktree)
			out.Modified++
		}
		out.Files = append(out.Files, f)
	}
	return out, nil
}

// FileNode is one entry of a directory listing.
type FileNode struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

// Tree lists the direct children of dir ("" = repository root) at rev.
func (r *Repo) Tree(rev, dir string) ([]FileNode, error) {
	h, err := r.g.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", rev, err)
	}
	c, err := r.g.CommitObject(*h)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, err)
	}
	tree, err := c.Tree()
	if err != nil {
		return nil, err
	}
	dir = strings.Trim(dir, "/")
	if dir != "" {
		sub, err := tree.Tree(dir)
		if err != nil {
			return nil, fmt.Errorf("path %q not found at %s: %w", dir, rev, err)
		}
		tree = sub
	}
	out := make([]FileNode, 0, len(tree.Entries))
	for _, e := range tree.Entries {
		node := FileNode{Name: e.Name, Path: e.Name, IsDir: !e.Mode.IsFile()}
		if dir != "" {
			node.Path = dir + "/" + e.Name
		}
		if node.IsDir == false {
			if blob, err := r.g.BlobObject(e.Hash); err == nil {
				node.Size = blob.Size
			}
		}
		out = append(out, node)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// FileContent returns the contents of a file at rev ("" path not allowed).
func (r *Repo) FileContent(rev, path string) ([]byte, error) {
	h, err := r.g.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", rev, err)
	}
	c, err := r.g.CommitObject(*h)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, err)
	}
	f, err := c.File(strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, fmt.Errorf("file %q: %w", path, err)
	}
	reader, err := f.Reader()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// Remote describes a configured remote.
type Remote struct {
	Name string   `json:"name"`
	URLs []string `json:"urls"`
}

// Remotes lists configured remotes.
func (r *Repo) Remotes() ([]Remote, error) {
	remotes, err := r.g.Remotes()
	if err != nil {
		return nil, err
	}
	out := make([]Remote, 0, len(remotes))
	for _, rm := range remotes {
		cfg := rm.Config()
		out = append(out, Remote{Name: cfg.Name, URLs: append([]string{}, cfg.URLs...)})
	}
	return out, nil
}

// IsRepository reports whether path is inside a git work tree.
func IsRepository(path string) bool {
	_, err := Open(path)
	return err == nil
}
