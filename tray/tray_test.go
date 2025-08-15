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
