//go:build windows || darwin || wailslinux

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ojilon/RepoHub/internal/core"
	"github.com/ojilon/RepoHub/internal/deps"
	"github.com/ojilon/RepoHub/internal/forksync"
	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/gitread"
	"github.com/ojilon/RepoHub/internal/netstate"
	"github.com/ojilon/RepoHub/internal/prs"
	"github.com/ojilon/RepoHub/internal/repos"
	"github.com/ojilon/RepoHub/internal/server"
	"github.com/ojilon/RepoHub/internal/settings"
	"github.com/ojilon/RepoHub/internal/stats"
	"github.com/ojilon/RepoHub/internal/tasks"
)

// Hub is the single Wails service every screen calls. Methods are thin:
// they delegate to the core packages and return plain JSON-able structs.
// Binding IDs are registered explicitly in init() so the hand-written TS
// bindings stay stable; `wails3 generate bindings` can regenerate real
// ones later (see docs/wails3-notes.md).
type Hub struct {
	app    *core.App
	server *server.Server
}

func newHub() *Hub {
	app, err := core.Open()
	if err != nil {
		panic(err)
	}
	return &Hub{app: app}
}

func init() {
	application.RegisterBindingMethodID((*Hub).Dashboard, 1000)
	application.RegisterBindingMethodID((*Hub).ListRepos, 1001)
	application.RegisterBindingMethodID((*Hub).AddRepo, 1002)
	application.RegisterBindingMethodID((*Hub).RemoveRepo, 1003)
	application.RegisterBindingMethodID((*Hub).ScanFolders, 1004)
	application.RegisterBindingMethodID((*Hub).RepoDetail, 1005)
	application.RegisterBindingMethodID((*Hub).Tree, 1006)
	application.RegisterBindingMethodID((*Hub).FileContent, 1007)
	application.RegisterBindingMethodID((*Hub).Commits, 1008)
	application.RegisterBindingMethodID((*Hub).WorkingDiff, 1009)
	application.RegisterBindingMethodID((*Hub).Diff, 1010)
	application.RegisterBindingMethodID((*Hub).Deps, 1011)
	application.RegisterBindingMethodID((*Hub).PRList, 1012)
	application.RegisterBindingMethodID((*Hub).CreatePR, 1013)
	application.RegisterBindingMethodID((*Hub).PRView, 1014)
	application.RegisterBindingMethodID((*Hub).MergePR, 1015)
	application.RegisterBindingMethodID((*Hub).ForkStatus, 1016)
	application.RegisterBindingMethodID((*Hub).FetchRepo, 1017)
	application.RegisterBindingMethodID((*Hub).Incoming, 1018)
	application.RegisterBindingMethodID((*Hub).SyncState, 1019)
	application.RegisterBindingMethodID((*Hub).RunSync, 1020)
	application.RegisterBindingMethodID((*Hub).SyncConflicts, 1021)
	application.RegisterBindingMethodID((*Hub).AbortSync, 1022)
	application.RegisterBindingMethodID((*Hub).MergeSync, 1023)
	application.RegisterBindingMethodID((*Hub).TaskDefs, 1024)
	application.RegisterBindingMethodID((*Hub).RunTask, 1025)
	application.RegisterBindingMethodID((*Hub).TaskRuns, 1026)
	application.RegisterBindingMethodID((*Hub).TaskLog, 1027)
	application.RegisterBindingMethodID((*Hub).StopTask, 1028)
	application.RegisterBindingMethodID((*Hub).GetSettings, 1029)
	application.RegisterBindingMethodID((*Hub).SaveSettings, 1030)
	application.RegisterBindingMethodID((*Hub).NetStatus, 1031)
	application.RegisterBindingMethodID((*Hub).ServerInfo, 1032)
	application.RegisterBindingMethodID((*Hub).StartServer, 1033)
	application.RegisterBindingMethodID((*Hub).StopServer, 1034)
	application.RegisterBindingMethodID((*Hub).ScanPath, 1035)
}

// ---------- dashboard ----------

type DashboardData struct {
	RepoCount    int             `json:"repoCount"`
	DiskBytes    int64           `json:"diskBytes"`
	DirtyRepos   int             `json:"dirtyRepos"`
	BehindRepos  int             `json:"behindRepos"`
	OpenPRs      int             `json:"openPrs"`
	RunningTasks int             `json:"runningTasks"`
	Net          netstate.Status `json:"net"`
	Rows         []RepoRow       `json:"rows"`
}

