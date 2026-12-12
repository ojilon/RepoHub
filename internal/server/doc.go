// Package server is the phone scaffold: a token-authenticated HTTP server
// that lets a phone on the same LAN browse repositories, clone/pull/push
// over git smart-HTTP (via `git http-backend`), create/list local PRs and
// run/list tasks. It is intentionally thin — every endpoint delegates to
// the core packages. There is no phone UI; docs/api.md documents curl.

package server
