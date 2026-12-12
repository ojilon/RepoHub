package settings

import (
	"path/filepath"
	"testing"

	"github.com/ojilon/RepoHub/internal/store"
)

func newSettings(t *testing.T) *Settings {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db)
}

func TestDefaults(t *testing.T) {
	s := newSettings(t)
	if folders := s.ScanFolders(); folders != nil && len(folders) != 0 {
		t.Fatalf("scan folders default = %v", folders)
	}
	if s.GitPath() != "" || s.GhPath() != "" || s.GradlePath() != "" {
		t.Fatal("tool paths default to empty (auto-discover)")
	}
	p := s.CloneDepthPolicy()
	if p.WifiDepth != 0 || p.CellularDepth != 1 {
		t.Fatalf("policy = %+v", p)
	}
	if s.AutoSync() {
		t.Fatal("auto sync default off")
	}
	if s.ServerBind() != "0.0.0.0:8377" {
		t.Fatalf("bind = %q", s.ServerBind())
	}
	if s.Theme() != "dark" {
		t.Fatalf("theme = %q", s.Theme())
	}
}

func TestRoundTrip(t *testing.T) {
	s := newSettings(t)

	if err := s.SetScanFolders([]string{`C:\code`, "/home/u/src"}); err != nil {
		t.Fatal(err)
	}
	got := s.ScanFolders()
	if len(got) != 2 || got[0] != `C:\code` || got[1] != "/home/u/src" {
		t.Fatalf("folders = %v", got)
	}

	if err := s.SetGitPath(`C:\Program Files\Git\cmd\git.exe`); err != nil {
		t.Fatal(err)
	}
	if s.GitPath() != `C:\Program Files\Git\cmd\git.exe` {
		t.Fatalf("git path = %q", s.GitPath())
	}

	if err := s.SetCloneDepthPolicy(ClonePolicy{WifiDepth: 0, CellularDepth: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAutoSync(true); err != nil {
		t.Fatal(err)
	}
	if !s.AutoSync() {
		t.Fatal("auto sync round-trip failed")
	}

	if err := s.SetServerBind("0.0.0.0:9000"); err != nil {
		t.Fatal(err)
	}
	if s.ServerBind() != "0.0.0.0:9000" {
		t.Fatalf("bind = %q", s.ServerBind())
	}

	if err := s.SetCustomCommands(map[string]string{"release": "gradle release"}); err != nil {
		t.Fatal(err)
	}
	if s.CustomCommands()["release"] != "gradle release" {
		t.Fatalf("commands = %v", s.CustomCommands())
	}
}
