// Package stats computes repository statistics for the dashboard and repo
// views: languages by extension (linguist-like map), size on disk, branch
// recency, uncommitted state and ahead/behind vs upstream. Results are
// cached in SQLite (repo_stats) because the owner's machine is slow —
// scans are lazy and never block the UI thread.

package stats
