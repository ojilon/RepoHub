// Package stats computes repository statistics for the dashboard and repo
// views: languages by extension (linguist-like map), size on disk, branch
// recency, uncommitted state and ahead/behind vs upstream. Results are
// cached in SQLite (repo_stats) because the owner's machine is slow —
// scans are lazy and never block the UI thread.
package stats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/gitread"
	"github.com/ojilon/RepoHub/internal/store"
)

// Language is one row of the language breakdown.
type Language struct {
	Name    string  `json:"name"`
	Bytes   int64   `json:"bytes"`
	Files   int     `json:"files"`
	Percent float64 `json:"percent"`
}

// AheadBehind is the upstream comparison of the current branch.
type AheadBehind struct {
	Upstream  string    `json:"upstream"` // e.g. origin/main
	Ahead     int       `json:"ahead"`
	Behind    int       `json:"behind"`
	CheckedAt time.Time `json:"checkedAt"`
}

// Snapshot is the full stats record for one repository.
type Snapshot struct {
	RepoID         int64            `json:"repoId"`
	ComputedAt     time.Time        `json:"computedAt"`
	Languages      []Language       `json:"languages"`
	SizeBytes      int64            `json:"sizeBytes"`   // worktree, excluding .git
	GitDirBytes    int64            `json:"gitDirBytes"` // .git footprint
	BranchCount    int              `json:"branchCount"`
	RecentBranches []gitread.Branch `json:"recentBranches"` // top 5 by recency
	HeadBranch     string           `json:"headBranch"`
	LastCommit     time.Time        `json:"lastCommit"`
	DirtyFiles     int              `json:"dirtyFiles"` // modified + deleted etc.
	StagedFiles    int              `json:"stagedFiles"`
	Untracked      int              `json:"untracked"`
	Clean          bool             `json:"clean"`
	AheadBehind    *AheadBehind     `json:"aheadBehind"` // nil: no upstream / offline
	CommitCount    int              `json:"commitCount"` // capped count (<=10000)
}

// languageByExt maps file extensions to linguist-like language names.
var languageByExt = map[string]string{
	".go": "Go", ".ts": "TypeScript", ".tsx": "TypeScript", ".mts": "TypeScript",
	".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".py": "Python", ".pyi": "Python",
	".rb": "Ruby", ".rs": "Rust",
	".java": "Java", ".kt": "Kotlin", ".kts": "Kotlin", ".scala": "Scala",
	".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".cxx": "C++",
	".hpp": "C++", ".hh": "C++", ".hxx": "C++", ".ixx": "C++",
	".cs": "C#", ".fs": "F#", ".vb": "Visual Basic",
	".m": "Objective-C", ".mm": "Objective-C++", ".swift": "Swift",
	".php": "PHP", ".pl": "Perl", ".pm": "Perl", ".raku": "Raku",
	".lua": "Lua", ".sh": "Shell", ".bash": "Shell", ".zsh": "Shell", ".fish": "Shell",
	".ps1": "PowerShell", ".psm1": "PowerShell", ".bat": "Batch", ".cmd": "Batch",
	".html": "HTML", ".htm": "HTML", ".css": "CSS", ".scss": "SCSS", ".sass": "Sass",
	".less": "Less", ".vue": "Vue", ".svelte": "Svelte",
	".json": "JSON", ".jsonc": "JSON", ".yml": "YAML", ".yaml": "YAML",
	".toml": "TOML", ".xml": "XML", ".md": "Markdown", ".markdown": "Markdown",
	".rst": "reStructuredText", ".txt": "Text", ".adoc": "AsciiDoc",
	".sql": "SQL", ".ex": "Elixir", ".exs": "Elixir", ".heex": "Elixir",
	".hs": "Haskell", ".lhs": "Haskell", ".clj": "Clojure", ".cljs": "Clojure",
	".erl": "Erlang", ".hrl": "Erlang", ".elm": "Elm",
	".dart": "Dart", ".zig": "Zig", ".nim": "Nim", ".jl": "Julia",
	".r": "R", ".rlang": "R", ".m4": "M4",
	".proto": "Protocol Buffers", ".graphql": "GraphQL", ".gql": "GraphQL",
	".tf": "HCL", ".tfvars": "HCL", ".hcl": "HCL",
	".groovy": "Groovy", ".gradle": "Groovy", ".cmake": "CMake",
	".dockerfile": "Dockerfile", ".ipynb": "Jupyter Notebook",
	".patch": "Diff", ".diff": "Diff", ".ini": "INI", ".cfg": "INI",
	".properties": "Java Properties", ".env": "Dotenv",
	".odin": "Odin", ".cr": "Crystal",
	".tex": "TeX", ".bib": "TeX", ".csv": "CSV", ".tsv": "TSV",
	".ktm": "Kotlin",
}

// specialFileNames maps extension-less files to languages.
var specialFileNames = map[string]string{
	"Dockerfile": "Dockerfile", "Makefile": "Makefile", "makefile": "Makefile",
	"CMakeLists.txt": "CMake", "Gemfile": "Ruby", "Rakefile": "Ruby",
	"Vagrantfile": "Ruby", "BUILD": "Starlark", "BUILD.bazel": "Starlark",
	"WORKSPACE": "Starlark", ".gitignore": "Ignore List", ".gitattributes": "Ignore List",
}

