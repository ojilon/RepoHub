# RepoHub

Local-first, GitHub-like manager for the git repositories on your Windows
PC. Everything runs offline on your machine: browse repos, inspect
diffs, manage local pull requests, sync forks, run your own build tasks —
and optionally serve it all to your phone over the LAN. No cloud, no
GitHub auth, no telemetry.

```
RepoHub/
├── cmd/
│   ├── repohub/          CLI: list add open scan stats fetch serve
│   └── repohub-gui/      Wails v3 desktop app (React + Tailwind UI)
├── internal/             core packages (no UI imports) — see docs/architecture.md
├── frontend/             Vite + React + TypeScript + Tailwind (pnpm)
├── concepts/             design mockups + spec (source of truth for screens)
├── docs/                 offline kit (architecture, api, cheatsheet, notes)
└── vendor/               vendored Go deps (build fully offline)
```

## Requirements

| Tool | Version | Notes |
|------|---------|-------|
| Go | 1.27+ | `go1.27.5` used in development |
| git | 2.38+ | `merge-tree --write-tree` is used for PR previews |
| Node + pnpm | Node 20+, pnpm 10+ | only to rebuild the frontend (`corepack enable`) |
| Windows | 10/11 | primary target; Linux/macOS build for CLI/server |

## Build on Windows (step by step)

Open **PowerShell** in the repository root.

```powershell
# 1. Toolchain (once)
winget install GoLang.Go        # or download from go.dev — need Go 1.27+
winget install Git.Git          # git 2.38+
corepack enable                 # ships with Node; activates pnpm
# If you don't have Node yet: winget install OpenJS.NodeJS.LTS

# 2. Build everything (Go deps are vendored — no network needed)
go build ./...
go test ./internal/...

# 3. Frontend is pre-built and committed (cmd/repohub-gui/dist),
#    so step 2 already produced the GUI binary. To rebuild the UI:
cd frontend
pnpm install                    # uses committed pnpm-lock.yaml
pnpm build                      # outputs to ../cmd/repohub-gui/dist
cd ..
go build ./cmd/repohub-gui      # repohub-gui.exe
go build ./cmd/repohub          # repohub.exe (CLI)

# 4. Cross-compile check (what CI runs)
$env:GOOS="windows"; go build ./...
```

Run:

```powershell
.\repohub-gui.exe               # desktop app
.\repohub.exe help              # CLI
.\repohub.exe serve             # phone server (see docs/api.md)
```

> Linux/macOS: the CLI and `repohub serve` build natively
> (`go build ./cmd/repohub`). The GUI needs platform webviews:
> `GOOS=windows go build ./cmd/repohub-gui` cross-compiles the Windows
> binary from anywhere; native Linux GUI needs webkit2gtk + `-tags wailslinux`
> (unverified in this environment — see docs/wails3-notes.md).

## First run

```powershell
repohub add C:\code\my-project         # register a repo
repohub list
repohub stats                          # cached dashboard stats
repohub fetch                          # network: fetch all remotes
repohub serve                          # LAN pairing code for your phone
```

In the GUI: **Repositories → Add** (or **Scan folders** after setting
scan folders in **Settings**). Everything else is in the sidebar.

## Offline kit contents

- `vendor/` — all Go dependencies vendored (`go mod vendor`).
- `frontend/pnpm-lock.yaml` — pinned npm deps; `pnpm install` needs the
  registry once, afterwards `pnpm install --offline` works from the store.
- `cmd/repohub-gui/dist/` — pre-built UI so `go build` works with no Node.
- `docs/` — architecture, phone API (curl), git engine decision,
  go-git & Wails v3 notes, extension guide, ≤30-min todo list.
- `concepts/` — design spec + 19 HTML mockups (open in a browser).

## Where things live

| Data | Location |
|------|----------|
| App database (SQLite), settings, PRs, cached stats | `%AppData%\repohub\repohub.db` (Linux: `~/.config/repohub/`) |
| Task logs | `%AppData%\repohub\task-logs\` |
| Per-repo task defs | `<repo>\repohub.toml` |

Override the data dir with `REPOHUB_HOME`; override git with `REPOHUB_GIT`.

## Documentation map

| Doc | Contents |
|-----|----------|
| [docs/architecture.md](docs/architecture.md) | packages, data flow, threading rules |
| [docs/api.md](docs/api.md) | phone server endpoints + curl |
| [docs/decisions/git-engine.md](docs/decisions/git-engine.md) | why real git for writes, go-git for reads |
| [docs/git-cheatsheet.md](docs/git-cheatsheet.md) | the git commands RepoHub runs, and equivalents |
| [docs/go-git-notes.md](docs/go-git-notes.md) | go-git API quirks hit during development |
| [docs/wails3-notes.md](docs/wails3-notes.md) | Wails v3 (not v2) differences + build/dev flow |
| [docs/extending.md](docs/extending.md) | where to add features; interfaces left for you |
| [docs/todo.md](docs/todo.md) | small (≤30 min) improvement items |
