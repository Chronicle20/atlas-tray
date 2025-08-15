//go:build production

package main

import (
	"io"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Production-specific optimizations
func init() {
	// Disable debug logging in production builds
	log.SetOutput(io.Discard)
}

// createAppWithBuildOptions creates the application with production-specific settings
func createAppWithBuildOptions(appService *App) *application.App {
	app := application.New(application.Options{
		Name:        "MapleStory Launcher",
		Description: "A desktop application for managing multiple MapleStory installations through a unified tray interface",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// Production-specific optimizations
		Logger: nil, // Disable debug logging
	})

	return app
}
