package main

import (
	"context"
	"embed"

	"atlas-tray/internal/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Create app
	app := application.New(application.Options{
		Name: "MapleStory Launcher",
	})

	// Create window
	window := app.NewWebviewWindow()
	window.SetTitle("MapleStory Launcher")
	window.SetSize(1024, 768)
	window.SetURL("/")
	window.SetAssets(assets)

	// Create our application instance
	appInstance := NewApp()

	// Set up window event handlers
	window.On(application.WindowEventBeforeClose, func(ctx context.Context) {
		settings := appInstance.GetSettings()
		if settings.MinimizeToTrayOnClose {
			window.Hide()
		} else {
			app.Quit()
		}
	})

	// Bind our app instance to the window
	window.RegisterService("app", appInstance)

	// Initialize system tray
	trayManager := tray.New(app, window)
	if err := trayManager.Initialize(); err != nil {
		println("Failed to initialize system tray:", err.Error())
	}

	// Initialize app configuration after window is created
	appInstance.Initialize()

	// Run the app
	app.Run()
}
