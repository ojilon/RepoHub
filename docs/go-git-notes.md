# go-git notes (pinned `v5.19.2`)

RepoHub uses go-git **only for reads** (see
`docs/decisions/git-engine.md`). Notes from integrating it — check these
before fighting the API.

## Version pinning

- `main` (v6-era) API differs from the pinned `v5.19.2` — when in doubt:
  `git show v5.19.2:<path>` in the reference clone, not `main`.
- Module path stays `github.com/go-git/go-git/v5` even at tag `v5.19.2`.

## API facts that matter here

| Need | API |
|------|-----|
| Open | `git.PlainOpen(path)` (via `gitread.Open`) — no dotgit surprises |
| Log | `repo.Log(&git.LogOptions{From: hash})` + custom walk (below) |
| Branches | `repo.Branches()` → iterate, `refs.Hash()` for tip |
| Status | `repo.Status()` → `Worktree.Status()` semantics: `Staged`, `Modified`, `Untracked`, `Clean` — constants are on the root `git` package (`git.Unmodified`, `git.Untracked`), **not** on `object` |
| Tree walk | entry types are unexported (`tree.Tree(path)` returns entries via exported `FileEntry`-style accessors — in v5: `tree.Files()` / explicit `Filesystem` access; RepoHub normalizes to its own `FileNode`) |
| File content | commit object → `c.File(path)` → `f.Reader()` |
| Resolve ref | `repo.ResolveRevision(plumbing.Revision("HEAD"))` |

## Pitfalls hit in development

1. **Shallow clones kill naive `Log()`.** Walking parents past the shallow
   boundary returns an error. `gitread.LogFrom` uses a **commit heap**
   (priority queue by committer time) and skips missing parents
   (`Storer.Shallow()`) instead of failing.
2. **`object.Commit.Hash` is `plumbing.Hash`** — convert with `.String()`;
   never compare as raw strings without `String()`.
3. **No merge-base / ahead-behind in go-git** — use
   `git rev-list --left-right --count` through `gitcli`
   (`forksync.Compare`).
4. **Status casing**: `worktree.Status()` returns codes like
   `git.Unmodified`; stringifying the `StatusCode` directly gave
   `"Untracked"` vs `"untracked"` mismatches — normalize in one place
   (`gitread.Status`).
5. **Untracked vs staged**: an untracked file must not count as "staged";
   only count `Staging != git.Unmodified && Staging != git.Untracked`.
6. **Performance**: `Log()` materializes via the heap — bounded by the
   `limit` argument everywhere (screens ask for ≤ 500).
7. go-git never needs the `git` binary or network for RepoHub's read
   paths — fully offline, no `GIT_*` env needed.

## When to prefer the binary anyway

Anything transactional or ref-updating (fetch, push, merge, rebase,
clone, diff with rename detection, merge-tree) is gitcli. If you add a
feature that *writes* refs or the index, do not reach for go-git.