type RepoRow struct {
	Repo      repos.Repo      `json:"repo"`
	Snapshot  *stats.Snapshot `json:"snapshot"`
	Ahead     int             `json:"ahead"`
	Behind    int             `json:"behind"`
	HasRemote bool            `json:"hasRemote"`
}

func (h *Hub) Dashboard(ctx context.Context) (*DashboardData, error) {
	list, err := h.app.Repos.List()
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunner()
	if err != nil {
		return nil, err
	}
	out := &DashboardData{RepoCount: len(list), Net: h.app.Net.Check(ctx)}
	out.Rows = make([]RepoRow, 0, len(list))
	for i := range list {
		r := &list[i]
		snap := h.snapFor(git, r)
		row := RepoRow{Repo: *r, Snapshot: snap}
		if snap != nil {
			out.DiskBytes += snap.SizeBytes + snap.GitDirBytes
			if !snap.Clean {
				out.DirtyRepos++
			}
		}
		if st, err := forkinx.Compare(r.Path, git.WithDir(r.Path)); err == nil {
			row.Ahead, row.Behind = st.Ahead, st.Behind
			row.HasRemote = st.UpstreamURL != ""
			if st.Behind > 0 {
				out.BehindRepos++
			}
		}
		out.Rows = append(out.Rows, row)
	}
	for _, r := range list {
		if prList, err := h.app.PRs.List(r.ID, "open"); err == nil {
			out.OpenPRs += len(prList)
		}
	}
	for _, run := range h.app.Tasks.List() {
		if run.State == tasks.StateRunning {
			out.RunningTasks++
		}
	}
	return out, nil
}

// snapFor loads cached stats (5 min TTL) or recomputes them.
func (h *Hub) snapFor(git *gitcli.Runner, r *repos.Repo) *stats.Snapshot {
	snap, err := stats.LoadCached(h.app.DB, r.ID, 5*time.Minute)
	if err == nil && snap != nil {
		return snap
	}
	snap, err = stats.Compute(r.ID, r.Path, git.WithDir(r.Path))
	if err != nil {
		return nil
	}
	_ = stats.Save(h.app.DB, snap)
	_ = h.app.Repos.TouchScan(r.ID)
	return snap
}

// ---------- repositories ----------

func (h *Hub) ListRepos(ctx context.Context) ([]repos.Repo, error) {
	list, err := h.app.Repos.List()
	if err == nil && list == nil {
		list = []repos.Repo{}
	}
	return list, err
}

func (h *Hub) AddRepo(ctx context.Context, path string) (*repos.Repo, error) {
	return h.app.Repos.Add(path)
}

func (h *Hub) RemoveRepo(ctx context.Context, id int64) error {
	return h.app.Repos.Remove(id)
}

type ScanResult struct {
	Added   []repos.Repo `json:"added"`
	Skipped int          `json:"skipped"`
}

func (h *Hub) ScanFolders(ctx context.Context) (*ScanResult, error) {
	folders := h.app.Settings.ScanFolders()
	if len(folders) == 0 {
		return &ScanResult{Added: []repos.Repo{}}, nil
	}
	res, err := h.app.Repos.ScanFolders(folders, 0)
	if err != nil {
		return nil, err
	}
	return &ScanResult{Added: res.Added, Skipped: res.Skipped}, nil
}

func (h *Hub) ScanPath(ctx context.Context, path string) (*ScanResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("scan path is required")
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	root = filepath.Clean(root)
	res, err := h.app.Repos.ScanRoot(root)
	if err != nil {
		return nil, err
	}

	folders := h.app.Settings.ScanFolders()
	for _, folder := range folders {
		existing, err := filepath.Abs(folder)
		if err == nil {
			existing = filepath.Clean(existing)
			if existing == root || (filepath.Separator == '\\' && strings.EqualFold(existing, root)) {
				return &ScanResult{Added: res.Added, Skipped: res.Skipped}, nil
			}
		}
	}
	folders = append(folders, root)
	if err := h.app.Settings.SetScanFolders(folders); err != nil {
		return nil, err
	}
	return &ScanResult{Added: res.Added, Skipped: res.Skipped}, nil
}

type Detail struct {
	Repo      repos.Repo       `json:"repo"`
	Snapshot  *stats.Snapshot  `json:"snapshot"`
	Branches  []gitread.Branch `json:"branches"`
	Branch    string           `json:"branch"`
	Upstream  string           `json:"upstream"`
	Ahead     int              `json:"ahead"`
	Behind    int              `json:"behind"`
	HasRemote bool             `json:"hasRemote"`
	IsFork    bool             `json:"isFork"`
	OpenPRs   int              `json:"openPrs"`
	Dirty     int              `json:"dirty"`
}

