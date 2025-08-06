//go:build wails

package main

import (
	"context"
	"embed"
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed frontend/dist/*
var assets embed.FS

func main() {
	// Create our application instance first to load settings
	appInstance := NewApp()

	// Initialize app configuration early to get settings
	appInstance.Initialize()

	// Set context for runtime operations early
	ctx := context.Background()
	appInstance.SetContext(ctx)

	// Create app with assets
	app := application.New(application.Options{
		Name: "MapleStory Launcher",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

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

	// Register the service AFTER window is created
	fmt.Printf("Registering service...\n")
	service := application.NewService(appInstance)
	fmt.Printf("Service created: %v\n", service)
	app.RegisterService(service)
	fmt.Printf("Service registered successfully\n")

	// Start the app first, then initialize system tray after the main loop starts
	go func() {
		// Delay system tray creation until after app is fully initialized
		// This prevents early initialization panics
		<-time.After(100 * time.Millisecond)
		
		// Initialize system tray with proper error handling and recovery
		defer func() {
			if r := recover(); r != nil {
				// If system tray fails, continue without it
				// This prevents the entire application from crashing
				fmt.Printf("System tray initialization failed, continuing without tray: %v\n", r)
			}
		}()
		
		// Try to create system tray safely
		systemTray, err := func() (tray *application.SystemTray, err error) {
			defer func() {
				if r := recover(); r != nil {
					// Convert panic to error
					tray = nil
					err = fmt.Errorf("system tray creation failed: %v", r)
				}
			}()
			
			tray = app.SystemTray.New()
			if tray == nil {
				return nil, fmt.Errorf("failed to create system tray")
			}
			return tray, nil
		}()
		
		if err == nil && systemTray != nil {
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
			
			// Set menu and tooltip with error recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						// Ignore menu/tooltip setting errors
					}
				}()
				systemTray.SetMenu(menu)
				systemTray.SetTooltip("MapleStory Launcher")
			}()

			// Skip setting icon to avoid nil pointer panic
			// The system tray will work without a custom icon
			// trayManager := tray.New(app, window)
			// trayManager.SetIcon(systemTray)

			// Handle system tray click to toggle window with error recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						// Ignore click handler errors
					}
				}()
				systemTray.OnClick(func() {
					if window.IsVisible() {
						window.Hide()
					} else {
						window.Show()
						window.Focus()
					}
				})
			}()
		}
	}()

	app.Run()
}
