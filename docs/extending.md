# Extending RepoHub

The core is deliberately small and UI-free. This file maps the seams
left open for you (or future sessions) and the rules for adding to them.

## Ground rules

1. New capability = new method on `internal/*` package **with tests**
   using real temp git repos (no mocks) — match existing test style.
2. Expose it to the UI by adding a thin method on `Hub`
   (`cmd/repohub-gui/hub.go`) + `application.RegisterBindingMethodID`
   with a fresh ID (1035+) + an entry in `frontend/src/wails/hub.ts`.
3. Keep `internal/` free of UI imports; keep `os/exec` inside
   `gitcli` (git), `tasks` (owner commands), `ghbridge` (gh) or
   `server` (http-backend).
4. Offline first: anything network-touching must consult
   `netstate.Monitor.Check` and fail soft with the last-checked time.

## Deliberate extension points

| Seam | Shape | Use for |
|------|-------|---------|
| `netstate.Prober` | `Probe(ctx, addr) error` | custom connectivity checks (HTTP probe, captive-portal detection) |
| `gitcli.Runner` | struct with `Output/Run/OutputAllowFail` | wrapping git with tracing, `GIT_SSH_COMMAND`, proxies |
| `settings` key/value | `Get/Set` + typed helpers | new preferences without migrations (JSON values) |
| `store` migrations | append a `migrations[n]` SQL block in `store.go` | new tables/columns — never edit applied migrations |
| `deps` manifests | add a branch in `deps.Scan`'s walker | new ecosystems (pipfile, pubspec, …) |
| `tasks.Def` | repohub.toml schema | new task fields (e.g. `timeout`), keep backward compatible |
| `server` routes | `Server.Handler()` mux | new JSON endpoints; document in `docs/api.md` with curl |
| `prs` statuses | strings `open/closed/merged` | extra states only if the UI learns them |
| `forksync` sync branch | fixed `repohub-sync/<base>` namespace | parallel sync strategies (rebase-based) |
| `ghbridge.Run` | passthrough argv | build GitHub-ish features **without** RepoHub holding tokens |

## Things intentionally NOT built (do not add without asking)

GitHub auth · issues · wikis · notifications · cloud sync · plugins ·
phone UI. The extension points above exist so these can be layered later
(e.g. `ghbridge` already runs `gh api` for you).

## Frontend conventions

- Screens live in `frontend/src/screens/*.tsx`, one file per concept
  screen in `concepts/`.
- Shared UI: `components.tsx` (Card, Badge, Btn, DiffView, formatters).
- Navigation is hash-based (`#/repo/1/tree`); add routes in `App.tsx`.
- Styling: Tailwind v4 utility classes, zinc dark palette, semantic
  colors (emerald ok / amber warn / red fail / sky info) — match the
  design tokens in `concepts/repohub-design-spec.md`.

## Testing checklist for a new feature

```sh
go vet ./... && go build ./... && GOOS=windows go build ./...
go test ./internal/... -count=1
cd frontend && pnpm build
```
