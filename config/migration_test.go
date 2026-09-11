package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationManager_MigrateConfig_LegacyToV1(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_migration_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	// Create a legacy config file (no version field)
	legacyConfig := Config{
		"NA": []Installation{
			{Name: "v90", Path: "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe", Args: "-windowed"},
			{Name: "v97", Path: "C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe"},
		},
		"KMS": []Installation{
			{Name: "v1.2.347", Path: "C:\\Games\\MapleStory\\KMS\\1.2.347\\MapleStory.exe"},
		},
	}

	legacyData, err := json.MarshalIndent(legacyConfig, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal legacy config: %v", err)
	}

	err = os.WriteFile(configPath, legacyData, 0644)
	if err != nil {
		t.Fatalf("Failed to write legacy config: %v", err)
	}

	// Test migration
	mm := NewMigrationManager(configPath, settingsPath)
	migratedConfig, err := mm.MigrateConfig()
	if err != nil {
		t.Fatalf("Failed to migrate legacy config: %v", err)
	}

	// Verify migration preserved data
	if len(*migratedConfig) != 2 {
		t.Errorf("Expected 2 regions after migration, got %d", len(*migratedConfig))
	}

	naInstalls := (*migratedConfig).GetInstallations("NA")
	if len(naInstalls) != 2 {
		t.Errorf("Expected 2 NA installations, got %d", len(naInstalls))
	}

	kmsInstalls := (*migratedConfig).GetInstallations("KMS")
	if len(kmsInstalls) != 1 {
		t.Errorf("Expected 1 KMS installation, got %d", len(kmsInstalls))
	}

	// Verify specific data integrity
	if naInstalls[0].Name != "v90" || naInstalls[0].Args != "-windowed" {
		t.Error("Migration did not preserve installation data correctly")
	}
}

func TestMigrationManager_MigrateSettings_LegacyToV1(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_migration_settings_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	// Create a legacy settings file (no version field)
	legacySettings := Settings{
		ConfigPath: "C:\\Users\\Test\\AppData\\Roaming\\MapleLauncher\\config.json",
		Window: WindowState{
			X: 200, Y: 150, Width: 900, Height: 700,
		},
		MinimizeToTrayOnClose: false,
	}

	legacyData, err := json.MarshalIndent(legacySettings, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal legacy settings: %v", err)
	}

	err = os.WriteFile(settingsPath, legacyData, 0644)
	if err != nil {
		t.Fatalf("Failed to write legacy settings: %v", err)
	}

	// Test migration
	mm := NewMigrationManager(configPath, settingsPath)
	migratedSettings, err := mm.MigrateSettings()
	if err != nil {
		t.Fatalf("Failed to migrate legacy settings: %v", err)
	}

	// Verify migration preserved data
	if migratedSettings.ConfigPath != legacySettings.ConfigPath {
		t.Error("Migration did not preserve config path")
	}
	if migratedSettings.Window.X != 200 || migratedSettings.Window.Y != 150 {
		t.Error("Migration did not preserve window position")
	}
	if migratedSettings.Window.Width != 900 || migratedSettings.Window.Height != 700 {
		t.Error("Migration did not preserve window size")
	}
	if migratedSettings.MinimizeToTrayOnClose != false {
		t.Error("Migration did not preserve minimize setting")
	}
}

// TestMigrationManager_MigrateSettings_VersionedNoDataKey covers a third decode
// path that bypasses Settings.UnmarshalJSON entirely: a settings.json shaped
// like {"version":1} with no "data" key at all. json.Unmarshal into the
// wrapper leaves Data at whatever it was seeded with rather than invoking
// Settings.UnmarshalJSON, so if the wrapper isn't pre-seeded, MinimizeToTray
// silently lands as false and would be written back to disk on the next save.
func TestMigrationManager_MigrateSettings_VersionedNoDataKey(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_migration_settings_no_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	if err := os.WriteFile(settingsPath, []byte(`{"version":1}`), 0644); err != nil {
		t.Fatalf("Failed to write settings with no data key: %v", err)
	}

	mm := NewMigrationManager(configPath, settingsPath)
	migratedSettings, err := mm.MigrateSettings()
	if err != nil {
		t.Fatalf("Failed to migrate settings with no data key: %v", err)
	}

	if !migratedSettings.MinimizeToTray {
		t.Error("MinimizeToTray = false for a versioned settings file with no data key, want default true")
	}
}

