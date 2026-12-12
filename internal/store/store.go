// Package store owns the SQLite database (pure-Go driver, no cgo) used to
// cache repository stats, store local pull requests, task runs, settings and
// the updates-inbox state. Schema changes go through versioned migrations in
// Migrate().
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// DB wraps the connection pool.
type DB struct {
	sql *sql.DB
}

// Open opens (creating if needed) the database at path.
func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// modernc sqlite: a single writer; keep it simple and safe.
	db.SetMaxOpenConns(1)
	s := &DB{sql: db}
	if err := s.Migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// SQL exposes the raw handle for package-level queries.
func (d *DB) SQL() *sql.DB { return d.sql }

// Close closes the database.
func (d *DB) Close() error { return d.sql.Close() }

var migrations = []string{
	// v1: core tables (repos registry, settings).
	`
	CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL);
	CREATE TABLE IF NOT EXISTS settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS repos (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		path        TEXT NOT NULL UNIQUE,
		name        TEXT NOT NULL,
		kind        TEXT NOT NULL DEFAULT 'personal', -- personal | fork | reference
		tags        TEXT NOT NULL DEFAULT '',
		upstream    TEXT NOT NULL DEFAULT '',
		remote_url  TEXT NOT NULL DEFAULT '',
		added_at    TEXT NOT NULL DEFAULT (datetime('now')),
		last_scan_at TEXT,
		archived    INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS repo_stats (
		repo_id     INTEGER PRIMARY KEY,
		computed_at TEXT NOT NULL,
		data        TEXT NOT NULL -- JSON blob of stats snapshot
	);
	`,
	// v2: local pull requests + comments.
	`
	CREATE TABLE IF NOT EXISTS prs (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		repo_id      INTEGER NOT NULL,
		base         TEXT NOT NULL,
		compare      TEXT NOT NULL,
		title        TEXT NOT NULL,
		notes        TEXT NOT NULL DEFAULT '',
		status       TEXT NOT NULL DEFAULT 'open',
		merge_commit TEXT NOT NULL DEFAULT '',
		created_at   TEXT NOT NULL,
		updated_at   TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_prs_repo ON prs(repo_id);
	CREATE TABLE IF NOT EXISTS pr_comments (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		pr_id      INTEGER NOT NULL,
		body       TEXT NOT NULL,
		author     TEXT NOT NULL DEFAULT 'local',
		created_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_comments_pr ON pr_comments(pr_id);
	`,
}

// Migrate applies pending schema migrations.
func (d *DB) Migrate() error {
	if _, err := d.sql.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("schema_version: %w", err)
	}
	var current int
	err := d.sql.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current)
	if err != nil {
		return err
	}
	for i := current; i < len(migrations); i++ {
		tx, err := d.sql.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(version) VALUES (?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
