// Package forkinx implements fork synchronisation: comparing a fork
// against its upstream remote, fetching incoming commits, maintaining a
// dedicated sync branch, and merging it on explicit action.
//
// Safety rules (from the design spec):
//   - Never touch the user's working branches without explicit action —
//     the sync branch (repohub-sync/<base>) is updated with a fetch
//     refspec, which never checks anything out.
//   - Sync is disabled while the working tree has local edits; the reason
//     names the blocking files.
//   - All comparisons work offline against the last fetched remote-tracking
//     refs; only Fetch needs the network.

package forkinx
