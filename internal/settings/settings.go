// Package settings stores user preferences (scan folders, external tool
// paths, connection policy, phone-server options) as JSON values in the
// settings table of the SQLite database. All access is offline-first: reads
// never touch the network.
package settings

import (
	"encoding/json"
	"strconv"

	"github.com/ojilon/RepoHub/internal/store"
)

// Settings is a typed view over the settings table.
type Settings struct {
	db *store.DB
}

// New wraps a database handle.
func New(db *store.DB) *Settings { return &Settings{db: db} }

// Get raw string setting.
func (s *Settings) Get(key string) (string, bool) {
	var v string
	err := s.db.SQL().QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return "", false
	}
	return v, true
}

// Set raw string setting.
func (s *Settings) Set(key, value string) error {
	_, err := s.db.SQL().Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Settings) getJSON(key string, out any) {
	if v, ok := s.Get(key); ok && v != "" {
		_ = json.Unmarshal([]byte(v), out)
	}
}

func (s *Settings) setJSON(key string, val any) error {
	b, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.Set(key, string(b))
}

// --- scan folders ---

// ScanFolders returns folders that are searched for repositories.
func (s *Settings) ScanFolders() []string {
	var out []string
	s.getJSON("scan_folders", &out)
	return out
}

// SetScanFolders replaces the scan folder list.
func (s *Settings) SetScanFolders(folders []string) error {
	if folders == nil {
		folders = []string{}
	}
	return s.setJSON("scan_folders", folders)
}

// --- external tool paths (empty = auto-discover) ---

// GitPath returns the configured git executable path ("" = discover).
func (s *Settings) GitPath() string { v, _ := s.Get("tool_git"); return v }

// SetGitPath stores the git executable path.
func (s *Settings) SetGitPath(p string) error { return s.Set("tool_git", p) }

// GhPath returns the configured gh executable path ("" = discover).
func (s *Settings) GhPath() string { v, _ := s.Get("tool_gh"); return v }

// SetGhPath stores the gh executable path.
func (s *Settings) SetGhPath(p string) error { return s.Set("tool_gh", p) }

// GradlePath returns the configured gradle executable path ("" = discover).
func (s *Settings) GradlePath() string { v, _ := s.Get("tool_gradle"); return v }

// SetGradlePath stores the gradle executable path.
func (s *Settings) SetGradlePath(p string) error { return s.Set("tool_gradle", p) }

// --- connection policy ---

// ClonePolicy describes clone depth per connection type. Depth 0 = full
// clone. The netstate package reports the connection type; the phone server
// and clone dialogs consult this policy.
type ClonePolicy struct {
	WifiDepth     int `json:"wifiDepth"`     // 0 = full
	CellularDepth int `json:"cellularDepth"` // 1 = --depth 1
}

// CloneDepthPolicy returns the connection->depth policy (defaults applied).
func (s *Settings) CloneDepthPolicy() ClonePolicy {
	p := ClonePolicy{WifiDepth: 0, CellularDepth: 1}
	s.getJSON("clone_policy", &p)
	return p
}

// SetCloneDepthPolicy stores the connection->depth policy.
func (s *Settings) SetCloneDepthPolicy(p ClonePolicy) error {
	return s.setJSON("clone_policy", p)
}

// --- misc ---

// AutoSync reports whether fork auto-sync after fetch is enabled.
func (s *Settings) AutoSync() bool {
	v, ok := s.Get("auto_sync")
	return ok && v == "true"
}

// SetAutoSync stores the fork auto-sync flag.
func (s *Settings) SetAutoSync(on bool) error {
	return s.Set("auto_sync", strconv.FormatBool(on))
}

// ServerBind returns the phone-server bind address (default 0.0.0.0:PORT).
func (s *Settings) ServerBind() string {
	if v, ok := s.Get("server_bind"); ok && v != "" {
		return v
	}
	return "0.0.0.0:8377"
}

// SetServerBind stores the phone-server bind address.
func (s *Settings) SetServerBind(addr string) error { return s.Set("server_bind", addr) }

// Theme returns the UI theme ("dark" default, "light").
func (s *Settings) Theme() string {
	if v, ok := s.Get("theme"); ok && v != "" {
		return v
	}
	return "dark"
}

// SetTheme stores the UI theme.
func (s *Settings) SetTheme(t string) error { return s.Set("theme", t) }

// CustomCommands returns user-defined custom commands (JSON map).
func (s *Settings) CustomCommands() map[string]string {
	out := map[string]string{}
	s.getJSON("custom_commands", &out)
	return out
}

// SetCustomCommands stores user-defined custom commands.
func (s *Settings) SetCustomCommands(m map[string]string) error {
	return s.setJSON("custom_commands", m)
}