func TestMigrationManager_SaveVersionedConfig(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_versioned_config_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	mm := NewMigrationManager(configPath, settingsPath)

	// Create test config
	testConfig := Config{
		"TestRegion": []Installation{
			{Name: "TestInstall", Path: "C:\\Test\\MapleStory.exe", Icon: "C:\\Test\\icon.png"},
		},
	}

	// Save versioned config
	err = mm.SaveVersionedConfig(testConfig)
	if err != nil {
		t.Fatalf("Failed to save versioned config: %v", err)
	}

	// Verify the saved file contains version info
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read saved config: %v", err)
	}

	var wrapper ConfigWrapper
	err = json.Unmarshal(data, &wrapper)
	if err != nil {
		t.Fatalf("Failed to unmarshal saved config: %v", err)
	}

	if wrapper.Version != CurrentConfigVersion {
		t.Errorf("Expected version %d, got %d", CurrentConfigVersion, wrapper.Version)
	}

	if len(wrapper.Data) != 1 {
		t.Error("Version wrapper did not preserve config data")
	}
}

func TestMigrationManager_SaveVersionedSettings(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_versioned_settings_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	mm := NewMigrationManager(configPath, settingsPath)

	// Create test settings
	testSettings := Settings{
		ConfigPath:            "C:\\Test\\config.json",
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
		MinimizeToTrayOnClose: true,
	}

	// Save versioned settings
	err = mm.SaveVersionedSettings(testSettings)
	if err != nil {
		t.Fatalf("Failed to save versioned settings: %v", err)
	}

	// Verify the saved file contains version info
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("Failed to read saved settings: %v", err)
	}

	var wrapper SettingsWrapper
	err = json.Unmarshal(data, &wrapper)
	if err != nil {
		t.Fatalf("Failed to unmarshal saved settings: %v", err)
	}

	if wrapper.Version != CurrentSettingsVersion {
		t.Errorf("Expected version %d, got %d", CurrentSettingsVersion, wrapper.Version)
	}

	if wrapper.Data.ConfigPath != testSettings.ConfigPath {
		t.Error("Version wrapper did not preserve settings data")
	}
}

func TestMigrationManager_VersionedConfigRoundTrip(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_roundtrip_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	mm := NewMigrationManager(configPath, settingsPath)

	// Create test config
	originalConfig := Config{
		"Region1": []Installation{
			{Name: "Install1", Path: "C:\\Path1\\MapleStory.exe", Args: "-arg1"},
			{Name: "Install2", Path: "C:\\Path2\\MapleStory.exe", Icon: "C:\\icon.png"},
		},
		"Region2": []Installation{
			{Name: "Install3", Path: "C:\\Path3\\MapleStory.exe"},
		},
	}

	// Save as versioned config
	err = mm.SaveVersionedConfig(originalConfig)
	if err != nil {
		t.Fatalf("Failed to save versioned config: %v", err)
	}

	// Load and migrate (should be no-op since it's already current version)
	migratedConfig, err := mm.MigrateConfig()
	if err != nil {
		t.Fatalf("Failed to migrate versioned config: %v", err)
	}

	// Verify data integrity
	if len(*migratedConfig) != len(originalConfig) {
		t.Error("Round-trip migration changed number of regions")
	}

	for region, originalInstalls := range originalConfig {
		migratedInstalls := (*migratedConfig).GetInstallations(region)
		if len(migratedInstalls) != len(originalInstalls) {
			t.Errorf("Round-trip migration changed number of installations in region %s", region)
			continue
		}

		for i, original := range originalInstalls {
			migrated := migratedInstalls[i]
			if migrated.Name != original.Name || migrated.Path != original.Path ||
				migrated.Icon != original.Icon || migrated.Args != original.Args {
				t.Errorf("Round-trip migration corrupted installation data in region %s", region)
			}
		}
	}
}

func TestValidateConfigVersion(t *testing.T) {
	tests := []struct {
		version     int
		expectError bool
		description string
	}{
		{0, false, "Legacy version 0 should be valid"},
		{1, false, "Current version 1 should be valid"},
		{CurrentConfigVersion, false, "Current version should be valid"},
		{CurrentConfigVersion + 1, true, "Future version should be invalid"},
		{-1, true, "Negative version should be invalid"},
	}

	for _, test := range tests {
		err := ValidateConfigVersion(test.version)
		if test.expectError && err == nil {
			t.Errorf("%s: expected error but got none", test.description)
		}
		if !test.expectError && err != nil {
			t.Errorf("%s: unexpected error: %v", test.description, err)
		}
	}
}

