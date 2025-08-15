package main

import (
	"log"

	"github.com/Chronicle20/atlas-tray/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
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
	app := application.New(application.Options{
		Name:        "MapleStory Launcher",
		Description: "A unified launcher for multiple MapleStory installations",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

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
	// calling the HandleWindowClose service method. With ApplicationShouldTerminateAfterLastWindowClosed
	// set to false, the app will continue running in the background when window is closed.

	// Initialize system tray manager
	trayManager := tray.NewTrayManager(app, mainWindow)
	if err := trayManager.Initialize(); err != nil {
		log.Printf("Warning: Failed to initialize system tray: %v", err)
		// Continue without tray - show window as fallback
		mainWindow.Show()
	} else {
		// Restore window visibility based on saved state
		if windowState.Visible {
			log.Println("Restoring window to visible state from previous session")
			mainWindow.Show()
		} else {
			log.Println("System tray initialized successfully - window hidden per saved state")
		}
	}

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
