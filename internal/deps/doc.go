// Package deps detects dependency manifests in a repository and reads the
// declared versions: go.mod, package.json, build.gradle(.kts), Cargo.toml
// and requirements.txt. Detection is local file parsing only — no network,
// no tool execution — so it works fully offline.

package deps