func TestValidateSettingsVersion(t *testing.T) {
	tests := []struct {
		version     int
		expectError bool
		description string
	}{
		{0, false, "Legacy version 0 should be valid"},
		{1, false, "Current version 1 should be valid"},
		{CurrentSettingsVersion, false, "Current version should be valid"},
		{CurrentSettingsVersion + 1, true, "Future version should be invalid"},
		{-1, true, "Negative version should be invalid"},
	}

	for _, test := range tests {
		err := ValidateSettingsVersion(test.version)
		if test.expectError && err == nil {
			t.Errorf("%s: expected error but got none", test.description)
		}
		if !test.expectError && err != nil {
			t.Errorf("%s: unexpected error: %v", test.description, err)
		}
	}
}

func TestIsLegacyConfig(t *testing.T) {
	// Test versioned config
	versionedConfig := ConfigWrapper{
		Version: 1,
		Data: map[string][]Installation{
			"TestRegion": {{Name: "Test", Path: "C:\\test.exe"}},
		},
	}
	versionedData, _ := json.Marshal(versionedConfig)

	if IsLegacyConfig(versionedData) {
		t.Error("Versioned config incorrectly identified as legacy")
	}

	// Test legacy config
	legacyConfig := Config{
		"TestRegion": []Installation{{Name: "Test", Path: "C:\\test.exe"}},
	}
	legacyData, _ := json.Marshal(legacyConfig)

	if !IsLegacyConfig(legacyData) {
		t.Error("Legacy config not correctly identified")
	}

	// Test invalid JSON
	invalidData := []byte("{invalid json")
	if IsLegacyConfig(invalidData) {
		t.Error("Invalid JSON incorrectly identified as legacy config")
	}
}

func TestIsLegacySettings(t *testing.T) {
	// Test versioned settings
	versionedSettings := SettingsWrapper{
		Version: 1,
		Data: Settings{
			ConfigPath:            "C:\\test\\config.json",
			Window:                WindowState{X: 0, Y: 0, Width: 800, Height: 600},
			MinimizeToTrayOnClose: true,
		},
	}
	versionedData, _ := json.Marshal(versionedSettings)

	if IsLegacySettings(versionedData) {
		t.Error("Versioned settings incorrectly identified as legacy")
	}

	// Test legacy settings
	legacySettings := Settings{
		ConfigPath:            "C:\\test\\config.json",
		Window:                WindowState{X: 0, Y: 0, Width: 800, Height: 600},
		MinimizeToTrayOnClose: true,
	}
	legacyData, _ := json.Marshal(legacySettings)

	if !IsLegacySettings(legacyData) {
		t.Error("Legacy settings not correctly identified")
	}

	// Test invalid JSON
	invalidData := []byte("{invalid json")
	if IsLegacySettings(invalidData) {
		t.Error("Invalid JSON incorrectly identified as legacy settings")
	}
}

func TestMigrationManager_UnsupportedFutureVersion(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_future_version_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "config.json")
	settingsPath := filepath.Join(tempDir, "settings.json")

	// Create config with future version
	futureConfig := ConfigWrapper{
		Version: CurrentConfigVersion + 10,
		Data:    map[string][]Installation{},
	}
	futureData, _ := json.MarshalIndent(futureConfig, "", "  ")
	os.WriteFile(configPath, futureData, 0644)

	mm := NewMigrationManager(configPath, settingsPath)
	_, err = mm.MigrateConfig()
	if err == nil {
		t.Error("Expected error for future config version")
	}

	// Create settings with future version
	futureSettings := SettingsWrapper{
		Version: CurrentSettingsVersion + 10,
		Data:    Settings{},
	}
	futureSettingsData, _ := json.MarshalIndent(futureSettings, "", "  ")
	os.WriteFile(settingsPath, futureSettingsData, 0644)

	_, err = mm.MigrateSettings()
	if err == nil {
		t.Error("Expected error for future settings version")
	}
}

func TestMigrationManager_NonexistentFiles(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_nonexistent_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configPath := filepath.Join(tempDir, "nonexistent_config.json")
	settingsPath := filepath.Join(tempDir, "nonexistent_settings.json")

	mm := NewMigrationManager(configPath, settingsPath)

	// Test migration with nonexistent config file
	config, err := mm.MigrateConfig()
	if err != nil {
		t.Fatalf("Migration should handle nonexistent config file: %v", err)
	}
	if len(*config) != 0 {
		t.Error("Expected empty config for nonexistent file")
	}

	// Test migration with nonexistent settings file
	settings, err := mm.MigrateSettings()
	if err != nil {
		t.Fatalf("Migration should handle nonexistent settings file: %v", err)
	}
	// Default settings should have empty ConfigPath (to be filled by ConfigManager)
	if settings.Window.Width != 800 || settings.Window.Height != 600 {
		t.Error("Expected default window settings for nonexistent file")
	}
	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected default minimize setting for nonexistent file")
	}
}
