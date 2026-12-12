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

func (h *Hub) snapFor(git *gitcli.Runner, r *repos.Repo) *stats.Snapshot {
	s, err := h.app.Stats.Get(r.ID)
	if err == nil && s != nil {
		return s
	}
	s, err = h.app.Stats.Refresh(r.ID, r.Path, git.WithDir(r.Path))
	if err != nil {
		return nil
	}
	return s
}

// ---------- repos ----------

func (h *Hub) ListRepos(ctx context.Context) ([]repos.Repo, error) {
	return h.app.Repos.List()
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
		return &ScanResult{}, nil
	}
	res, err := h.app.Repos.ScanFolders(folders, 4)
	if err != nil {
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
	d := &Detail{Repo: *r}
	d.Snapshot = h.snapFor(git, r)
	if gr, err := gitread.Open(r.Path); err == nil {
		if b, err := gr.CurrentBranch(); err == nil {
			d.Branch = b
		}
		if bs, err := gr.Branches(); err == nil {
			d.Branches = bs
		}
	}
	if st, err := forkinx.Compare(r.Path, git); err == nil {
		d.Ahead, d.Behind = st.Ahead, st.Behind
		d.HasRemote = st.UpstreamURL != ""
		d.Upstream = st.UpstreamRef
		d.IsFork = st.UpstreamURL != "" && st.UpstreamURL != r.RemoteURL
	}
	if prList, err := h.app.PRs.List(r.ID, "open"); err == nil {
		d.OpenPRs = len(prList)
	}
	if d.Snapshot != nil && !d.Snapshot.Clean {
		d.Dirty = 1
	}
	return d, nil
}

func (h *Hub) repoByID(id int64) (*repos.Repo, error) {
	r, err := h.app.Repos.Get(id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, fmt.Errorf("repo %d not found", id)
	}
	return r, nil
}

// ---------- tree / file / commits / diff ----------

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
	entries, err := gitread.ListDir(r.Path, dir)
	if err != nil {
		return nil, err
	}
	out := make([]TreeEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, TreeEntry{Name: e.Name, Path: e.Path, IsDir: e.IsDir, Size: e.Size})
	}
	return out, nil
}

type FileData struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Binary   bool   `json:"binary"`
	TooLarge bool   `json:"tooLarge"`
}

func (h *Hub) FileContent(ctx context.Context, id int64, path string) (*FileData, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	data, binary, tooLarge, err := gitread.ReadFile(r.Path, path, 512*1024)
	if err != nil {
		return nil, err
	}
	return &FileData{Path: path, Content: string(data), Binary: binary, TooLarge: tooLarge}, nil
}

type CommitRow struct {
	Hash      string    `json:"hash"`
	ShortHash string    `json:"shortHash"`
	Subject   string    `json:"subject"`
	Author    string    `json:"author"`
	Email     string    `json:"email"`
	When      time.Time `json:"when"`
}

func (h *Hub) Commits(ctx context.Context, id int64, ref string, limit int) ([]CommitRow, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	list, err := gitread.Log(git, ref, limit)
	if err != nil {
		return nil, err
	}
	out := make([]CommitRow, 0, len(list))
	for _, c := range list {
		out = append(out, CommitRow{
			Hash: c.Hash, ShortHash: c.ShortHash, Subject: c.Subject,
			Author: c.Author, Email: c.Email, When: c.When,
		})
	}
	return out, nil
}

type DiffResult struct {
	Files   []gitread.DiffFile `json:"files"`
	Stat    string             `json:"stat"`
	Unified string             `json:"unified"`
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
	files, unified, stat, err := gitread.WorkingDiff(git)
	if err != nil {
		return nil, err
	}
	return &DiffResult{Files: files, Unified: unified, Stat: stat}, nil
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
	files, unified, stat, err := gitread.Diff(git, from, to)
	if err != nil {
		return nil, err
	}
	return &DiffResult{Files: files, Unified: unified, Stat: stat}, nil
}

// ---------- deps ----------

func (h *Hub) Deps(ctx context.Context, id int64) ([]deps.Manifest, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	return deps.Scan(r.Path)
}

// ---------- PRs ----------

func (h *Hub) PRList(ctx context.Context, id int64, status string) ([]prs.PR, error) {
	return h.app.PRs.List(id, status)
}

func (h *Hub) CreatePR(ctx context.Context, id int64, base, head, title, description string) (*prs.PR, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	return h.app.PRs.Create(r.ID, base, head, title, description)
}

func (h *Hub) PRView(ctx context.Context, prId int64) (*prs.View, error) {
	return h.app.PRs.View(prId)
}

func (h *Hub) MergePR(ctx context.Context, prId int64) error {
	return h.app.PRs.Merge(prId)
}

// ---------- fork / sync ----------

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

