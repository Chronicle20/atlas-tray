//go:build production

package main

import (
	"io"
	"log"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Production-specific optimizations
func init() {
	// Disable debug logging in production builds
	log.SetOutput(io.Discard)
}

// createAppWithBuildOptions creates the application with production-specific settings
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
		// Production-specific optimizations
		Logger: productionLogger(appService),
	})

	return app
}

// productionLogger returns nil - which Wails resolves to a logger over
// io.Discard (application.go:64) - unless the debug console is enabled, in
// which case Wails' own diagnostics go to the console alongside ours. Wails
// logs the failures inside its startup that this application cannot otherwise
// observe; discarding them unconditionally is what made the first tray crash a
// silent exit.
func productionLogger(appService *App) *slog.Logger {
	if !appService.settingsManager.GetDebugConsole() {
		return nil
	}

	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
