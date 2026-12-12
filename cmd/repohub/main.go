// Command repohub is the RepoHub command line: it manages the local
// repository registry, shows stats, fetches remotes and runs the phone
// server (repohub serve). It shares the entire core with the GUI.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ojilon/RepoHub/internal/core"
	"github.com/ojilon/RepoHub/internal/forksync"
	"github.com/ojilon/RepoHub/internal/gitcli"
	"github.com/ojilon/RepoHub/internal/netstate"
	"github.com/ojilon/RepoHub/internal/repos"
	"github.com/ojilon/RepoHub/internal/server"
	"github.com/ojilon/RepoHub/internal/stats"
)

const usage = `RepoHub - local-first repository manager

Usage:
  repohub list [--json]              List registered repositories
  repohub add <path>                 Register an existing git repository
  repohub open <name-or-path>        Register (if needed) and show a repository
  repohub scan [folder]...           Scan folders for repositories (default: settings)
  repohub stats [name] [--json]      Show dashboard statistics
  repohub fetch [name]               Fetch remotes for one/all repositories (network)
  repohub serve [--addr host:port]   Start the phone server (see docs/api.md)
  repohub help                       Show this help

Global env:
  REPOHUB_HOME   override the app data directory (default: per-user app data)
  REPOHUB_GIT    override the git executable path
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(usage)
		os.Exit(2)
	}
	var err error
	switch args[0] {
	case "list":
		err = cmdList(args[1:])
	case "add":
		err = cmdAdd(args[1:])
	case "open":
		err = cmdOpen(args[1:])
	case "scan":
		err = cmdScan(args[1:])
	case "stats":
		err = cmdStats(args[1:])
	case "fetch":
		err = cmdFetch(args[1:])
	case "serve":
		err = cmdServe(args[1:])
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", args[0], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func wantJSON(args []string) bool {
	for _, a := range args {
		if a == "--json" {
			return true
		}
	}
	return false
}

func filterArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			out = append(out, a)
		}
	}
	return out
}

func cmdList(args []string) error {
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()
	repos, err := app.Repos.List()
	if err != nil {
		return err
	}
	if wantJSON(args) {
		return json.NewEncoder(os.Stdout).Encode(repos)
	}
	if len(repos) == 0 {
		fmt.Println("No repositories yet. Add one with: repohub add <path>")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tTYPE\tPATH\tTAGS\tADDED")
	for _, r := range repos {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			r.Name, r.Kind, r.Path, strings.Join(r.Tags, ","),
			r.AddedAt.Format("2006-01-02"))
	}
	return w.Flush()
}

func cmdAdd(args []string) error {
	if len(filterArgs(args)) != 1 {
		return fmt.Errorf("usage: repohub add <path>")
	}
	path := filterArgs(args)[0]
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()
	repo, err := app.Repos.Add(path)
	if err != nil {
		return err
	}
	fmt.Printf("added %s (%s) at %s\n", repo.Name, repo.Kind, repo.Path)
	return nil
}

func cmdOpen(args []string) error {
	rest := filterArgs(args)
	if len(rest) != 1 {
		return fmt.Errorf("usage: repohub open <name-or-path>")
	}
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()

	target := rest[0]
	repo, err := app.Repos.GetByPath(target)
	if err != nil {
		// Try by name.
		list, lerr := app.Repos.List()
		if lerr == nil {
			for i := range list {
				if strings.EqualFold(list[i].Name, target) {
					repo = &list[i]
					err = nil
					break
				}
			}
		}
	}
	if err != nil || repo == nil {
		// Not registered: try to add it as a path.
		repo, err = app.Repos.Add(target)
		if err != nil {
			return fmt.Errorf("not a registered repository and cannot add it: %w", err)
		}
	}

	gr, err := app.Repos.GetByPath(repo.Path)
	if err != nil {
		return err
	}
	git, err := app.GitRunnerFor(gr.Path)
	if err != nil {
		return err
	}
	out := map[string]any{"repo": gr}
	if status, err := forkinx.Compare(gr.Path, git); err == nil {
		out["fork"] = status
	}
	if snap, err := stats.Compute(gr.ID, gr.Path, git); err == nil {
		out["stats"] = snap
		_ = stats.Save(app.DB, snap)
		_ = app.Repos.TouchScan(gr.ID)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func cmdScan(args []string) error {
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()
	folders := filterArgs(args)
	if len(folders) == 0 {
		folders = app.Settings.ScanFolders()
	}
	if len(folders) == 0 {
		return fmt.Errorf("no scan folders configured (add some in Settings, or pass folders as arguments)")
	}
	res, err := app.Repos.ScanFolders(folders, 4)
	if err != nil {
		return err
	}
	fmt.Printf("added %d, skipped %d already registered\n", len(res.Added), res.Skipped)
	for _, r := range res.Added {
		fmt.Printf("  + %s\t%s\n", r.Name, r.Path)
	}
	return nil
}

func cmdStats(args []string) error {
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()
	rest := filterArgs(args)
	repos, err := app.Repos.List()
	if err != nil {
		return err
	}
	if len(rest) == 1 {
		filtered := repos[:0]
		for _, r := range repos {
			if strings.EqualFold(r.Name, rest[0]) || r.Path == rest[0] {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
		if len(repos) == 0 {
			return fmt.Errorf("repository %q not found", rest[0])
		}
	}
	git, err := app.GitRunner()
	if err != nil {
		return err
	}
	var total int64
	for _, r := range repos {
		if s := snapFor(app, git, r); s != nil {
			total += s.SizeBytes + s.GitDirBytes
		}
	}
	enc := json.NewEncoder(os.Stdout)
	indent := func() {
		enc.SetIndent("", "  ")
	}
	if wantJSON(args) {
		type row struct {
			Repo  any             `json:"repo"`
			Stats *stats.Snapshot `json:"stats"`
		}
		rows := make([]row, 0, len(repos))
		for _, r := range repos {
			rows = append(rows, row{Repo: r, Stats: snapFor(app, git, r)})
		}
		indent()
		return enc.Encode(map[string]any{"repos": rows, "diskBytes": total})
	}
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "REPO\tLANGUAGES\tBRANCHES\tSTATE\tSIZE")
	for _, r := range repos {
		s := snapFor(app, git, r)
		if s == nil {
			fmt.Fprintf(w, "%s\t-\t-\t-\t-\n", r.Name)
			continue
		}
		langs := make([]string, 0, 3)
		for i, l := range s.Languages {
			if i == 3 {
				break
			}
			langs = append(langs, fmt.Sprintf("%s %.0f%%", l.Name, l.Percent))
		}
		state := "clean"
		if !s.Clean {
			state = fmt.Sprintf("%d changed", s.DirtyFiles+s.StagedFiles+s.Untracked)
		}
		if s.AheadBehind != nil && (s.AheadBehind.Ahead > 0 || s.AheadBehind.Behind > 0) {
			state += fmt.Sprintf(" (%d\u2191 %d\u2193)", s.AheadBehind.Ahead, s.AheadBehind.Behind)
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n",
			r.Name, strings.Join(langs, ", "), s.BranchCount, state,
			humanBytes(s.SizeBytes+s.GitDirBytes))
	}
	_ = w.Flush()
	fmt.Printf("total disk: %s\n", humanBytes(total))
	return nil
}

// snapFor loads cached stats (5 min TTL) or recomputes them.
func snapFor(app *core.App, git *gitcli.Runner, r repos.Repo) *stats.Snapshot {
	snap, err := stats.LoadCached(app.DB, r.ID, 5*time.Minute)
	if err == nil && snap != nil {
		return snap
	}
	snap, err = stats.Compute(r.ID, r.Path, git.WithDir(r.Path))
	if err != nil {
		return nil
	}
	_ = stats.Save(app.DB, snap)
	_ = app.Repos.TouchScan(r.ID)
	return snap
}

func cmdFetch(args []string) error {
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()
	rest := filterArgs(args)
	repos, err := app.Repos.List()
	if err != nil {
		return err
	}
	if len(rest) == 1 {
		filtered := repos[:0]
		for _, r := range repos {
			if strings.EqualFold(r.Name, rest[0]) || r.Path == rest[0] {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
		if len(repos) == 0 {
			return fmt.Errorf("repository %q not found", rest[0])
		}
	}
	status := app.Net.Check(context.Background())
	if !status.Online {
		// Offline is not an error: report the last checked time.
		fmt.Printf("offline (%s) - nothing fetched; last connectivity check %s\n",
			status.Kind, status.CheckedAt.Format(time.RFC3339))
		return nil
	}
	git, err := app.GitRunner()
	if err != nil {
		return err
	}
	fetched := 0
	for _, r := range repos {
		repoGit := git.WithDir(r.Path)
		remotes, err := remoteNames(r.Path, repoGit)
		if err != nil {
			fmt.Printf("%s: %v\n", r.Name, err)
			continue
		}
		if len(remotes) == 0 {
			fmt.Printf("%s: no remotes (local only)\n", r.Name)
			continue
		}
		ok := true
		for _, remote := range remotes {
			if err := repoGit.Run("fetch", remote); err != nil {
				fmt.Printf("%s: fetch %s: %v\n", r.Name, remote, err)
				ok = false
			}
		}
		if ok {
			fetched++
			if st, err := forkinx.Compare(r.Path, repoGit); err == nil && st.Fetched {
				fmt.Printf("%s: %s behind %d, ahead %d\n", r.Name, st.UpstreamRef, st.Behind, st.Ahead)
			} else {
				fmt.Printf("%s: fetched\n", r.Name)
			}
		}
	}
	fmt.Printf("fetched %d/%d repositories\n", fetched, len(repos))
	return nil
}

func cmdServe(args []string) error {
	app, err := core.Open()
	if err != nil {
		return err
	}
	defer app.Close()

	addr := app.Settings.ServerBind()
	for i, a := range args {
		if a == "--addr" && i+1 < len(args) {
			addr = args[i+1]
		}
	}
	srv := server.New(app, server.Options{})
	fmt.Println("RepoHub phone server (scaffold) - docs/api.md")
	return srv.Serve(addr)
}

func remoteNames(path string, git *gitcli.Runner) ([]string, error) {
	out, err := git.Output("remote")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names, nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// resolveLANIP finds a non-loopback IPv4 for the terminal banner.
func resolveLANIP() string {
	addrs, err := netstate.LocalIPv4()
	if err != nil || addrs == "" {
		return "127.0.0.1"
	}
	return addrs
}
