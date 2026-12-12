package repos

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/gitread"
	"github.com/ojilon/RepoHub/internal/store"
)

// Kind classifies a repository (user-changeable, with detection hints).
type Kind string

const (
	KindPersonal  Kind = "personal"
	KindFork      Kind = "fork"
	KindReference Kind = "reference"

	DefaultScanDepth = 8
)

// Repo is one registry row.
type Repo struct {
	ID         int64     `json:"id"`
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	Kind       Kind      `json:"kind"`
	Tags       []string  `json:"tags"`
	Upstream   string    `json:"upstream"`  // upstream remote URL (forks)
	RemoteURL  string    `json:"remoteUrl"` // origin URL ("" = local only)
	AddedAt    time.Time `json:"addedAt"`
	LastScanAt time.Time `json:"lastScanAt"`
	Archived   bool      `json:"archived"`
}

// Errors returned by the registry.
var (
	ErrNotFound       = errors.New("repository not found in registry")
	ErrNotARepository = errors.New("path is not a git repository")
	ErrDuplicate      = errors.New("repository already registered")
)

// Registry reads/writes the repos table.
type Registry struct {
	db *store.DB
}

// New wraps a database handle.
func New(db *store.DB) *Registry { return &Registry{db: db} }

// Add registers an existing local repository path (validated as a git work
// tree). Duplicate paths return ErrDuplicate. The repository kind is
// detected: upstream remote => fork, no remote => personal.
func (r *Registry) Add(path string) (*Repo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", abs, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}
	return r.add(abs, "")
}

func (r *Registry) add(abs, scanRoot string) (*Repo, error) {
	gr, err := gitread.Open(abs)
	if err != nil {
		if errors.Is(err, gitread.ErrNotARepository) {
			return nil, ErrNotARepository
		}
		return nil, err
	}
	if r.exists(abs) {
		return nil, ErrDuplicate
	}

	repo := &Repo{
		Path:    abs,
		Name:    filepath.Base(abs),
		Kind:    KindPersonal,
		Tags:    []string{},
		AddedAt: time.Now().UTC(),
	}
	if remotes, err := gr.Remotes(); err == nil {
		for _, rm := range remotes {
			url := ""
			if len(rm.URLs) > 0 {
				url = rm.URLs[0]
			}
			switch rm.Name {
			case "origin":
				repo.RemoteURL = url
			case "upstream":
				repo.Upstream = url
			}
		}
	}
	if repo.Upstream != "" {
		repo.Kind = KindFork
	}
	if scanRoot != "" {
		applyScanHints(repo, scanRoot)
	}
	res, err := r.db.SQL().Exec(
		`INSERT INTO repos(path, name, kind, tags, upstream, remote_url, added_at, last_scan_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		repo.Path, repo.Name, string(repo.Kind), strings.Join(repo.Tags, ","), repo.Upstream, repo.RemoteURL,
		repo.AddedAt.Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	repo.ID, _ = res.LastInsertId()
	return repo, nil
}

func (r *Registry) exists(path string) bool {
	var n int
	// Windows paths are case-insensitive; compare folded there.
	q := `SELECT COUNT(*) FROM repos WHERE path = ?`
	if isWindows() {
		q = `SELECT COUNT(*) FROM repos WHERE LOWER(path) = LOWER(?)`
	}
	_ = r.db.SQL().QueryRow(q, path).Scan(&n)
	return n > 0
}

// Get one registry row by id.
func (r *Registry) Get(id int64) (*Repo, error) {
	row := r.db.SQL().QueryRow(
		`SELECT id, path, name, kind, tags, upstream, remote_url, added_at, last_scan_at, archived
		 FROM repos WHERE id = ?`, id)
	return scanRepo(row)
}

// GetByPath returns the registry row for a path ("" if unregistered).
func (r *Registry) GetByPath(path string) (*Repo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	row := r.db.SQL().QueryRow(
		`SELECT id, path, name, kind, tags, upstream, remote_url, added_at, last_scan_at, archived
		 FROM repos WHERE path = ? OR LOWER(path) = LOWER(?)`, abs, abs)
	return scanRepo(row)
}

// List returns all repositories, archived last, by name.
func (r *Registry) List() ([]Repo, error) {
	rows, err := r.db.SQL().Query(
		`SELECT id, path, name, kind, tags, upstream, remote_url, added_at, last_scan_at, archived
		 FROM repos ORDER BY archived, kind, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Repo
	for rows.Next() {
		repo, err := scanRepo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *repo)
	}
	return out, rows.Err()
}

