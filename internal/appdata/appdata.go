// Package appdata resolves per-user application directories cross-platform
// (Windows: %APPDATA%\RepoHub, Linux: ~/.local/share/RepoHub,
// macOS: ~/Library/Application Support/RepoHub). It also exposes the
// environment override REPOHUB_HOME for tests and portable installs.
package appdata

import (
	"os"
	"path/filepath"
	"runtime"
)

// Dir returns the RepoHub application data directory, creating it if needed.
func Dir() (string, error) {
	if h := os.Getenv("REPOHUB_HOME"); h != "" {
		return ensure(h)
	}
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("APPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
		return ensure(filepath.Join(base, "RepoHub"))
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return ensure(filepath.Join(home, "Library", "Application Support", "RepoHub"))
	default:
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return ensure(filepath.Join(x, "RepoHub"))
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return ensure(filepath.Join(home, ".local", "share", "RepoHub"))
	}
}

// DBPath returns the default path of the SQLite database.
func DBPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "repohub.db"), nil
}

func ensure(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}