type SyncState struct {
	Status      *forkinx.Status `json:"status"`
	SyncBranch  string          `json:"syncBranch"`
	CanMerge    bool            `json:"canMerge"`
	Conflicts   []string        `json:"conflicts"`
	Message     string          `json:"message"`
}

func (h *Hub) SyncState(ctx context.Context, id int64) (*SyncState, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	st, err := forkinx.Compare(r.Path, git)
	if err != nil && st == nil {
		return nil, err
	}
	out := &SyncState{Status: st}
	if st != nil {
		out.SyncBranch = st.SyncBranch
		out.CanMerge = st.CanSync && st.SyncExists && !st.LocalEdits
	}
	return out, nil
}

func (h *Hub) RunSync(ctx context.Context, id int64) (*SyncState, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	git, err := h.app.GitRunnerFor(r.Path)
	if err != nil {
		return nil, err
	}
	st, err := forkinx.Fetch(ctx, r.Path, git)
	if err != nil {
		return &SyncState{Status: st, Message: err.Error()}, err
	}
	if st != nil && st.CanSync {
		if _, err := forkinx.UpdateSyncBranch(ctx, r.Path, git); err != nil {
			return &SyncState{Status: st, Message: err.Error()}, err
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
	return gitread.ConflictedFiles(git)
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
	return h.app.Tasks.DefsFor(r.Path)
}

func (h *Hub) RunTask(ctx context.Context, id int64, name string) (*tasks.Run, error) {
	r, err := h.repoByID(id)
	if err != nil {
		return nil, err
	}
	return h.app.Tasks.Start(r.ID, r.Path, name)
}

func (h *Hub) TaskRuns(ctx context.Context, id int64) ([]tasks.Run, error) {
	return h.app.Tasks.ListFor(id)
}

func (h *Hub) TaskLog(ctx context.Context, runId int64) (string, error) {
	return h.app.Tasks.Log(runId)
}

func (h *Hub) StopTask(ctx context.Context, runId int64) error {
	return h.app.Tasks.Stop(runId)
}

// ---------- settings ----------

type SettingsView struct {
	ScanFolders   []string          `json:"scanFolders"`
	CloneDepth    int               `json:"cloneDepth"`
	GitPath       string            `json:"gitPath"`
	GhPath        string            `json:"ghPath"`
	Theme         string            `json:"theme"`
	CustomCmds    []settings.Cmd    `json:"customCmds"`
	Extra         map[string]string `json:"extra"`
}

func (h *Hub) GetSettings(ctx context.Context) (*SettingsView, error) {
	s := h.app.Settings.Get()
	return &SettingsView{
		ScanFolders: s.ScanFolders,
		CloneDepth:  s.CloneDepth,
		GitPath:     s.GitPath,
		GhPath:      s.GhPath,
		Theme:       s.Theme,
		CustomCmds:  s.CustomCmds,
		Extra:       s.Extra,
	}, nil
}

func (h *Hub) SaveSettings(ctx context.Context, view SettingsView) error {
	return h.app.Settings.Save(settings.Settings{
		ScanFolders: view.ScanFolders,
		CloneDepth:  view.CloneDepth,
		GitPath:     view.GitPath,
		GhPath:      view.GhPath,
		Theme:       view.Theme,
		CustomCmds:  view.CustomCmds,
		Extra:       view.Extra,
	})
}

// ---------- net / phone server ----------

func (h *Hub) NetStatus(ctx context.Context) (netstate.Status, error) {
	return h.app.Net.Check(ctx), nil
}

type ServerView struct {
	Running  bool   `json:"running"`
	Addr     string `json:"addr"`
	URL      string `json:"url"`
	PairCode string `json:"pairCode"`
	Clients  int    `json:"clients"`
}

func (h *Hub) ServerInfo(ctx context.Context) (*ServerView, error) {
	if h.server == nil {
		return &ServerView{}, nil
	}
	info := h.server.Info()
	return &ServerView{
		Running:  info.Running,
		Addr:     info.Addr,
		URL:      info.URL,
		PairCode: info.PairCode,
		Clients:  info.Clients,
	}, nil
}

func (h *Hub) StartServer(ctx context.Context, port int) (*ServerView, error) {
	if h.server != nil && h.server.Info().Running {
		return h.ServerInfo(ctx)
	}
	srv, err := server.Start(h.app, port)
	if err != nil {
		return nil, err
	}
	h.server = srv
	return h.ServerInfo(ctx)
}

func (h *Hub) StopServer(ctx context.Context) error {
	if h.server == nil {
		return nil
	}
	err := h.server.Stop()
	h.server = nil
	return err
}

// silence unused import in builds that drop some paths
var (
	_ = filepath.Join
	_ = strings.TrimSpace
	_ = time.Now
)