// Remove unregisters a repository. It never deletes files on disk.
func (r *Registry) Remove(id int64) error {
	res, err := r.db.SQL().Exec(`DELETE FROM repos WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, _ = r.db.SQL().Exec(`DELETE FROM repo_stats WHERE repo_id = ?`, id)
	return nil
}

// Move updates a registry row after the directory has been moved on disk.
// It verifies the destination is a git repository first; on failure the
// original row is left untouched.
func (r *Registry) Move(id int64, newPath string) (*Repo, error) {
	if _, err := r.Get(id); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(newPath)
	if err != nil {
		return nil, err
	}
	if _, err := gitread.Open(abs); err != nil {
		return nil, fmt.Errorf("destination is not a git repository: %w", err)
	}
	_, err = r.db.SQL().Exec(`UPDATE repos SET path = ?, name = ? WHERE id = ?`,
		abs, filepath.Base(abs), id)
	if err != nil {
		return nil, err
	}
	// Stats were computed for the old location: drop them.
	_, _ = r.db.SQL().Exec(`DELETE FROM repo_stats WHERE repo_id = ?`, id)
	return r.Get(id)
}

// SetKind changes the user-assigned repository kind.
func (r *Registry) SetKind(id int64, kind Kind) error {
	switch kind {
	case KindPersonal, KindFork, KindReference:
	default:
		return fmt.Errorf("unknown kind %q", kind)
	}
	res, err := r.db.SQL().Exec(`UPDATE repos SET kind = ? WHERE id = ?`, string(kind), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetTags replaces the tag list.
func (r *Registry) SetTags(id int64, tags []string) error {
	if tags == nil {
		tags = []string{}
	}
	res, err := r.db.SQL().Exec(`UPDATE repos SET tags = ? WHERE id = ?`,
		strings.Join(tags, ","), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchScan updates last_scan_at (after a successful scan/stats pass).
func (r *Registry) TouchScan(id int64) error {
	_, err := r.db.SQL().Exec(`UPDATE repos SET last_scan_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// ScanResult reports what a folder scan found.
type ScanResult struct {
	Added   []Repo `json:"added"`
	Skipped int    `json:"skipped"` // already registered
}

// ScanFolders walks the given folders (depth-limited, no symlink
// following) and registers every git repository it finds. Existing
// repositories are skipped.
func (r *Registry) ScanFolders(folders []string, maxDepth int) (*ScanResult, error) {
	if maxDepth <= 0 {
		maxDepth = DefaultScanDepth
	}
	res := &ScanResult{Added: []Repo{}}
	var firstErr error
	for _, folder := range folders {
		abs, err := filepath.Abs(folder)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			continue
		}
		if err := r.scanDir(abs, abs, 0, maxDepth, res); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	sort.Slice(res.Added, func(i, j int) bool {
		if res.Added[i].Kind != res.Added[j].Kind {
			return res.Added[i].Kind < res.Added[j].Kind
		}
		return strings.ToLower(res.Added[i].Name) < strings.ToLower(res.Added[j].Name)
	})
	return res, firstErr
}

// ScanRoot scans one parent folder using the default depth.
func (r *Registry) ScanRoot(root string) (*ScanResult, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("scan root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat scan root %s: %w", abs, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scan root %s is not a directory", abs)
	}
	return r.ScanFolders([]string{abs}, DefaultScanDepth)
}

func applyScanHints(repo *Repo, root string) {
	rel, err := filepath.Rel(root, filepath.Dir(repo.Path))
	if err != nil || rel == "." {
		return
	}
	for _, segment := range strings.Split(rel, string(filepath.Separator)) {
		switch strings.ToLower(segment) {
		case "ref", "reference", "references":
			repo.Kind = KindReference
			repo.Tags = appendScanTag(repo.Tags, "reference")
		case "fork", "forks":
			repo.Kind = KindFork
			repo.Tags = appendScanTag(repo.Tags, "fork")
		case "vendor", "vendors":
			if repo.Kind != KindFork {
				repo.Kind = KindReference
			}
			repo.Tags = appendScanTag(repo.Tags, "vendor")
		}
	}
}

func appendScanTag(tags []string, tag string) []string {
	for _, existing := range tags {
		if existing == tag {
			return tags
		}
	}
	return append(tags, tag)
}

func (r *Registry) scanDir(root, dir string, depth, maxDepth int, res *ScanResult) error {
	if depth > maxDepth {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // unreadable dir: skip, don't fail the scan
	}
	isRepo := false
	for _, e := range entries {
		if e.Name() == ".git" {
			isRepo = true
			break
		}
	}
	if isRepo {
		if r.exists(dir) {
			res.Skipped++
		} else if repo, err := r.add(dir, root); err == nil {
			res.Added = append(res.Added, *repo)
		}
		// A broken or duplicate repo must not abort the whole scan.
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		// Never descend into VCS internals or heavy dependency dirs; do not
		// follow symlinks (os.ReadDir + IsDir already excludes them).
		if name == ".git" || name == "node_modules" {
			continue
		}
		if strings.HasPrefix(name, ".") && name != "." {
			// skip other dot-directories (.cache, .venv, ...)
			continue
		}
		child := filepath.Join(dir, name)
		if err := r.scanDir(root, child, depth+1, maxDepth, res); err != nil {
			return err
		}
	}
	return nil
}

// Count returns the number of registered repositories.
func (r *Registry) Count() (int, error) {
	var n int
	err := r.db.SQL().QueryRow(`SELECT COUNT(*) FROM repos`).Scan(&n)
	return n, err
}

type rowScanner interface{ Scan(dest ...any) error }

func scanRepo(row rowScanner) (*Repo, error) {
	var (
		repo     Repo
		kind     string
		tags     string
		added    string
		lastScan sql.NullString
		archived int
	)
	err := row.Scan(&repo.ID, &repo.Path, &repo.Name, &kind, &tags,
		&repo.Upstream, &repo.RemoteURL, &added, &lastScan, &archived)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	repo.Kind = Kind(kind)
	if tags != "" {
		repo.Tags = strings.Split(tags, ",")
	} else {
		repo.Tags = []string{}
	}
	repo.AddedAt, _ = time.Parse(time.RFC3339, added)
	if lastScan.Valid {
		repo.LastScanAt, _ = time.Parse(time.RFC3339, lastScan.String)
	}
	repo.Archived = archived != 0
	return &repo, nil
}

func isWindows() bool { return filepath.Separator == '\\' }
