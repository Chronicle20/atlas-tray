package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSettingsManager_LoadsVersionedFile covers the state loss caused by two
// managers writing settings.json in two formats: SettingsManager.Load
// unmarshalled a versioned file into a pre-populated struct, no keys matched,
// unmarshal succeeded, and the saved window state and minimizeToTrayOnClose
// were silently discarded.
func TestSettingsManager_LoadsVersionedFile(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsPath := filepath.Join(tempDir, "MapleLauncher", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		t.Fatalf("Failed to create settings directory: %v", err)
	}

	versioned := `{"version":1,"data":{"configPath":"C:\\Custom\\config.json","window":{"x":320,"y":240,"width":1280,"height":900,"visible":true},"minimizeToTrayOnClose":false}}`
	if err := os.WriteFile(settingsPath, []byte(versioned), 0644); err != nil {
		t.Fatalf("Failed to write settings: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	window := sm.GetWindowState()
	if window.X != 320 || window.Y != 240 || window.Width != 1280 || window.Height != 900 {
		t.Errorf("Window state not loaded from versioned file: got %+v", window)
	}
	if !window.Visible {
		t.Error("Expected window visibility to be loaded as true")
	}
	if sm.GetMinimizeToTrayOnClose() {
		t.Error("Expected minimizeToTrayOnClose to be loaded as false")
	}
	if sm.GetConfigPath() != "C:\\Custom\\config.json" {
		t.Errorf("Expected the saved config path, got %q", sm.GetConfigPath())
	}
}

// TestSettingsManager_MigratesFlatFile verifies a legacy flat settings.json is
// migrated rather than reset to defaults, and is rewritten in the versioned
// format.
func TestSettingsManager_MigratesFlatFile(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsPath := filepath.Join(tempDir, "MapleLauncher", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		t.Fatalf("Failed to create settings directory: %v", err)
	}

	flat := `{"configPath":"C:\\Legacy\\config.json","window":{"x":10,"y":20,"width":1440,"height":810,"visible":true},"minimizeToTrayOnClose":false}`
	if err := os.WriteFile(settingsPath, []byte(flat), 0644); err != nil {
		t.Fatalf("Failed to write settings: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	window := sm.GetWindowState()
	if window.X != 10 || window.Y != 20 || window.Width != 1440 || window.Height != 810 {
		t.Errorf("Flat settings were not migrated: got %+v", window)
	}
	if sm.GetMinimizeToTrayOnClose() {
		t.Error("Expected minimizeToTrayOnClose to survive migration as false")
	}
	if sm.GetConfigPath() != "C:\\Legacy\\config.json" {
		t.Errorf("Expected the legacy config path to survive migration, got %q", sm.GetConfigPath())
	}

	if err := sm.Save(); err != nil {
		t.Fatalf("Failed to save settings: %v", err)
	}

	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("Failed to read settings: %v", err)
	}

	var wrapper SettingsWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		t.Fatalf("Saved settings are not valid JSON: %v", err)
	}
	if wrapper.Version != CurrentSettingsVersion {
		t.Errorf("Expected settings to be saved as version %d, got %d", CurrentSettingsVersion, wrapper.Version)
	}
	if wrapper.Data.Window.Width != 1440 {
		t.Errorf("Expected migrated window width 1440 on disk, got %d", wrapper.Data.Window.Width)
	}
}

// TestSettingsManagersAgreeOnFormat verifies the two entry points into
// settings.json round-trip each other's output instead of flip-flopping the
// on-disk format between runs.
func TestSettingsManagersAgreeOnFormat(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}
	if err := sm.UpdateWindowState(15, 25, 1100, 700); err != nil {
		t.Fatalf("Failed to update window state: %v", err)
	}

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("ConfigManager failed to load settings: %v", err)
	}

	if got := cm.GetSettings().Window; got.Width != 1100 || got.Height != 700 || got.X != 15 || got.Y != 25 {
		t.Errorf("ConfigManager did not see the settings SettingsManager wrote: got %+v", got)
	}

	if err := cm.SetMinimizeToTrayOnClose(false); err != nil {
		t.Fatalf("Failed to update minimize setting: %v", err)
	}

	sm2 := NewSettingsManager()
	if err := sm2.Load(); err != nil {
		t.Fatalf("Failed to reload settings: %v", err)
	}
	if sm2.GetMinimizeToTrayOnClose() {
		t.Error("SettingsManager did not see the setting ConfigManager wrote")
	}
	if got := sm2.GetWindowState(); got.Width != 1100 || got.Height != 700 {
		t.Errorf("Window state lost across managers: got %+v", got)
	}
}
