package main

import (
	"atlas-tray/internal/config"
	"os"
	"path/filepath"
	"testing"
)

// TestWindowStatePersistence tests that window state is properly saved and restored
func TestWindowStatePersistence(t *testing.T) {
	// Create temporary directory for test
	tempDir := t.TempDir()
	
	// Set APPDATA to temp dir for testing
	originalAppData := os.Getenv("APPDATA")
	os.Setenv("APPDATA", tempDir)
	defer os.Setenv("APPDATA", originalAppData)

	// Create app instance
	app := NewApp()
	app.Initialize()

	// Test initial window state (should be defaults)
	settings := app.GetSettings()
	if settings == nil {
		t.Fatal("Settings should not be nil after initialization")
	}

	expectedDefaults := config.WindowState{
		X:      100,
		Y:      100,
		Width:  800,
		Height: 600,
	}

	if settings.Window != expectedDefaults {
		t.Errorf("Expected default window state %+v, got %+v", expectedDefaults, settings.Window)
	}

	// Test updating window state
	newX, newY, newWidth, newHeight := 200, 300, 1024, 768
	err := app.UpdateWindowState(newX, newY, newWidth, newHeight)
	if err != nil {
		t.Fatalf("Failed to update window state: %v", err)
	}

	// Verify the state was updated
	updatedSettings := app.GetSettings()
	expected := config.WindowState{
		X:      newX,
		Y:      newY,
		Width:  newWidth,
		Height: newHeight,
	}

	if updatedSettings.Window != expected {
		t.Errorf("Expected updated window state %+v, got %+v", expected, updatedSettings.Window)
	}

	// Test persistence by creating a new app instance
	app2 := NewApp()
	app2.Initialize()

	persistedSettings := app2.GetSettings()
	if persistedSettings.Window != expected {
		t.Errorf("Expected persisted window state %+v, got %+v", expected, persistedSettings.Window)
	}
}

// TestMinimizeToTrayBehavior tests the minimize to tray setting
func TestMinimizeToTrayBehavior(t *testing.T) {
	// Create temporary directory for test
	tempDir := t.TempDir()
	
	// Set APPDATA to temp dir for testing
	originalAppData := os.Getenv("APPDATA")
	os.Setenv("APPDATA", tempDir)
	defer os.Setenv("APPDATA", originalAppData)

	// Create app instance
	app := NewApp()
	app.Initialize()

	// Test default minimize to tray setting (should be true)
	settings := app.GetSettings()
	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be true by default")
	}

	// Verify settings file was created
	settingsPath := filepath.Join(tempDir, config.AppDirName, config.SettingsFile)
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		t.Error("Settings file should have been created")
	}
}