// Package settings stores user preferences (scan folders, external tool
// paths, connection policy, phone-server options) as JSON values in the
// settings table of the SQLite database. All access is offline-first: reads
// never touch the network.

package settings
