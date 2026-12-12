# Wails v3 notes (from the cloned `wailsapp/wails` repo)

Reference clone used during development: `wails` master hosting the `v3/`
module (tags `v3.0.0`, `v3.1.0`; **v3 is not on a `v3` branch** — it is
the master default + the `v3/` subdirectory module). Examples live in
`v3/examples/`.

## v3 ≠ v2 — the differences that matter here

| Topic | v2 | v3 (what RepoHub uses) |
|-------|----|------------------------|
| Import path | `github.com/wailsapp/wails/v2` | `github.com/wailsapp/wails/v3/pkg/application` |
| App construction | `wails.Run(&options{})` | `app := application.New(application.Options{...})` then `app.Run()` |
| Services | `Bind(...)` | `Services: []application.Service{application.NewService(x)}` |
| Events | `runtime.EventsEmit` | `app.Event.Emit(...)` / `app.Event.On(...)` |
| Assets | `//go:embed dist` + `AssetServer` | `Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)}` |
| Windows | `OnStartup` etc. | window lifecycle via `app.Window.NewWithOptions(...)` |
| JS runtime import | `@wailsapp/runtime` (bundled) | served by the Go app at **`/wails/runtime.js`** |

## Bindings (JS ↔ Go)

- Generated JS lives under `assets/bindings/<module path>/…` (see
  `v3/examples/binding`). Calls are `Call.ByID(<fnv32a of FQN>, ...args)`.
- FQN = `packagePath.TypeName.MethodName`; ID = FNV-1a 32-bit of that
  (`internal/hash/fnv.go`), **unless** the app registers an explicit ID:

```go
application.RegisterBindingMethodID((*Hub).Dashboard, 1000)
```

  RepoHub registers explicit IDs for every Hub method so the hand-written
  bindings in `frontend/src/wails/hub.ts` never drift when names move.
- Regenerating real bindings (needs the wails3 CLI + network):

```sh
wails3 generate bindings -clean -noevents -d assets/bindings
```

## Dev & build flow

```sh
wails3 dev          # runs the vite dev server + go run; proxies /wails
wails3 build        # production: builds frontend, embeds, compiles
```

RepoHub without the wails3 CLI (fully offline):

```sh
cd frontend && pnpm build    # → cmd/repohub-gui/dist (embedded via //go:embed all:dist)
go build ./cmd/repohub-gui
```

- **Vite + runtime**: production bundles keep `import("/wails/runtime.js")`
  external (see `frontend/vite.config.ts`); in dev the Vite proxy sends
  `/wails` to the wails dev server (port 34115).
- **Build tag contract**: `cmd/repohub-gui` compiles with
  `//go:build windows || darwin || wailslinux`. Linux native needs
  webkit2gtk dev packages + `-tags wailslinux` (pkg-config required —
  **unverified here**; no apt access in the build sandbox). Cross-compile
  the Windows GUI anywhere: `GOOS=windows go build ./cmd/repohub-gui`
  (pure-Go backend, no cgo).
- Linux CLI/server build/test natively with no tags.

## Gotchas hit while integrating

1. `application.NewService` panics at startup if two services register the
   same FQN (one service per type).
2. `/wails/runtime.js` 404s if you serve your own static root without the
   wails handler — use `BundledAssetFileServer` for your assets and let
   wails handle `/wails/*`.
3. Services methods may take `context.Context` as first arg — the runtime
   injects it; JS callers do not pass it.
4. Errors returned by service methods arrive in JS as rejected promises
   with the Go error string.
