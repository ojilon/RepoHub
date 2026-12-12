// Package appdata resolves per-user application directories cross-platform
// (Windows: %APPDATA%\RepoHub, Linux: ~/.local/share/RepoHub,
// macOS: ~/Library/Application Support/RepoHub). It also exposes the
// environment override REPOHUB_HOME for tests and portable installs.

package appdata
