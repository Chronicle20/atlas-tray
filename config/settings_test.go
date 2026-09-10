package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsManager_LoadAndSave(t *testing.T) {
	// Create a temporary directory for testing
	tempDir, err := os.MkdirTemp("", "maplauncher_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Override APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	// Test creating a new settings manager
	sm := NewSettingsManager()
	if sm == nil {
		t.Fatal("NewSettingsManager returned nil")
	}

	// Test loading (should create default settings)
	err = sm.Load()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Check that default settings were set
	settings := sm.GetSettings()
	if settings.Window.Width != 800 || settings.Window.Height != 600 {
		t.Errorf("Expected default window size 800x600, got %dx%d",
			settings.Window.Width, settings.Window.Height)
	}

	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be true by default")
	}

	// Check that config path was set to default
	configPath := sm.GetConfigPath()
	expectedConfigPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
	if configPath != expectedConfigPath {
		t.Errorf("Expected config path %s, got %s", expectedConfigPath, configPath)
	}

	// Modify settings
	err = sm.UpdateWindowState(200, 150, 1024, 768)
	if err != nil {
		t.Fatalf("Failed to update window state: %v", err)
	}

	err = sm.SetMinimizeToTrayOnClose(false)
	if err != nil {
		t.Fatalf("Failed to set minimize to tray: %v", err)
	}

	// Verify settings were updated
	settings = sm.GetSettings()
	if settings.Window.X != 200 || settings.Window.Y != 150 ||
		settings.Window.Width != 1024 || settings.Window.Height != 768 {
		t.Errorf("Expected window state 200,150,1024x768, got %d,%d,%dx%d",
			settings.Window.X, settings.Window.Y, settings.Window.Width, settings.Window.Height)
	}

	if settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be false")
	}

	// Create a new settings manager and load to test persistence
	sm2 := NewSettingsManager()
	err = sm2.Load()
	if err != nil {
		t.Fatalf("Failed to load saved settings: %v", err)
	}

	settings2 := sm2.GetSettings()
	if settings2.Window.X != 200 || settings2.Window.Y != 150 ||
		settings2.Window.Width != 1024 || settings2.Window.Height != 768 {
		t.Errorf("Settings not persisted correctly")
	}

	if settings2.MinimizeToTrayOnClose {
		t.Error("MinimizeToTrayOnClose setting not persisted correctly")
	}
}

func TestSettingsManager_ValidateSettings(t *testing.T) {
	sm := NewSettingsManager()

	// Test with invalid window dimensions
	sm.settings.Window.Width = -100
	sm.settings.Window.Height = 0

	errors := sm.ValidateSettings()
	if len(errors) == 0 {
		t.Error("Expected validation errors for invalid window dimensions")
	}

	// Test with too small window dimensions
	sm.settings.Window.Width = 200
	sm.settings.Window.Height = 100

	errors = sm.ValidateSettings()
	if len(errors) == 0 {
		t.Error("Expected validation errors for too small window dimensions")
	}

	// Test with empty config path
	sm.settings.ConfigPath = ""
	errors = sm.ValidateSettings()
	if len(errors) == 0 {
		t.Error("Expected validation error for empty config path")
	}

	// Test with relative config path
	sm.settings.ConfigPath = "relative/path/config.json"
	errors = sm.ValidateSettings()
	if len(errors) == 0 {
		t.Error("Expected validation error for relative config path")
	}
}

func TestSettingsManager_Reset(t *testing.T) {
	// Create a temporary directory for testing
	tempDir, err := os.MkdirTemp("", "maplauncher_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Override APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()

	// Modify settings from defaults
	sm.settings.Window.Width = 1920
	sm.settings.Window.Height = 1080
	sm.settings.MinimizeToTrayOnClose = false

	// Reset settings
	err = sm.Reset()
	if err != nil {
		t.Fatalf("Failed to reset settings: %v", err)
	}

	// Verify settings were reset to defaults
	settings := sm.GetSettings()
	if settings.Window.Width != 800 || settings.Window.Height != 600 {
		t.Errorf("Expected default window size after reset, got %dx%d",
			settings.Window.Width, settings.Window.Height)
	}

	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be true after reset")
	}
}

func TestSettingsFileFormat(t *testing.T) {
	// Test that the settings file is created with the correct JSON structure
	tempDir, err := os.MkdirTemp("", "maplauncher_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	err = sm.Load()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Check that the settings file was created
	settingsPath := filepath.Join(tempDir, "MapleLauncher", "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		t.Fatal("Settings file was not created")
	}

	// Read and parse the file to verify JSON structure
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("Failed to read settings file: %v", err)
	}

	// Settings are stored in the versioned wrapper: {"version":N,"data":{...}}
	var wrapper SettingsWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		t.Fatalf("Settings file is not valid JSON: %v", err)
	}

	if wrapper.Version != CurrentSettingsVersion {
		t.Errorf("Expected settings version %d, got %d", CurrentSettingsVersion, wrapper.Version)
	}

	parsedSettings := wrapper.Data

	// Verify the structure matches the expected format from the requirements
	if parsedSettings.ConfigPath == "" {
		t.Error("configPath should be set in the settings file")
	}

	if parsedSettings.Window.Width == 0 || parsedSettings.Window.Height == 0 {
		t.Error("Window dimensions should be set in the settings file")
	}

	// Verify the JSON contains the expected fields
	var rawWrapper map[string]interface{}
	if err := json.Unmarshal(data, &rawWrapper); err != nil {
		t.Fatalf("Failed to parse JSON data: %v", err)
	}

	if _, exists := rawWrapper["version"]; !exists {
		t.Error("Required field 'version' missing from settings JSON")
	}

	jsonData, ok := rawWrapper["data"].(map[string]interface{})
	if !ok {
		t.Fatal("Required field 'data' missing from settings JSON")
	}

	requiredFields := []string{"configPath", "window", "minimizeToTrayOnClose"}
	for _, field := range requiredFields {
		if _, exists := jsonData[field]; !exists {
			t.Errorf("Required field '%s' missing from settings JSON", field)
		}
	}

	// Check window sub-fields
	if window, ok := jsonData["window"].(map[string]interface{}); ok {
		windowFields := []string{"x", "y", "width", "height"}
		for _, field := range windowFields {
			if _, exists := window[field]; !exists {
				t.Errorf("Required window field '%s' missing from settings JSON", field)
			}
		}
	} else {
		t.Error("Window field should be an object in settings JSON")
	}
}
