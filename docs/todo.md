# Todo — small items (each ≤ 30 minutes)

Honest backlog of gaps noticed while building. Pick any, do it, tick it.

## Correctness

- [ ] `gitcli`: add `_windows_test.go` asserting `HideWindow` on spawned
      proc attrs (needs a windows-only test file; compiles under
      `GOOS=windows go vet`).
- [ ] `stats`: cap `largestFiles` walk for repos with >50k files
      (currently walks everything once, then caches).
- [ ] `forksync.Compare`: cache ahead/behind per (repo, ref, FETCH_HEAD
      mtime) to skip `rev-list` on repeated dashboard loads.
- [ ] `tasks`: surface `run.err` tail (last 2 KB) in `GET /api/tasks/runs`
      so phone clients don't need `?log=1` for failures.
- [ ] `server`: add `GET /api/repos/{id}` detail endpoint (currently list
      only — curl users re-fetch stats client-side).
- [ ] `prs`: PR comments post-github-style `@user` — just validate UTF-8
      length (cap 64 KB) to keep SQLite rows small.

## UX

- [ ] Dashboard: show stale-scan badge when `lastScanAt` > 1 h (data
      already in `repos.Repo`).
- [ ] File viewer: horizontal scroll indicator + "copy path" button.
- [ ] Diff: unified → side-by-side toggle for files < 400 lines
      (spec calls for both; unified is done).
- [ ] Tasks: remember last selected repo per session (localStorage).
- [ ] Settings: "test git path" button running `git --version` via
      `gitcli` and showing the result inline.
- [ ] Updates inbox: badge count on the sidebar item (sum of behind).

## Build / packaging

- [ ] `Makefile` (or `build.ps1`) wrapping: pnpm build → go build both
      cmds → `GOOS=windows go build ./...` → tests.
- [ ] Icon: replace default wails icon (`application.Options` icon field)
      with `concepts/` brand mark.
- [ ] CI: after bootstrap workflows are deleted, add a plain
      `go vet + go test + GOOS=windows build` workflow with no network
      steps (vendor is committed).
- [ ] `pnpm build --watch` wired into `wails3 dev` docs (one-liner in
      wails3-notes).

## Nice-to-haves (still small)

- [ ] `repohub stats --watch` (2 s refresh loop for terminals).
- [ ] `gitcli.Runner` debug mode: `REPOHUB_GIT_TRACE=1` logs argv+ms to
      the task-log directory.
- [ ] Artifact download endpoint: support `Range` headers for resume.
- [ ] `deps`: parse `pubspec.yaml` (Flutter) — regex-level, ~20 lines.
- [ ] Settings export/import: dump settings JSON to a file (shareable
      between machines).
