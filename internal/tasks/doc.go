// Package tasks is RepoHub's local CI: it runs owner-configured commands
// (from repohub.toml in the repository) as background processes, captures
// their logs, and reports artifacts. It DELEGATES — RepoHub never builds
// anything itself; it runs gradle/gradlew/make/whatever the owner wrote.
// This is independent of .github workflows (which never run offline).

package tasks
