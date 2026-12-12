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