func (h *Hub) RepoDetail(ctx context.Context, id int64) (*Detail, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	gr, err := gitread.Open(r.Path)
	if err != nil {
		return nil, err
	}
	branches, _ := gr.Branches()
	d := &Detail{Repo: *r, Branches: branches}
	if st, err := gr.Status(); err == nil {
		d.Branch = st.Branch
		if !st.Clean {
			d.Dirty = st.Staged + st.Modified + st.Untracked
		}
	}
	snap := h.snapFor(git, r)
	d.Snapshot = snap
	if st, err := forkinx.Compare(r.Path, git); err == nil {
		d.Upstream, d.Ahead, d.Behind = st.UpstreamRef, st.Ahead, st.Behind
		d.HasRemote = st.UpstreamURL != ""
	}
	d.IsFork = r.Kind == repos.KindFork || r.Upstream != ""
	if prList, err := h.app.PRs.List(r.ID, "open"); err == nil {
		d.OpenPRs = len(prList)
	}
	return d, nil
}

func (h *Hub) repoByID(id int64) (*repos.Repo, error) {
	list, err := h.app.Repos.List()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("repository %d not found", id)
}

// ---------- browser (tree / file / commits / diff / deps) ----------

type TreeEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

func (h *Hub) Tree(ctx context.Context, id int64, dir string) ([]TreeEntry, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	gr, err := gitread.Open(r.Path)
	if err != nil {
		return nil, err
	}
	nodes, err := gr.Tree("HEAD", dir)
	if err != nil {
		return nil, err
	}
	out := make([]TreeEntry, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, TreeEntry{Name: n.Name, Path: n.Path, IsDir: n.IsDir, Size: n.Size})
	}
	return out, nil
}

type FileData struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Language string `json:"language"`
}

func (h *Hub) FileContent(ctx context.Context, id int64, path string) (*FileData, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	gr, err := gitread.Open(r.Path)
	if err != nil {
		return nil, err
	}
	content, err := gr.FileContent("HEAD", path)
	if err != nil {
		return nil, err
	}
	return &FileData{Path: path, Content: string(content), Language: langOf(path)}, nil
}

func langOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx", ".mjs":
		return "javascript"
	case ".py":
		return "python"
	case ".java":
		return "java"
	case ".kt":
		return "kotlin"
	case ".rs":
		return "rust"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".hpp":
		return "cpp"
	case ".cs":
		return "csharp"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	case ".json":
		return "json"
	case ".md":
		return "markdown"
	case ".sh", ".bash":
		return "shell"
	case ".yml", ".yaml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".sql":
		return "sql"
	case ".xml":
		return "xml"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".swift":
		return "swift"
	default:
		return "text"
	}
}

func (h *Hub) Commits(ctx context.Context, id int64, ref string, limit int) ([]gitread.Commit, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	gr, err := gitread.Open(r.Path)
	if err != nil {
		return nil, err
	}
	commits, err := gr.LogFrom(ref, limit)
	if err == nil && commits == nil {
		commits = []gitread.Commit{}
	}
	return commits, err
}

type DiffResult struct {
	Mode string `json:"mode"` // "working" | "range"
	Text string `json:"text"`
	Stat string `json:"stat"`
}

func (h *Hub) WorkingDiff(ctx context.Context, id int64) (*DiffResult, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	stat, _ := git.Output("diff", "--stat")
	text, err := git.Output("diff", "--no-color")
	if err != nil {
		return nil, err
	}
	return &DiffResult{Mode: "working", Text: string(text), Stat: string(stat)}, nil
}

func (h *Hub) Diff(ctx context.Context, id int64, from, to string) (*DiffResult, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	rangeArg := from + "..." + to
	stat, _ := git.Output("diff", "--stat", rangeArg)
	text, err := git.Output("diff", "--no-color", rangeArg)
	if err != nil {
		return nil, err
	}
	return &DiffResult{Mode: "range", Text: string(text), Stat: string(stat)}, nil
}

func (h *Hub) Deps(ctx context.Context, id int64) ([]deps.Manifest, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	return deps.Scan(r.Path)
}

// ---------- pull requests ----------

func (h *Hub) PRList(ctx context.Context, id int64, status string) ([]prs.PR, error) {
	list, err := h.app.PRs.List(id, status)
	if err == nil && list == nil {
		list = []prs.PR{}
	}
	return list, err
}

func (h *Hub) CreatePR(ctx context.Context, id int64, base, head, title, description string) (*prs.PR, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	return h.app.PRs.Create(r.Path, id, base, head, title, description)
}

