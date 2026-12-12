// Package repos is the repository registry: it tracks every repository the
// owner works with — added from any path, found by folder scans, moved or
// re-tagged — in SQLite. It never touches repository contents itself; reads
// go through internal/gitread, mutations of the registry rows happen here.

package repos
