# RepoHub architecture

## Layering (strict)

```
cmd/repohub (CLI)         cmd/repohub-gui (Wails v3)
        \                        /
         \                      /   UI layer — the ONLY place that
          \                    /    imports wails / React / HTML
           v                  v
              internal/core            service assembly (db, settings,
                                        registry, prs, tasks, netstate)
           ─────────────────────
              internal/*                core packages — NO UI imports
           ─────────────────────
         internal/gitcli (exec git)   internal/gitread (go-git reads)
```

Rules:

1. **Core packages never import UI code** (or `os/exec` outside
   `gitcli`/`tasks`/`ghbridge`/`server`). They are plain Go, testable
   with `go test ./internal/...`.
2. **All mutations go through the real `git` binary** (`internal/gitcli`);
   **all reads go through go-git** (`internal/gitread`). See
   `docs/decisions/git-engine.md`.
3. **One database, one process.** `internal/store` owns the SQLite file
   (modernc.org/sqlite, no cgo) with versioned migrations in code.

## Package map

| Package | Responsibility |
|---------|----------------|
| `gitcli` | `Runner` around `git exec`: env hygiene (strips inherited `GIT_*`, `GIT_TERMINAL_PROMPT=0`), `Output`/`OutputAllowFail`, per-OS `CREATE_NO_WINDOW` via `procattr` |
| `gitread` | go-git facade: `Open`, `LogFrom` (shallow-safe heap walk), `Branches`, `Status`, `Tree`, `FileContent`, `Remotes` |
| `store` | SQLite open + migrations (settings, repos, repo_stats, prs, pr_comments) |
| `settings` | key/value settings (JSON values): scan folders, tool paths, clone depth policy, server bind, theme, custom commands |
| `repos` | registry: `Add` (validated), `List`, `Remove` (never touches disk), `ScanFolders` (lazy, depth-limited, skips registered) |
| `stats` | snapshots: languages, sizes, counts, dirty state, ahead/behind — **cached in SQLite, 5-minute TTL** |
| `deps` | offline manifest parsing: go.mod, package.json, build.gradle(.kts), Cargo.toml, requirements.txt/pyproject |
| `netstate` | connection kind (wifi/cellular/ethernet/none) via adapter-name heuristics + injectable TCP prober; `Check` never blocks the UI (cached `Last()`) |
| `forksync` | `Compare` (offline, ahead/behind), `Fetch`, `IncomingCommits/DiffStat`, `UpdateSyncBranch` (fetch-refspec, never checks out), `CanMergeSync/MergeSync/AbortMerge` with `ConflictError` |
| `prs` | local PRs in SQLite; `Mergeability` via `git merge-tree --write-tree`; `Store.Merge` (dirty refusal → checkout → conflict leaves repo mid-merge for the UI) |
| `tasks` | local CI: repohub.toml defs, background shell runs, log files, **process-group kill** (unix Setpgid / windows taskkill /T), artifact globs |
| `ghbridge` | thin `gh` passthrough (user args verbatim, prompts disabled) |
| `procattr` | shared no-console-window process attributes (Windows) |
| `server` | LAN scaffold: pairing → bearer token, REST endpoints, git smart-HTTP via `git http-backend` CGI |
| `core` | wiring: opens DB, constructs the services above for CLI/GUI/serve |
| `appdata` | platform data dir (`%AppData%\repohub`, `~/.config/repohub`), `REPOHUB_HOME` override |

## Threading / performance (Celeron-friendly)

- **Never block the UI thread**: every Hub method is invoked by Wails on
  its own goroutine; long work (stats, fetch, clone) happens there and
  returns a plain value.
- **Lazy scans**: folders are only walked on explicit Scan/first access;
  registry lookups are O(1) SQLite.
- **Cached stats**: `stats.Save` writes snapshots; screens load
  `LoadCached(5m)` and recompute in the background only when stale.
- **Small deps**: go-git + modernc sqlite + BurntSushi/toml only; the
  frontend bundles to ~270 kB JS (81 kB gzip).

## Data flow examples

**Diff (working tree):**
screen → `Hub.WorkingDiff(id)` → `gitcli.Runner("diff","--no-color")` →
text → DiffView (colored client-side).

**PR merge preview:**
screen → `Hub.PRView(prId)` → `prs.Mergeability` →
`git merge-tree --write-tree base...head` → exit 0 = clean, exit 1 with
stage lines = conflict file list.

**Fork sync:**
`Hub.RunSync` → netstate check (offline ⇒ friendly error) →
`forksync.Fetch` → if behind: `UpdateSyncBranch` (fetch refspec
`+refs/heads/X:refs/heads/repohub-sync/X` — working branches untouched) →
later `MergeSync` on explicit action, guarded by clean-tree check.

## Security boundaries (phone server)

- Pairing code (5 attempts) → bearer token (in memory; restart = re-pair).
- API routes all require the token; git routes accept it as Basic
  user/password so `git clone http://TOKEN@host/git/name.git` works.
- Artifact download refuses any path outside a registered repository.
- `git http-backend` gets `http.receivepack=true` +
  `receive.denyCurrentBranch=updateInstead`: phone pushes update the PC
  working copy **only when clean**; dirty ⇒ git refuses.

## Extension points

Interfaces and seams you can build on are listed in `docs/extending.md`.