type PRView struct {
	PR            prs.PR   `json:"pr"`
	Mergeability  string   `json:"mergeability"`
	ConflictFiles []string `json:"conflictFiles"`
	DiffText      string   `json:"diffText"`
	RepoPath      string   `json:"repoPath"`
}

func (h *Hub) PRView(ctx context.Context, prID int64) (*PRView, error) {
	pr, err := h.app.PRs.Get(prID)
	if err != nil {
		return nil, err
	}
	repo, err := h.repoByID(pr.RepoID)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(repo.Path)
	if err != nil {
		return nil, err
	}
	view := &PRView{PR: *pr, RepoPath: repo.Path}
	state, conflicts, _ := prs.Mergeability(git, pr)
	view.Mergeability, view.ConflictFiles = state, conflicts
	if d, err := prs.Diff(git, pr); err == nil {
		view.DiffText = d
	}
	return view, nil
}

func (h *Hub) MergePR(ctx context.Context, prID int64) (*PRView, error) {
	pr, err := h.app.PRs.Get(prID)
	if err != nil {
		return nil, err
	}
	repo, err := h.repoByID(pr.RepoID)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(repo.Path)
	if err != nil {
		return nil, err
	}
	if _, err := h.app.PRs.Merge(repo.Path, git, prID); err != nil {
		return nil, err
	}
	return h.PRView(ctx, prID)
}

// ---------- fork sync ----------

func (h *Hub) ForkStatus(ctx context.Context, id int64) (*forkinx.Status, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	return forkinx.Compare(r.Path, git)
}

func (h *Hub) FetchRepo(ctx context.Context, id int64) (*forkinx.Status, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	if !h.app.Net.Check(ctx).Online {
		return nil, fmt.Errorf("offline - fetch skipped (last check %s)",
			h.app.Net.Last().CheckedAt.Format("15:04"))
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	return forkinx.Fetch(ctx, r.Path, git)
}

type IncomingView struct {
	Commits []gitread.Commit `json:"commits"`
	Stat    string           `json:"stat"`
}

func (h *Hub) Incoming(ctx context.Context, id int64) (*IncomingView, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	commits, err := forkinx.IncomingCommits(r.Path, git, 100)
	if err != nil {
		return nil, err
	}
	stat, _ := forkinx.IncomingDiffStat(r.Path, git)
	return &IncomingView{Commits: commits, Stat: stat}, nil
}

type SyncStateView struct {
	SyncBranch   string `json:"syncBranch"`
	SyncExists   bool   `json:"syncExists"`
	Upstream     string `json:"upstream"`
	LocalBranch  string `json:"localBranch"`
	Ahead        int    `json:"ahead"`
	Behind       int    `json:"behind"`
	Diverged     bool   `json:"diverged"`
	CanSync      bool   `json:"canSync"`
	Clean        bool   `json:"clean"`
	DirtyFiles   int    `json:"dirtyFiles"`
	BlockReason  string `json:"blockReason,omitempty"`
	LastFetch    string `json:"lastFetch,omitempty"`
	OfflineStale bool   `json:"offlineStale"`
}

func (h *Hub) SyncState(ctx context.Context, id int64) (*SyncStateView, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	view := &SyncStateView{}
	st, err := forkinx.Compare(r.Path, git)
	if err != nil {
		return nil, err
	}
	view.Upstream = st.UpstreamRef
	view.LocalBranch = st.LocalBranch
	view.Ahead, view.Behind, view.Diverged = st.Ahead, st.Behind, st.Diverged
	view.CanSync = st.CanSync
	view.SyncBranch = st.SyncBranch
	view.SyncExists = st.SyncExists
	view.BlockReason = st.BlockReason
	view.OfflineStale = st.OfflineStale
	view.DirtyFiles = len(st.DirtyFiles)
	view.Clean = !st.LocalEdits
	if !st.LastFetch.IsZero() {
		view.LastFetch = st.LastFetch.Format("2006-01-02 15:04")
	}
	return view, nil
}

func (h *Hub) RunSync(ctx context.Context, id int64) (*SyncStateView, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	if !h.app.Net.Check(ctx).Online {
		return nil, fmt.Errorf("offline - sync skipped")
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	st, err := forkinx.Fetch(ctx, r.Path, git)
	if err != nil {
		return nil, err
	}
	if st.Behind > 0 {
		if _, err := forkinx.UpdateSyncBranch(ctx, r.Path, git); err != nil {
			return nil, err
		}
	}
	return h.SyncState(ctx, id)
}

func (h *Hub) SyncConflicts(ctx context.Context, id int64) ([]string, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	out, err := git.Output("diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			files = append(files, l)
		}
	}
	if files == nil {
		files = []string{}
	}
	return files, nil
}

func (h *Hub) MergeSync(ctx context.Context, id int64) error {
	r, err := h.repoByID(id)
	if err != nil {
		return err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return err
	}
	return forkinx.MergeSync(r.Path, git)
}

func (h *Hub) AbortSync(ctx context.Context, id int64) error {
	r, err := h.repoByID(id)
	if err != nil {
		return err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return err
	}
	return forkinx.AbortMerge(git)
}

// ---------- tasks ----------

func (h *Hub) TaskDefs(ctx context.Context, id int64) ([]tasks.Def, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	defs, err := tasks.LoadDefs(r.Path)
	if err == nil && defs == nil {
		defs = []tasks.Def{}
	}
	return defs, err
}

func (h *Hub) RunTask(ctx context.Context, id int64, name string) (*tasks.Run, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	defs, err := tasks.LoadDefs(r.Path)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if d.Name == name {
			return h.app.Tasks.Start(r.Path, d)
		}
	}
	return nil, fmt.Errorf("task %q not defined in %s", name, r.Name)
}

