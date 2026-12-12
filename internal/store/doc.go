// Package store owns the SQLite database (pure-Go driver, no cgo) used to
// cache repository stats, store local pull requests, task runs, settings and
// the updates-inbox state. Schema changes go through versioned migrations in
// Migrate().

package store
