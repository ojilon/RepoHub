//go:build windows || darwin || wailslinux

// Command repohub-gui is the Wails v3 desktop application. It shares the
// whole core (internal/...) with the repohub CLI and repohub serve; this
// file only wires services into the Wails application and creates the
// main window.
//
// Build tags: on Windows/macOS this always builds. On Linux the webview
// needs webkit2gtk via pkg-config; plain `go build ./...` therefore skips
// this package, and Linux desktop builds opt in with `-tags wailslinux`
// after installing webkit2gtk (see README).
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:dist
var assets embed.FS

func main() {
	hub := newHub()

	app := application.New(application.Options{
		Name:        "RepoHub",
		Description: "Local-first GitHub-like repository manager",
		Services: []application.Service{
			application.NewService(hub),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "RepoHub",
		Width:  1280,
		Height: 800,
		URL:    "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
