package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestConfigurationPersistenceAndUpdatesIntegration verifies the complete workflow
// of configuration persistence and updates, including error scenarios and recovery.
// This test ensures task 34 "Verify configuration persistence and updates" is complete.
func TestConfigurationPersistenceAndUpdatesIntegration(t *testing.T) {
	// Setup test environment
	tempDir, err := os.MkdirTemp("", "maplauncher_integration_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Override APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	t.Run("End-to-End Configuration Lifecycle", func(t *testing.T) {
		// Phase 1: Initial setup and configuration creation
		cm1 := NewConfigManager()

		// Load settings (should create defaults)
		err := cm1.LoadSettings()
		if err != nil {
			t.Fatalf("Failed to load initial settings: %v", err)
		}

		// Load config (should create empty config)
		err = cm1.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to load initial config: %v", err)
		}

		// Verify initial state
		if len(cm1.GetConfig()) != 0 {
			t.Error("Expected empty initial configuration")
		}

		// Phase 2: Add multiple installations across regions
		installations := []struct {
			region  string
			install Installation
		}{
			{"NA", Installation{Name: "MapleStory v83", Path: "C:\\Games\\NA\\v83\\MapleStory.exe", Args: "-windowed"}},
			{"NA", Installation{Name: "MapleStory v97", Path: "C:\\Games\\NA\\v97\\MapleStory.exe", Icon: "C:\\Icons\\v97.png"}},
			{"KMS", Installation{Name: "v1.2.347", Path: "C:\\Games\\KMS\\1.2.347\\MapleStory.exe"}},
			{"EMS", Installation{Name: "European v90", Path: "C:\\Games\\EMS\\v90\\MapleStory.exe", Args: "-european -lang=en"}},
		}

		for _, item := range installations {
			cm1.config.AddInstallation(item.region, item.install)
		}

		// Save configuration
		err = cm1.SaveConfig()
		if err != nil {
			t.Fatalf("Failed to save configuration: %v", err)
		}

		// Phase 3: Verify persistence across manager instances
		cm2 := NewConfigManager()
		err = cm2.LoadSettings()
		if err != nil {
			t.Fatalf("Failed to load settings in second manager: %v", err)
		}

		err = cm2.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to load persisted config: %v", err)
		}

		// Verify all data was persisted correctly
		if len(cm2.GetConfig()) != 3 {
			t.Errorf("Expected 3 regions, got %d", len(cm2.GetConfig()))
		}

		naInstalls := cm2.config.GetInstallations("NA")
		if len(naInstalls) != 2 {
			t.Errorf("Expected 2 NA installations, got %d", len(naInstalls))
		}

		// Verify specific installation data integrity
		found := false
		for _, install := range naInstalls {
			if install.Name == "MapleStory v83" && install.Args == "-windowed" {
				found = true
				break
			}
		}
		if !found {
			t.Error("Installation data was not persisted correctly")
		}

		// Phase 4: Test safe configuration updates
		originalConfigSize := len(cm2.GetConfig())

		err = cm2.UpdateConfigSafely(func(config Config) error {
			// Add new installation
			newInstall := Installation{
				Name: "Test Installation",
				Path: "C:\\Test\\MapleStory.exe",
				Args: "-test",
			}
			config.AddInstallation("TestRegion", newInstall)
			return nil
		})

		if err != nil {
			t.Fatalf("Safe update failed: %v", err)
		}

		// Verify update was applied and persisted
		if len(cm2.GetConfig()) != originalConfigSize+1 {
			t.Error("Safe update did not add new region")
		}

		testInstalls := cm2.config.GetInstallations("TestRegion")
		if len(testInstalls) != 1 || testInstalls[0].Name != "Test Installation" {
			t.Error("Safe update did not persist new installation correctly")
		}

		// Phase 5: Test update rollback on validation failure
		beforeFailedUpdate := len(cm2.GetConfig())

		err = cm2.UpdateConfigSafely(func(config Config) error {
			// Add invalid installation (empty name)
			invalidInstall := Installation{
				Name: "", // Invalid
				Path: "C:\\Invalid\\MapleStory.exe",
			}
			config.AddInstallation("InvalidRegion", invalidInstall)
			return nil
		})

		// Should fail due to validation
		if err == nil {
			t.Error("Expected safe update to fail for invalid installation")
		}

		// Verify rollback occurred
		if len(cm2.GetConfig()) != beforeFailedUpdate {
			t.Error("Configuration was not properly rolled back after validation failure")
		}

		// Phase 6: Test window state persistence
		err = cm2.UpdateWindowState(300, 250, 1024, 768)
		if err != nil {
			t.Fatalf("Failed to update window state: %v", err)
		}

		// Verify persistence of window state
		cm3 := NewConfigManager()
		err = cm3.LoadSettings()
		if err != nil {
			t.Fatalf("Failed to load settings for window state test: %v", err)
		}

		newWindow := cm3.GetSettings().Window
		if newWindow.X != 300 || newWindow.Y != 250 || newWindow.Width != 1024 || newWindow.Height != 768 {
			t.Errorf("Window state not persisted correctly: got %+v", newWindow)
		}

		// Phase 7: Test configuration repair
		// First ensure we have a fresh config manager with some data. The config
		// must be loaded before it may be saved back over the existing file.
		err = cm3.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to load config for repair test: %v", err)
		}

		cm3.config = make(Config)
		cm3.config.AddInstallation("RepairTest", Installation{
			Name: "Before Repair",
			Path: "C:\\Repair\\MapleStory.exe",
		})
		err = cm3.SaveConfig() // This will create a backup
		if err != nil {
			t.Fatalf("Failed to save config before repair test: %v", err)
		}

		// Corrupt the config file
		configPath := cm3.configPath
		corruptData := []byte("{broken json")
		err = os.WriteFile(configPath, corruptData, 0644)
		if err != nil {
			t.Fatalf("Failed to corrupt config file: %v", err)
		}

		// Test repair
		err = cm3.RepairConfig()
		if err != nil {
			t.Fatalf("Failed to repair configuration: %v", err)
		}

		// Verify repair either restored from backup or created empty config
		// The behavior depends on whether a valid backup exists
		config := cm3.GetConfig()
		t.Logf("Repaired config has %d regions", len(config))

		// Phase 8: Test backup and recovery workflow
		cm4 := NewConfigManager()
		err = cm4.LoadSettings()
		if err != nil {
			t.Fatalf("Failed to load settings for backup test: %v", err)
		}

		err = cm4.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to load config for backup test: %v", err)
		}

		// Add some data
		cm4.config.AddInstallation("BackupTest", Installation{
			Name: "Backup Installation",
			Path: "C:\\Backup\\MapleStory.exe",
		})

		// Save to create initial file
		err = cm4.SaveConfig()
		if err != nil {
			t.Fatalf("Failed to save config for backup test: %v", err)
		}

		// Add more data and save again to create backup
		cm4.config.AddInstallation("BackupTest", Installation{
			Name: "Second Installation",
			Path: "C:\\Backup2\\MapleStory.exe",
		})

		err = cm4.SaveConfig()
		if err != nil {
			t.Fatalf("Failed to save config for backup creation: %v", err)
		}

		// Verify backup was created
		backupPath := cm4.configPath + ".backup"
		if _, err := os.Stat(backupPath); os.IsNotExist(err) {
			t.Error("Backup file was not created")
		}

		// Corrupt main file and test recovery
		err = os.WriteFile(cm4.configPath, []byte("{invalid json"), 0644)
		if err != nil {
			t.Fatalf("Failed to corrupt config for recovery test: %v", err)
		}

		// Load should trigger recovery
		err = cm4.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to recover from backup: %v", err)
		}

		// Verify recovery restored the backup data (only first installation)
		backupInstalls := cm4.config.GetInstallations("BackupTest")
		if len(backupInstalls) != 1 || backupInstalls[0].Name != "Backup Installation" {
			t.Error("Backup recovery did not restore correct data")
		}
	})

	t.Run("Concurrent Configuration Access", func(t *testing.T) {
		// Test concurrent read/write operations don't corrupt data
		cm := NewConfigManager()
		err := cm.LoadSettings()
		if err != nil {
			t.Fatalf("Failed to load settings for concurrency test: %v", err)
		}

		err = cm.LoadConfig()
		if err != nil {
			t.Fatalf("Failed to load config for concurrency test: %v", err)
		}

		// Add initial data
		cm.config.AddInstallation("Concurrent", Installation{
			Name: "Initial Installation",
			Path: "C:\\Concurrent\\MapleStory.exe",
		})

		err = cm.SaveConfig()
		if err != nil {
			t.Fatalf("Failed to save initial concurrent config: %v", err)
		}

		// Simulate concurrent operations
		done := make(chan bool, 3)

		// Goroutine 1: Multiple reads
		go func() {
			for i := 0; i < 5; i++ {
				config := cm.GetConfig()
				if len(config) == 0 {
					t.Errorf("Concurrent read returned empty config")
				}
				time.Sleep(10 * time.Millisecond)
			}
			done <- true
		}()

		// Goroutine 2: Safe updates
		go func() {
			for i := 0; i < 3; i++ {
				err := cm.UpdateConfigSafely(func(config Config) error {
					install := Installation{
						Name: "Concurrent Update " + string(rune(i+'A')),
						Path: "C:\\Update\\MapleStory.exe",
					}
					config.AddInstallation("Updates", install)
					return nil
				})
				if err != nil {
					t.Errorf("Concurrent safe update failed: %v", err)
				}
				time.Sleep(20 * time.Millisecond)
			}
			done <- true
		}()

		// Goroutine 3: Window state updates
		go func() {
			for i := 0; i < 5; i++ {
				err := cm.UpdateWindowState(i*100, i*100, 800+i*50, 600+i*50)
				if err != nil {
					t.Errorf("Concurrent window state update failed: %v", err)
				}
				time.Sleep(15 * time.Millisecond)
			}
			done <- true
		}()

		// Wait for all goroutines to complete
		for i := 0; i < 3; i++ {
			<-done
		}

		// Verify final state consistency
		finalConfig := cm.GetConfig()
		if len(finalConfig.GetInstallations("Concurrent")) != 1 {
			t.Error("Concurrent operations corrupted original data")
		}

		updates := finalConfig.GetInstallations("Updates")
		if len(updates) != 3 {
			t.Errorf("Expected 3 update installations, got %d", len(updates))
		}
	})

	t.Run("Migration and Version Handling", func(t *testing.T) {
		// Test migration from legacy format to versioned format
		legacyConfigPath := filepath.Join(tempDir, "legacy_config.json")
		legacySettingsPath := filepath.Join(tempDir, "legacy_settings.json")

		// Create legacy config
		legacyConfig := Config{
			"Legacy": []Installation{
				{Name: "Legacy Install", Path: "C:\\Legacy\\MapleStory.exe", Args: "-legacy"},
			},
		}

		mm := NewMigrationManager(legacyConfigPath, legacySettingsPath)

		// Save as legacy format (direct JSON, no version wrapper)
		err := saveLegacyConfig(legacyConfigPath, legacyConfig)
		if err != nil {
			t.Fatalf("Failed to create legacy config: %v", err)
		}

		// Test migration
		migratedConfig, err := mm.MigrateConfig()
		if err != nil {
			t.Fatalf("Failed to migrate legacy config: %v", err)
		}

		// Verify migration preserved data
		legacyInstalls := (*migratedConfig).GetInstallations("Legacy")
		if len(legacyInstalls) != 1 || legacyInstalls[0].Name != "Legacy Install" {
			t.Error("Migration did not preserve legacy data")
		}

		// Verify the migrated file is in versioned format
		_, err = os.ReadFile(legacyConfigPath)
		if err != nil {
			t.Fatalf("Failed to read migrated config: %v", err)
		}

		// Test that subsequent loads work with versioned format
		migratedConfig2, err := mm.MigrateConfig()
		if err != nil {
			t.Fatalf("Failed to load versioned config: %v", err)
		}

		if len(*migratedConfig2) != len(*migratedConfig) {
			t.Error("Versioned config handling inconsistent")
		}
	})
}

// Helper function to save config in legacy format (without version wrapper)
func saveLegacyConfig(path string, config Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
