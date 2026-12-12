# Decision: git engine (spike)

**Status:** accepted · **Date:** 2026-12-12

## Context

RepoHub needs both read operations (log, branches, tree, status, blobs, refs)
and write/network operations (merge, rebase, fetch, pull, push, clone, diff
generation, conflict handling). The stack pins **go-git** for reads and the
**real `git` binary** for everything else. This doc records the spike that
validated the split.

## Spike performed

Two packages were built against real temporary git repositories (no mocks),
see `internal/gitcli/gitcli_test.go` and `internal/gitread/gitread_test.go`:

1. **gitcli** — shell out via `os/exec`: `git init -b main`, config, add,
   commit, `rev-parse`, failing-command error capture (stderr embedded in the
   Go error), context cancellation, working-directory switching.
2. **gitread** — go-git `v5.19.2`: open (DetectDotGit), `Head`, log walk,
   branches with recency sort, status cross-checked file-by-file against
   `git status --porcelain`, tree listings (root + subdir), blob contents at
   `HEAD` and `HEAD~1`, non-repo rejection, plus a cross-check of `Log()`
   against `git log --format=%H` on this repository itself.

Reference clones used: `go-git/go-git` (v5.19.2 tag; note `main` is already
the unreleased **v6**), `git/git` (for `git http-backend` / protocol
behaviour), `golang/go` (general reference), `wailsapp/wails` (v3.0.0 tag).

## Findings

| Topic | Result |
|---|---|
| go-git reads (log/branches/tree/status/blobs) | Fast, correct, no subprocess overhead. Works offline with zero configuration. |
| Shallow clones | **go-git's `Log()` iterator fails with `object not found` at the shallow boundary.** go-git only understands `.git/shallow` for the fetch protocol. RepoHub therefore walks commits itself (max-heap by committer date) and treats commits listed in `.git/shallow` as roots. Verified on this sandbox repo, which is a shallow clone. |
| Status semantics | go-git reports untracked files in *both* the index and worktree columns (`??`), unlike git porcelain where the index column is blank. Normalised in `gitread.Status()`. |
| Merge / rebase / fetch / pull / push / clone | Not implemented by go-git in a way we trust for conflict handling; go-git's merge is partial and rebase is missing. Must use the real binary. |
| Diffs | `git diff` (unified/side-by-side data, `--stat`, `--cached`, `A...B`) is the reference behaviour users expect, including rename detection and conflict markers. go-git can diff trees but normalising its output to match git exactly is wasted effort. |
| Ahead/behind | `git rev-list --left-right --count A...B` — one command, exact, also works for merge-base questions. go-git has no merge-base helper in v5. |
| Windows | `git.exe` discovery: PATH → settings override (`REPOHUB_GIT`) → standard install dirs. Child processes get `CREATE_NO_WINDOW` (`internal/gitcli/proc_windows.go`) so the GUI never flashes a console. `GIT_TERMINAL_PROMPT=0` everywhere: an offline app must never hang on a credential prompt. |
| Process environment | Inherited `GIT_DIR`/`GIT_WORK_TREE`/`GIT_INDEX_FILE` are stripped (an inherited value from another repo hijacks commands; an empty value breaks `git init`). |
| Error quality | git's stderr is embedded in the returned Go error, which the UI surfaces verbatim (see `TestOutputAndErrors`). |

## Decision

* **`internal/gitread`** — go-git only, read-only: log, branches, status,
  tree, file content, remotes. Shallow-aware custom log walk.
* **`internal/gitcli`** — the single place that executes the real `git`
  binary: init/add/commit/stage, merge, rebase, fetch, pull, push, clone,
  diff (all variants), `rev-list --left-right --count`, conflict-driven
  operations (`checkout --merge`, `add`, `am --continue` style flows),
  `git http-backend` for the phone server.
* Higher-level packages (repos, stats, forkinx, prs) compose the two; they
  never import `os/exec` directly.

## Consequences

* The `git` binary becomes a runtime dependency (already true for any git
  user; discovered at startup, configurable in Settings).
* go-git is pinned at **v5.19.2** (same line wails v3.0.0 depends on);
  v6 is unreleased — revisit on upgrade.
* Read paths never prompt and never touch the network, which keeps the UI
  responsive and fully offline-capable.
