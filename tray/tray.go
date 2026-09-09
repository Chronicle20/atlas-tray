package tray

import (
	_ "embed"
	"fmt"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Embed the tray icon
//
//go:embed icon.ico
var trayIcon []byte

// TrayManager manages the system tray functionality
type TrayManager struct {
	app                      *application.App
	systemTray               *application.SystemTray
	mainWindow               *application.WebviewWindow
	quitCallback             func()
	windowVisibilityCallback func(visible bool) // Callback to notify app of visibility changes
}

// recoverTrayCallback recovers a panic inside a tray framework callback and
// logs it. Wails invokes these callbacks directly; an unrecovered panic here
// would kill the whole process with no visible error, since a tray app has
// no console. Call via `defer recoverTrayCallback("<name>")` at the top of
// every callback registered with the system tray or its menu.
func recoverTrayCallback(source string) {
	if r := recover(); r != nil {
		log.Printf("Recovered from panic in tray callback %q: %v", source, r)
	}
}

// NewTrayManager creates a new tray manager
func NewTrayManager(app *application.App, mainWindow *application.WebviewWindow) *TrayManager {
	return &TrayManager{
		app:          app,
		mainWindow:   mainWindow,
		quitCallback: func() { app.Quit() }, // Default quit callback
	}
}

// Initialize sets up the system tray with icon and basic functionality
func (t *TrayManager) Initialize() error {
	log.Println("Initializing system tray...")

	// Create system tray
	t.systemTray = t.app.SystemTray.New()
	if t.systemTray == nil {
		log.Printf("Failed to create system tray")
		return fmt.Errorf("failed to create system tray")
	}

	// Set the tray icon
	t.systemTray.SetIcon(trayIcon)
	log.Println("System tray icon set successfully")

	// Set tooltip
	t.systemTray.SetTooltip("MapleStory Launcher")

	// Handle left click to show/hide main window
	t.systemTray.OnClick(func() {
		defer recoverTrayCallback("OnClick")
		t.toggleMainWindow()
	})

	// Create context menu for right-click
	menu := application.NewMenu()

	// Add "Open Launcher" menu item
	menu.Add("Open Launcher").OnClick(func(ctx *application.Context) {
		defer recoverTrayCallback("Open Launcher menu item")
		log.Println("Opening launcher via context menu")
		t.ShowMainWindow()
	})

	// Add separator (if supported)
	menu.AddSeparator()

	// Add "Exit" menu item
	menu.Add("Exit").OnClick(func(ctx *application.Context) {
		defer recoverTrayCallback("Exit menu item")
		log.Println("Exiting application via context menu")
		if t.quitCallback != nil {
			t.quitCallback()
		}
	})

	// Set the context menu on the system tray
	t.systemTray.SetMenu(menu)
	log.Println("Context menu created and set on system tray")

	// Hide the main window initially since this is a tray application
	t.mainWindow.Hide()

	log.Println("System tray initialized successfully")
	return nil
}

// toggleMainWindow shows or hides the main window
func (t *TrayManager) toggleMainWindow() {
	if t.mainWindow == nil {
		return
	}

	if t.mainWindow.IsVisible() {
		log.Println("Hiding main window via tray click")
		t.mainWindow.Hide()

		// Notify app of visibility change
		if t.windowVisibilityCallback != nil {
			t.windowVisibilityCallback(false)
		}
	} else {
		log.Println("Showing main window via tray click")
		t.mainWindow.Show()
		t.mainWindow.Focus()

		// Notify app of visibility change
		if t.windowVisibilityCallback != nil {
			t.windowVisibilityCallback(true)
		}
	}
}

// ShowMainWindow shows the main window and brings it to focus
func (t *TrayManager) ShowMainWindow() {
	if t.mainWindow != nil {
		log.Println("Showing main window")
		t.mainWindow.Show()
		t.mainWindow.Focus()

		// Notify app of visibility change
		if t.windowVisibilityCallback != nil {
			t.windowVisibilityCallback(true)
		}
	}
}

// HideMainWindow hides the main window
func (t *TrayManager) HideMainWindow() {
	if t.mainWindow != nil {
		log.Println("Hiding main window")
		t.mainWindow.Hide()

		// Notify app of visibility change
		if t.windowVisibilityCallback != nil {
			t.windowVisibilityCallback(false)
		}
	}
}

// Cleanup destroys the system tray
func (t *TrayManager) Cleanup() {
	if t.systemTray != nil {
		log.Println("Cleaning up system tray...")
		t.systemTray.Destroy()
		t.systemTray = nil
	}
}

// GetSystemTray returns the underlying system tray for additional configuration
func (t *TrayManager) GetSystemTray() *application.SystemTray {
	return t.systemTray
}

// SetQuitCallback sets a custom callback to be called when the user selects Exit from the context menu
func (t *TrayManager) SetQuitCallback(callback func()) {
	t.quitCallback = callback
}

// SetWindowVisibilityCallback sets a callback to be called when window visibility changes
func (t *TrayManager) SetWindowVisibilityCallback(callback func(visible bool)) {
	t.windowVisibilityCallback = callback
}

// IsWindowVisible returns the current visibility state of the main window
func (t *TrayManager) IsWindowVisible() bool {
	if t.mainWindow == nil {
		return false
	}
	return t.mainWindow.IsVisible()
}

// ToggleMainWindow exposes the toggle functionality for external use
func (t *TrayManager) ToggleMainWindow() {
	t.toggleMainWindow()
}