// computeLanguages classifies files under root (skipping .git and other
// metadata directories).
func computeLanguages(root string) (langs []Language, total int64) {
	byLang := map[string]*Language{}
	add := func(name string, size int64) {
		l := byLang[name]
		if l == nil {
			l = &Language{Name: name}
			byLang[name] = l
		}
		l.Bytes += size
		l.Files++
		total += size
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entry: skip
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" || name == ".venv" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if lang, ok := specialFileNames[name]; ok {
			add(lang, info.Size())
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if lang, ok := languageByExt[ext]; ok {
			add(lang, info.Size())
		}
		return nil
	})
	out := sortedLanguages(byLang, total)
	return out, total
}

// sortedLanguages converts the map to a slice sorted by bytes desc and
// computes percentages.
func sortedLanguages(m map[string]*Language, total int64) []Language {
	out := make([]Language, 0, len(m))
	for _, l := range m {
		if total > 0 {
			l.Percent = float64(l.Bytes) / float64(total) * 100
		}
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bytes == out[j].Bytes {
			return out[i].Name < out[j].Name
		}
		return out[i].Bytes > out[j].Bytes
	})
	return out
}

// dirSize sums file sizes under dir (including .git when present).
func dirSize(dir string) (total int64) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// Compute builds a fresh snapshot for the repository at path. gitRunner is
// used only for the ahead/behind comparison (a read-only rev-list).
func Compute(repoID int64, path string, gitRunner *gitcli.Runner) (*Snapshot, error) {
	gr, err := gitread.Open(path)
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{RepoID: repoID, ComputedAt: time.Now().UTC()}

	// Languages + worktree size (one walk, excluding .git for languages).
	snap.Languages, snap.SizeBytes = computeLanguages(path)
	snap.GitDirBytes = dirSize(filepath.Join(path, ".git")) // 0 when .git is a file

	// Branches by recency.
	branches, err := gr.Branches()
	if err == nil {
		snap.BranchCount = len(branches)
		n := len(branches)
		if n > 5 {
			n = 5
		}
		snap.RecentBranches = branches[:n]
	}

	// Working tree state.
	if st, err := gr.Status(); err == nil {
		snap.Clean = st.Clean
		snap.DirtyFiles = st.Modified
		snap.StagedFiles = st.Staged
		snap.Untracked = st.Untracked
		snap.HeadBranch = st.Branch
	}

	// Head commit.
	if name, hash, err := gr.Head(); err == nil {
		if snap.HeadBranch == "" {
			snap.HeadBranch = name
		}
		if c, err := gr.Commit(hash); err == nil {
			snap.LastCommit = c.When
		}
	}

	// Commit count (capped; full counts are pointless past 10k for a UI).
	if log, err := gr.Log(10000); err == nil {
		snap.CommitCount = len(log)
	}

	// Ahead/behind vs upstream — a read-only git command, works offline
	// against the last fetched remote-tracking refs.
	if gitRunner != nil {
		if ab, err := aheadBehind(gitRunner); err == nil {
			snap.AheadBehind = ab
		}
	}
	return snap, nil
}

// aheadBehind runs the two read-only git queries for the current branch.
func aheadBehind(r *gitcli.Runner) (*AheadBehind, error) {
	out, err := r.Output("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return nil, err // no upstream configured
	}
	upstream := strings.TrimSpace(string(out))
	if upstream == "" {
		return nil, errors.New("no upstream")
	}
	out, err = r.Output("rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return nil, errors.New("unexpected rev-list output")
	}
	ahead, _ := strconv.Atoi(fields[0])
	behind, _ := strconv.Atoi(fields[1])
	return &AheadBehind{
		Upstream: upstream, Ahead: ahead, Behind: behind,
		CheckedAt: time.Now().UTC(),
	}, nil
}

// LoadCached returns the cached snapshot when younger than maxAge.
func LoadCached(db *store.DB, repoID int64, maxAge time.Duration) (*Snapshot, error) {
	var (
		data string
		at   string
	)
	err := db.SQL().QueryRow(`SELECT data, computed_at FROM repo_stats WHERE repo_id = ?`, repoID).
		Scan(&data, &at)
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(data), &snap); err != nil {
		return nil, err
	}
	if time.Since(snap.ComputedAt) > maxAge {
		return &snap, ErrStale
	}
	return &snap, nil
}

// ErrStale marks a cache hit past its TTL (caller decides to recompute).
var ErrStale = errors.New("cached stats are stale")

// Save stores a snapshot in the cache.
func Save(db *store.DB, snap *Snapshot) error {
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = db.SQL().Exec(
		`INSERT INTO repo_stats(repo_id, computed_at, data) VALUES(?, ?, ?)
		 ON CONFLICT(repo_id) DO UPDATE SET computed_at = excluded.computed_at, data = excluded.data`,
		snap.RepoID, snap.ComputedAt.Format(time.RFC3339), string(data))
	return err
}

// Invalidate drops the cached snapshot for a repo.
func Invalidate(db *store.DB, repoID int64) error {
	_, err := db.SQL().Exec(`DELETE FROM repo_stats WHERE repo_id = ?`, repoID)
	return err
}

// DiskUsage returns the total bytes of all registered repositories
// (worktree + .git), computed from the given paths without caching — the
// dashboard calls this lazily.
func DiskUsage(paths []string) (total int64) {
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			total += dirSize(p)
		}
	}
	return total
}
