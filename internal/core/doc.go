// Package core assembles the shared application services used by ALL
// entry points (repohub CLI, repohub serve, repohub-gui). It owns the
// database handle and constructs the package-level services; it contains
// no UI imports and no business logic of its own.

package core
