package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// TestSettingsManager_LoadCoercesEmptyTheme covers CS-2: a settings.json
// written by a build predating the theme field.
func TestSettingsManager_LoadCoercesEmptyTheme(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_empty")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	// A versioned settings file with no "theme" key at all.
	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":100,"y":100,"width":800,"height":600,"visible":false},` +
		`"minimizeToTrayOnClose":true,"debugConsole":false}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a file with no theme key: %v", err)
	}

	if got := sm.GetTheme(); got != ThemeLight {
		t.Errorf("GetTheme() = %q, want %q", got, ThemeLight)
	}
}

// TestSettingsManager_LoadCoercesInvalidTheme covers CS-3. The no-error half of
// this assertion is the discriminating one: a test that only checks the value
// still passes if Load starts failing outright, because GetTheme would return
// the default "light" from NewSettingsManager either way.
func TestSettingsManager_LoadCoercesInvalidTheme(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_invalid")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":100,"y":100,"width":800,"height":600,"visible":false},` +
		`"minimizeToTrayOnClose":true,"debugConsole":false,"theme":"blue"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() must not fail on a hand-edited theme value, got: %v", err)
	}

	if got := sm.GetTheme(); got != ThemeLight {
		t.Errorf("GetTheme() = %q, want %q", got, ThemeLight)
	}
}

func TestSettingsManager_SetThemeRoundTrips(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_roundtrip")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if err := sm.SetTheme(ThemeSystem); err != nil {
		t.Fatalf("SetTheme(system) failed: %v", err)
	}

	// A fresh manager reading the same file must see the persisted value, which
	// is what proves SetTheme wrote rather than only mutating memory.
	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if got := reloaded.GetTheme(); got != ThemeSystem {
		t.Errorf("after reload GetTheme() = %q, want %q", got, ThemeSystem)
	}
}

func TestSettingsManager_SetThemeRejectsInvalid(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_reject")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if err := sm.SetTheme(ThemeDark); err != nil {
		t.Fatalf("SetTheme(dark) failed: %v", err)
	}

	if err := sm.SetTheme("blue"); err == nil {
		t.Fatal("SetTheme(\"blue\") returned nil, want an error")
	}

	// The rejected write must leave the previous value intact - the second half
	// of the assertion, without which a SetTheme that errors *after* mutating
	// would pass.
	if got := sm.GetTheme(); got != ThemeDark {
		t.Errorf("after a rejected SetTheme, GetTheme() = %q, want %q", got, ThemeDark)
	}
}

// TestSettingsManager_LoadDefaultsMinimizeToTrayWhenAbsent covers FR-14 for an
// existing versioned file written before the field existed. This is the half
// that fails against a naive plain-bool implementation.
func TestSettingsManager_LoadDefaultsMinimizeToTrayWhenAbsent(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_absent")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	// A versioned settings file with no "minimizeToTray" key at all.
	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":123,"y":234,"width":810,"height":620,"visible":true},` +
		`"minimizeToTrayOnClose":false,"debugConsole":true,"theme":"dark"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a file with no minimizeToTray key: %v", err)
	}

	if got := sm.GetSettings().MinimizeToTray; got != true {
		t.Errorf("MinimizeToTray = %v for a file with no key, want true", got)
	}

	// FR-15: seeding the default must not disturb any other field.
	s := sm.GetSettings()
	if s.MinimizeToTrayOnClose != false {
		t.Errorf("MinimizeToTrayOnClose = %v, want false (preserved from file)", s.MinimizeToTrayOnClose)
	}
	if s.DebugConsole != true {
		t.Errorf("DebugConsole = %v, want true (preserved from file)", s.DebugConsole)
	}
	if s.Theme != ThemeDark {
		t.Errorf("Theme = %q, want %q (preserved from file)", s.Theme, ThemeDark)
	}
	if s.Window.X != 123 || s.Window.Y != 234 || s.Window.Width != 810 || s.Window.Height != 620 {
		t.Errorf("Window = %+v, want x=123 y=234 w=810 h=620 (preserved from file)", s.Window)
	}
	if s.Window.Visible != true {
		t.Errorf("Window.Visible = %v, want true (preserved from file)", s.Window.Visible)
	}
}

// TestSettingsManager_ExplicitFalseMinimizeToTraySurvivesRoundTrip is the other
// half of the pair. It fails against a "force true on every load"
// implementation, which the test above would happily accept. Neither half is
// redundant.
func TestSettingsManager_ExplicitFalseMinimizeToTraySurvivesRoundTrip(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_false")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":100,"y":100,"width":800,"height":600,"visible":false},` +
		`"minimizeToTrayOnClose":true,"debugConsole":false,"theme":"light",` +
		`"minimizeToTray":false}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if got := sm.GetSettings().MinimizeToTray; got != false {
		t.Errorf("MinimizeToTray = %v after loading an explicit false, want false", got)
	}

	// Save and reload: an explicit false must not be resurrected as true. The
	// field has no omitempty, so Save writes the key and the reload sees it.
	if err := sm.Save(); err != nil {
		t.Fatalf("Save() returned error: %v", err)
	}

	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load() after Save() returned error: %v", err)
	}
	if got := reloaded.GetSettings().MinimizeToTray; got != false {
		t.Errorf("MinimizeToTray = %v after save/reload round trip, want false", got)
	}

	// Prove the key actually reached disk, rather than the reload merely
	// happening to agree. Without this, a Save that drops the key entirely
	// would still pass the assertion above only by accident of the default.
	raw, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatalf("Failed to read settings file back: %v", err)
	}
	if !strings.Contains(string(raw), `"minimizeToTray": false`) {
		t.Errorf("settings.json does not contain an explicit false minimizeToTray key:\n%s", raw)
	}
}

// TestSettingsManager_LegacyFlatFileDefaultsMinimizeToTray covers FR-15 for the
// legacy flat form, which MigrateSettings decodes through a separate
// json.Unmarshal call (config/migration.go:109-113). Both decode paths go
// through Settings.UnmarshalJSON, and this test is what proves the second one
// was not forgotten.
func TestSettingsManager_LegacyFlatFileDefaultsMinimizeToTray(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_legacy")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	// Legacy flat form: no "version"/"data" wrapper, no minimizeToTray key.
	configPath := filepath.ToSlash(filepath.Join(settingsDir, "config.json"))
	body := `{"configPath":"` + configPath +
		`","window":{"x":11,"y":22,"width":640,"height":480,"visible":true},` +
		`"minimizeToTrayOnClose":false,"debugConsole":true,"theme":"dark"}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write legacy settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a legacy flat file: %v", err)
	}

	s := sm.GetSettings()
	if s.MinimizeToTray != true {
		t.Errorf("MinimizeToTray = %v after legacy migration, want true", s.MinimizeToTray)
	}
	if s.ConfigPath != configPath {
		t.Errorf("ConfigPath = %q, want %q", s.ConfigPath, configPath)
	}
	if s.MinimizeToTrayOnClose != false {
		t.Errorf("MinimizeToTrayOnClose = %v, want false", s.MinimizeToTrayOnClose)
	}
	if s.DebugConsole != true {
		t.Errorf("DebugConsole = %v, want true", s.DebugConsole)
	}
	if s.Theme != ThemeDark {
		t.Errorf("Theme = %q, want %q", s.Theme, ThemeDark)
	}
	if s.Window.X != 11 || s.Window.Y != 22 || s.Window.Width != 640 || s.Window.Height != 480 || !s.Window.Visible {
		t.Errorf("Window = %+v, want x=11 y=22 w=640 h=480 visible=true", s.Window)
	}
}

// TestSettingsManager_MinimizeToTrayAccessors round-trips the setter through
// disk. Asserting only the in-memory getter would pass even if saveLocked were
// never called, which is the failure that would strand the setting for the next
// launch.
func TestSettingsManager_MinimizeToTrayAccessors(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_accessors")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if got := sm.GetMinimizeToTray(); got != true {
		t.Errorf("GetMinimizeToTray() = %v on a fresh install, want true", got)
	}

	if err := sm.SetMinimizeToTray(false); err != nil {
		t.Fatalf("SetMinimizeToTray(false) returned error: %v", err)
	}
	if got := sm.GetMinimizeToTray(); got != false {
		t.Errorf("GetMinimizeToTray() = %v after SetMinimizeToTray(false), want false", got)
	}

	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load() in a second manager returned error: %v", err)
	}
	if got := reloaded.GetMinimizeToTray(); got != false {
		t.Errorf("GetMinimizeToTray() = %v after reload, want false - the setter did not persist", got)
	}

	if err := sm.SetMinimizeToTray(true); err != nil {
		t.Fatalf("SetMinimizeToTray(true) returned error: %v", err)
	}
	if got := sm.GetMinimizeToTray(); got != true {
		t.Errorf("GetMinimizeToTray() = %v after SetMinimizeToTray(true), want true", got)
	}
}
