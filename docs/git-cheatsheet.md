# Git cheatsheet — what RepoHub runs, and how to do it by hand

RepoHub never re-implements git. Every row is an actual invocation from
`internal/` (run it yourself in a repo to see the same output).

## Reading (RepoHub uses go-git instead — equivalent CLI)

| Screen | RepoHub (go-git) | CLI equivalent |
|--------|------------------|----------------|
| Commit list | `gitread.LogFrom` | `git log --oneline` |
| Branches | `gitread.Branches` | `git branch -v` |
| Working tree status | `gitread.Status` | `git status --porcelain=v1` |
| File tree | `gitread.Tree` | `git ls-tree -r HEAD` |
| File content | `gitread.FileContent` | `git show HEAD:path` |

## Mutations & diffs (real `git` binary via `internal/gitcli`)

| Feature | Command RepoHub runs |
|---------|----------------------|
| Working-tree diff | `git diff --no-color` (+ `--stat`) |
| Commit/branch range diff | `git diff --no-color A...B` (three-dot = merge-base) |
| Fetch all remotes | `git fetch <remote>` |
| Clone (phone server) | `git clone [--depth N] <url> <dest>` |
| PR merge preview | `git merge-tree --write-tree <base> <head>` — exit 0 clean; exit 1 + stage lines `100644 <oid> [123]\t<path>` = conflicts (git ≥ 2.38) |
| PR merge | `git checkout <base>` then `git merge --no-edit <compare>` |
| Ahead/behind | `git rev-list --left-right --count HEAD...<upstream>` (left = ahead) |
| Sync branch update | `git fetch <upstream> +refs/heads/<b>:refs/heads/repohub-sync/<b>` — fetches into a branch **without checking anything out** |
| Merge sync branch | `git merge repohub-sync/<b>` (only with a clean tree) |
| Conflict files | `git diff --name-only --diff-filter=U` |
| Abort merge | `git merge --abort` |
| Remote names | `git remote` |
| Tracking ref | `git symbolic-ref refs/remotes/<r>/HEAD` (fallback `git show-ref`) |
| `repohub fetch` guard | runs only when `netstate` says online |

## Handy manual equivalents

```sh
# What would RepoHub's PR preview say?
git merge-tree --write-tree main feature; echo "exit=$?"

# What's my fork behind by?
git fetch upstream
git rev-list --left-right --count main...upstream/main

# Update the sync branch the way RepoHub does (no checkout!):
git fetch upstream +refs/heads/main:refs/heads/repohub-sync/main

# Phone-style push into a working copy (what the server configures):
git -c http.receivepack=true -c receive.denyCurrentBranch=updateInstead \
    http-backend   # normally invoked by the server, not by hand

# Long paths on Windows (RepoHub doesn't set this for you):
git config --global core.longpaths true
```

## Windows notes

- RepoHub finds `git.exe`: `REPOHUB_GIT` → `PATH` →
  `C:\Program Files\Git\cmd` / `C:\Program Files (x86)\Git\cmd`.
- Child processes get `CREATE_NO_WINDOW` — no console flashes from the GUI.
- CRLF: RepoHub never rewrites line endings; diffs show what git shows.
- `GIT_TERMINAL_PROMPT=0` — credential prompts can never hang a background
  operation; fetch/push fails fast instead.
