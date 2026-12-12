// Package gitread performs READ-only repository operations using go-git
// (no shelling out): log, branches, tree, status, blobs and refs. Writes and
// network operations (merge, rebase, fetch, pull, push, clone, diff) go
// through internal/gitcli instead — see docs/decisions/git-engine.md.

package gitread
