package tray

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestNewTrayManager(t *testing.T) {
	// Mock app and window for testing
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	if trayManager == nil {
		t.Fatal("NewTrayManager should return a non-nil TrayManager")
	}

	if trayManager.app != app {
		t.Error("TrayManager should store the correct app reference")
	}

	if trayManager.mainWindow != window {
		t.Error("TrayManager should store the correct main window reference")
	}

	if trayManager.quitCallback == nil {
		t.Error("TrayManager should have a default quit callback")
	}
}

func TestSetQuitCallback(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	var callbackCalled bool
	customCallback := func() {
		callbackCalled = true
	}

	trayManager.SetQuitCallback(customCallback)

	// Trigger the callback
	trayManager.quitCallback()

	if !callbackCalled {
		t.Error("Custom quit callback should have been called")
	}
}

func TestTrayManagerComponents(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	// Test that the tray manager has all required fields
	if trayManager.app == nil {
		t.Error("TrayManager should have an app reference")
	}

	if trayManager.mainWindow == nil {
		t.Error("TrayManager should have a main window reference")
	}

	// Initially, systemTray should be nil before Initialize()
	if trayManager.systemTray != nil {
		t.Error("SystemTray should be nil before Initialize() is called")
	}
}

func TestWindowVisibilityCallback(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	var lastVisibilityState bool
	var callbackCalled bool

	// Set up visibility callback
	trayManager.SetWindowVisibilityCallback(func(visible bool) {
		lastVisibilityState = visible
		callbackCalled = true
	})

	// Test that callback is set
	if trayManager.windowVisibilityCallback == nil {
		t.Error("Window visibility callback should be set")
	}

	// Trigger the callback manually to test it works
	trayManager.windowVisibilityCallback(true)

	if !callbackCalled {
		t.Error("Window visibility callback should have been called")
	}

	if !lastVisibilityState {
		t.Error("Last visibility state should be true")
	}
}

func TestWindowVisibilityMethods(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	// Test IsWindowVisible with nil window
	trayManager.mainWindow = nil
	if trayManager.IsWindowVisible() {
		t.Error("IsWindowVisible should return false when window is nil")
	}

	// Test that methods exist and can be called with nil window
	trayManager.ToggleMainWindow() // Should not panic with nil window

	// Restore window reference for other tests
	trayManager.mainWindow = window

	// Note: We can't test the actual visibility toggle with a mock WebviewWindow
	// because it would try to access uninitialized fields, causing a panic.
	// The actual functionality is tested in integration tests and works correctly.
	// Here we just test that the method exists and is callable.

	// Test public methods exist
	_ = trayManager.IsWindowVisible  // Function exists
	_ = trayManager.ToggleMainWindow // Function exists
}

// TestTrayManagerIntegrity tests the overall integrity of the tray manager
func TestTrayManagerIntegrity(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	// Verify all required components are properly initialized
	if trayManager.app != app {
		t.Error("TrayManager should maintain correct app reference")
	}

	if trayManager.mainWindow != window {
		t.Error("TrayManager should maintain correct window reference")
	}

	if trayManager.quitCallback == nil {
		t.Error("TrayManager should have default quit callback initialized")
	}

	// Test setting callbacks independently
	trayManager.SetQuitCallback(func() {})
	trayManager.SetWindowVisibilityCallback(func(bool) {})

	// Verify both callbacks are set
	if trayManager.quitCallback == nil {
		t.Error("Quit callback should remain set after being explicitly set")
	}

	if trayManager.windowVisibilityCallback == nil {
		t.Error("Window visibility callback should be set after being explicitly set")
	}
}

// TestTrayManagerStateManagement tests proper state management
func TestTrayManagerStateManagement(t *testing.T) {
	app := &application.App{}
	window := &application.WebviewWindow{}

	trayManager := NewTrayManager(app, window)

	// Test initial state
	if trayManager.GetSystemTray() != nil {
		t.Error("SystemTray should be nil before initialization")
	}

	// Test state after cleanup (without initialization)
	trayManager.Cleanup()
	if trayManager.GetSystemTray() != nil {
		t.Error("SystemTray should remain nil after cleanup without initialization")
	}

	// Test multiple cleanups don't cause issues
	trayManager.Cleanup()
	trayManager.Cleanup()
}

// TestTrayIconIsWindowsCompatible guards the embedded system tray icon against
// the format that crashed the app on Windows.
//
// Wails hands the raw bytes of this asset to w32.CreateSmallHIconFromImage
// (systemtray_windows.go:245), which passes them straight to the Win32
// CreateIconFromResourceEx. That API takes the resource bits of a SINGLE
// image - it does not accept a complete .ico file with its ICONDIR header and
// directory entries. On failure Wails calls lo.Must, which panics; the panic is
// caught by handlePanic and turned into os.Exit(1), so the process dies at
// startup with no window, no tray icon, and no message.
//
// A bare PNG is the format that path is built for - Wails' own tray icons
// (pkg/icons/systray-light.png) are PNGs.
func TestTrayIconIsWindowsCompatible(t *testing.T) {
	if len(trayIcon) < 8 {
		t.Fatalf("embedded tray icon is empty or truncated: %d bytes", len(trayIcon))
	}

	if isICO(trayIcon) {
		t.Fatal(
			"embedded tray icon is an .ico file; CreateIconFromResourceEx rejects " +
				"a full .ico container, and Wails turns that rejection into os.Exit(1)",
		)
	}

	if !isPNG(trayIcon) {
		t.Fatalf("embedded tray icon is not a PNG; first 8 bytes: % x", trayIcon[:8])
	}
}
