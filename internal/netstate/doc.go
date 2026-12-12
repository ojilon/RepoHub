// Package netstate reports whether the machine is online and whether the
// connection looks like Wi-Fi, cellular or ethernet — needed for the clone
// policy (Wi-Fi => full clone, cellular => --depth 1) and for deciding when
// network-only actions (fetch/pull/push) are available.
//
// Design notes:
//   - Interface classification is heuristic (adapter names differ per OS)
//     and can be overridden in settings later; it never blocks.
//   - "Online" is confirmed with a short TCP dial to a probe address
//     (default: github.com:443 — the host RepoHub actually talks to).
//   - Everything is cacheable: the UI shows lastCheckedAt and treats stale
//     values as stale, never as errors (offline is not an error).

package netstate