func (h *Hub) TaskRuns(ctx context.Context) ([]*tasks.Run, error) {
	return h.app.Tasks.List(), nil
}

func (h *Hub) TaskLog(ctx context.Context, runID string) (string, error) {
	return h.app.Tasks.Log(runID, 256<<10)
}

func (h *Hub) StopTask(ctx context.Context, runID string) error {
	return h.app.Tasks.Stop(runID)
}

// ---------- settings / network / server ----------

type SettingsView struct {
	ScanFolders   []string `json:"scanFolders"`
	GitPath       string   `json:"gitPath"`
	GhPath        string   `json:"ghPath"`
	GradlePath    string   `json:"gradlePath"`
	WifiDepth     int      `json:"wifiDepth"`
	CellularDepth int      `json:"cellularDepth"`
	ServerBind    string   `json:"serverBind"`
	AutoSync      bool     `json:"autoSync"`
}

func (h *Hub) GetSettings(ctx context.Context) *SettingsView {
	s := h.app.Settings
	policy := s.CloneDepthPolicy()
	return &SettingsView{
		ScanFolders:   s.ScanFolders(),
		GitPath:       s.GitPath(),
		GhPath:        s.GhPath(),
		GradlePath:    s.GradlePath(),
		WifiDepth:     policy.WifiDepth,
		CellularDepth: policy.CellularDepth,
		ServerBind:    s.ServerBind(),
		AutoSync:      s.AutoSync(),
	}
}

func (h *Hub) SaveSettings(ctx context.Context, v *SettingsView) error {
	s := h.app.Settings
	if err := s.SetScanFolders(v.ScanFolders); err != nil {
		return err
	}
	s.SetGitPath(v.GitPath)
	s.SetGhPath(v.GhPath)
	s.SetGradlePath(v.GradlePath)
	if err := s.SetCloneDepthPolicy(settings.ClonePolicy{WifiDepth: v.WifiDepth, CellularDepth: v.CellularDepth}); err != nil {
		return err
	}
	s.SetServerBind(v.ServerBind)
	s.SetAutoSync(v.AutoSync)
	return nil
}

func (h *Hub) NetStatus(ctx context.Context) netstate.Status {
	return h.app.Net.Check(ctx)
}

type ServerView struct {
	Running bool   `json:"running"`
	Bind    string `json:"bind"`
	LanURL  string `json:"lanUrl"`
	Code    string `json:"code"`
}

func (h *Hub) ServerInfo(ctx context.Context) *ServerView {
	v := &ServerView{Bind: h.app.Settings.ServerBind(), Running: h.server != nil}
	if h.server != nil {
		info := h.server.Info()
		v.LanURL, v.Code = info.LanURL, info.PairingCode
	}
	return v
}

func (h *Hub) StartServer(ctx context.Context) (*ServerView, error) {
	if h.server != nil {
		return h.ServerInfo(ctx), nil
	}
	srv := server.New(h.app, server.Options{})
	if err := srv.Start(h.app.Settings.ServerBind()); err != nil {
		return nil, err
	}
	h.server = srv
	return h.ServerInfo(ctx), nil
}

func (h *Hub) StopServer(ctx context.Context) error {
	if h.server == nil {
		return nil
	}
	h.server.Stop()
	h.server = nil
	return nil
}
