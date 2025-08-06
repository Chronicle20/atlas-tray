//go:build wails

package main

import (
	"context"
	"embed"

	"atlas-tray/internal/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed frontend/dist/*
var assets embed.FS

func main() {
	// Create app with assets
	app := application.New(application.Options{
		Name: "MapleStory Launcher",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	// Create our application instance first to load settings
	appInstance := NewApp()

	// Initialize app configuration early to get settings
	appInstance.Initialize()

	// Create window with proper Wails v3 API
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "MapleStory Launcher",
		Width:  1024,
		Height: 768,
	})

	// Restore window position and size from settings
	settings := appInstance.GetSettings()
	if settings != nil && settings.Window.Width > 0 && settings.Window.Height > 0 {
		window.SetSize(settings.Window.Width, settings.Window.Height)
		window.SetPosition(settings.Window.X, settings.Window.Y)
	} else {
		// Fallback to default size
		window.SetSize(1024, 768)
	}

	// Set up window event handlers with correct Wails v3 API
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		// Save current window state before closing/hiding
		x, y := window.Position()
		width, height := window.Size()
		appInstance.UpdateWindowState(x, y, width, height)

		settings := appInstance.GetSettings()
		if settings != nil && settings.MinimizeToTrayOnClose {
			window.Hide()
			e.Cancel() // Prevent actual closing
		} else {
			app.Quit()
		}
	})

	// Set context for runtime operations
	appInstance.SetContext(context.Background())

	// Register our app instance as a service
	app.RegisterService(application.NewService(appInstance))

	// Initialize system tray with proper error handling
	if systemTray := app.SystemTray.New(); systemTray != nil {
		// Create system tray menu
		menu := app.NewMenu()
		menu.Add("Open Launcher").OnClick(func(ctx *application.Context) {
			window.Show()
			window.Focus()
		})
		menu.AddSeparator()
		menu.Add("Exit").OnClick(func(ctx *application.Context) {
			app.Quit()
		})
		systemTray.SetMenu(menu)
		systemTray.SetTooltip("MapleStory Launcher")

		// Set icon - with proper error handling
		trayManager := tray.New(app, window)
		trayManager.SetIcon(systemTray)

		// Handle system tray click to toggle window
		systemTray.OnClick(func() {
			if window.IsVisible() {
				window.Hide()
			} else {
				window.Show()
				window.Focus()
			}
		})
	}

	app.Run()
}
