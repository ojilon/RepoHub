// Package core assembles the shared application services used by ALL
// entry points (repohub CLI, repohub serve, repohub-gui). It owns the
// database handle and constructs the package-level services; it contains
// no UI imports and no business logic of its own.
package core

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/ojilon/RepoHub/internal/appdata"
	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/netstate"
	"github.com/ojilon/RepoHub/internal/prs"
	"github.com/ojilon/RepoHub/internal/repos"
	"github.com/ojilon/RepoHub/internal/settings"
	"github.com/ojilon/RepoHub/internal/store"
	"github.com/ojilon/RepoHub/internal/tasks"
)

// App is the wired-together core.
type App struct {
	DB       *store.DB
	Settings *settings.Settings
	Repos    *repos.Registry
	PRs      *prs.Store
	Tasks    *tasks.Runner
	Net      *netstate.Monitor

	dbPath string
}

var (
	openOnce sync.Once
	openApp  *App
	openErr  error
)

// Open initialises the appdata directory, opens (and migrates) the
// database, and constructs all services. The result is cached: CLI
// subcommands each call Open but share one instance per process.
func Open() (*App, error) {
	openOnce.Do(func() {
		dir, err := appdata.Dir()
		if err != nil {
			openErr = fmt.Errorf("app data dir: %w", err)
			return
		}
		dbPath := filepath.Join(dir, "repohub.db")
		db, err := store.Open(dbPath)
		if err != nil {
			openErr = fmt.Errorf("open database %s: %w", dbPath, err)
			return
		}
		logDir := filepath.Join(dir, "task-logs")
		runner, err := tasks.NewRunner(logDir)
		if err != nil {
			db.Close()
			openErr = fmt.Errorf("task logs: %w", err)
			return
		}
		openApp = &App{
			DB:       db,
			Settings: settings.New(db),
			Repos:    repos.New(db),
			PRs:      prs.New(db),
			Tasks:    runner,
			Net:      netstate.NewMonitor(),
			dbPath:   dbPath,
		}
	})
	return openApp, openErr
}

// Close releases the database (called by entry points on shutdown).
func (a *App) Close() error {
	if a == nil || a.DB == nil {
		return nil
	}
	return a.DB.Close()
}

// GitRunner returns a git runner bound to the configured git path (no
// working directory — callers use WithDir for repo-specific commands).
func (a *App) GitRunner() (*gitcli.Runner, error) {
	return gitcli.New(a.Settings.GitPath(), "")
}

// GitRunnerFor returns a git runner bound to a repository path.
func (a *App) GitRunnerFor(repoPath string) (*gitcli.Runner, error) {
	return gitcli.New(a.Settings.GitPath(), repoPath)
}
