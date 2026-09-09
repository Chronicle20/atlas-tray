package main

import (
	"log"

	"github.com/Chronicle20/atlas-tray/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Build-time variables set by ldflags
var (
	version   = "dev"
	buildDate = "unknown"
)

// main function serves as the application's entry point. It initializes the MapleStory Launcher application,
// creates the main window, and runs the application. It handles any errors that might occur during startup.
func main() {

	// Create the app service instance first so we can reference it
	appService := NewApp()

	// Load settings early to get window state for initial window creation
	if err := appService.settingsManager.Load(); err != nil {
		log.Printf("Warning: Failed to load settings for window state, using defaults: %v", err)
	}

	// Get saved window state
	windowState := appService.settingsManager.GetWindowState()

	// Create a new Wails application by providing the necessary options.
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Services' contains the main application service.
	// 'Mac' options tailor the application when running an macOS.
	app := createAppWithBuildOptions(appService)

	// Create a new window with the necessary options using saved window state.
	// 'Title' is the title of the window.
	// 'Mac' options tailor the window when running on macOS.
	// 'BackgroundColour' is the background colour of the window.
	// 'URL' is the URL that will be loaded into the webview.
	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "MapleStory Launcher",
		Width:  windowState.Width,
		Height: windowState.Height,
		X:      windowState.X,
		Y:      windowState.Y,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	// Note: Window close handling will be implemented via frontend event listener
	// calling the HandleWindowClose service method. With
	// Windows.DisableQuitOnLastWindowClosed set to true, the app continues
	// running in the background when the window is closed.

	// Initialize system tray manager
	trayManager := tray.NewTrayManager(app, mainWindow)
	trayErr := trayManager.Initialize()
	if trayErr != nil {
		log.Printf("Warning: Failed to initialize system tray: %v", trayErr)
	}

	// Decide window visibility only once the application is actually running.
	//
	// WebviewWindow.Show returns early while globalApplication.impl is nil
	// (webview_window.go:455), so calling it before app.Run() silently does
	// nothing. Both branches below used to run before Run and were therefore
	// dead: with the tray broken the fallback never showed a window, and a
	// session saved as visible never came back. Combined with the Hide() inside
	// tray Initialize, the window could not be shown at startup by any path.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		switch {
		case trayErr != nil:
			// No tray to reach the app from - the window is the only way in.
			log.Println("System tray unavailable - showing window as fallback")
			mainWindow.Show()
		case windowState.Visible:
			log.Println("Restoring window to visible state from previous session")
			mainWindow.Show()
		default:
			log.Println("System tray initialized successfully - window hidden per saved state")
		}
	})

	// Connect tray manager to the app service for proper integration
	appService.SetTrayManager(trayManager)

	// Set up window visibility callback to track state changes
	trayManager.SetWindowVisibilityCallback(func(visible bool) {
		if err := appService.UpdateWindowVisibility(visible); err != nil {
			log.Printf("Warning: Failed to save window visibility state: %v", err)
		}
	})

	log.Println("Tray manager connected to app service with visibility tracking")

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}
