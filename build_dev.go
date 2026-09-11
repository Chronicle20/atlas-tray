//go:build !production

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// createAppWithBuildOptions creates the application with development-specific settings
func createAppWithBuildOptions(appService *App, gate *minimizeGate) *application.App {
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
		Windows: windowsAppOptions(gate),
		// Development-specific options enable more debugging
		// (Keep default logger and other debugging features enabled)
	})

	return app
}
