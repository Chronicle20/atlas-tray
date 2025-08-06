//go:build wails

package main

import (
	"context"
	"embed"

	"atlas-tray/internal/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed frontend/dist/*
var assets embed.FS

func main() {
	// Create app
	app := application.New(application.Options{
		Name: "MapleStory Launcher",
	})

	// Create our application instance first to load settings
	appInstance := NewApp()

	// Initialize app configuration early to get settings
	appInstance.Initialize()

	// Create window
	window := app.NewWebviewWindow()
	window.SetTitle("MapleStory Launcher")
	window.SetURL("/")
	window.SetAssets(assets)

	// Restore window position and size from settings
	settings := appInstance.GetSettings()
	if settings != nil && settings.Window.Width > 0 && settings.Window.Height > 0 {
		window.SetSize(settings.Window.Width, settings.Window.Height)
		window.SetPosition(settings.Window.X, settings.Window.Y)
	} else {
		// Fallback to default size
		window.SetSize(1024, 768)
	}

	// Set up window event handlers
	window.On(application.WindowEventBeforeClose, func(ctx context.Context) {
		// Save current window state before closing/hiding
		pos := window.GetPosition()
		size := window.GetSize()
		appInstance.UpdateWindowState(pos.X, pos.Y, size.Width, size.Height)

		settings := appInstance.GetSettings()
		if settings != nil && settings.MinimizeToTrayOnClose {
			window.Hide()
		} else {
			app.Quit()
		}
	})

	// Handle window resize and move events to save state
	window.On(application.WindowEventResized, func(ctx context.Context) {
		pos := window.GetPosition()
		size := window.GetSize()
		appInstance.UpdateWindowState(pos.X, pos.Y, size.Width, size.Height)
	})

	window.On(application.WindowEventMoved, func(ctx context.Context) {
		pos := window.GetPosition()
		size := window.GetSize()
		appInstance.UpdateWindowState(pos.X, pos.Y, size.Width, size.Height)
	})

	// Set context for runtime operations
	appInstance.SetContext(context.Background())

	// Bind our app instance to the window
	window.RegisterService("app", appInstance)

	// Initialize system tray
	trayManager := tray.New(app, window)
	if err := trayManager.Initialize(); err != nil {
		println("Failed to initialize system tray:", err.Error())
	}

	// Run the app
	app.Run()
}
