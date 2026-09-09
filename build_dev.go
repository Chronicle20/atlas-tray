//go:build !production

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// createAppWithBuildOptions creates the application with development-specific settings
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
		// This is the Windows counterpart of the Mac option above, and it is the
		// one that matters for our only target platform. Without it,
		// unregisterWindow (application_windows.go:341) posts a quit message as
		// soon as the last window closes, so closing the launcher window would
		// exit the process instead of leaving it running in the tray.
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		// Development-specific options enable more debugging
		// (Keep default logger and other debugging features enabled)
	})

	return app
}
