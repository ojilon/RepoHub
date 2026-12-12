// Package prs stores LOCAL pull requests in SQLite: base and compare
// branch, title, markdown notes, comments and status. Nothing here ever
// talks to GitHub — a RepoHub PR is an app-local review object. Merging is
// a plain local `git merge` through internal/gitcli (see the design spec:
// "Local pull requests" interaction rules).

package prs
