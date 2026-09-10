package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigManager_LoadAndSave(t *testing.T) {
	// Create a temporary directory for testing
	tempDir, err := os.MkdirTemp("", "maplauncher_config_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Override APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	// Test creating a new config manager
	cm := NewConfigManager()
	if cm == nil {
		t.Fatal("NewConfigManager returned nil")
	}

	// Test loading settings and config
	err = cm.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	err = cm.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Add some test data
	installation := Installation{
		Name: "TestInstallation",
		Path: "C:\\Test\\MapleStory.exe",
		Icon: "C:\\Test\\icon.png",
		Args: "-windowed",
	}

	cm.config.AddInstallation("TestRegion", installation)

	// Test saving
	err = cm.SaveConfig()
	if err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Verify file was created
	configPath := cm.configPath
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Fatal("Config file was not created")
	}

	// Test loading the saved config
	cm2 := NewConfigManager()
	err = cm2.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings in second manager: %v", err)
	}

	err = cm2.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load saved config: %v", err)
	}

	// Verify data integrity
	installations := cm2.config.GetInstallations("TestRegion")
	if len(installations) != 1 {
		t.Errorf("Expected 1 installation, got %d", len(installations))
	}

	if installations[0].Name != installation.Name {
		t.Errorf("Expected name '%s', got '%s'", installation.Name, installations[0].Name)
	}
}

func TestConfigManager_AtomicWrite(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_atomic_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	err = cm.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Add valid data
	installation := Installation{
		Name: "ValidInstallation",
		Path: "C:\\Valid\\MapleStory.exe",
		Args: "-test",
	}
	cm.config.AddInstallation("ValidRegion", installation)

	// First save to create the original file
	err = cm.SaveConfig()
	if err != nil {
		t.Fatalf("Failed to save initial config: %v", err)
	}

	// Add more data for second save
	installation2 := Installation{
		Name: "AnotherInstallation",
		Path: "C:\\Another\\MapleStory.exe",
	}
	cm.config.AddInstallation("AnotherRegion", installation2)

	// Second save should create backup of first file
	err = cm.SaveConfig()
	if err != nil {
		t.Fatalf("Failed to save updated config: %v", err)
	}

	// Verify that backup was created (after second save)
	backupPath := cm.configPath + ".backup"
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		t.Error("Backup file was not created after second save")
	}

	// Verify no temp file is left behind
	tempPath := cm.configPath + ".tmp"
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Error("Temporary file was not cleaned up")
	}
}

func TestConfigManager_Validation(t *testing.T) {
	cm := NewConfigManager()

	// Test with invalid data - empty names
	invalidInstallation := Installation{
		Name: "",
		Path: "C:\\Test\\MapleStory.exe",
	}
	cm.config.AddInstallation("TestRegion", invalidInstallation)

	err := cm.validateConfigLocked()
	if err == nil {
		t.Error("Expected validation error for empty installation name")
	}

	// Test with invalid data - empty path
	cm.config = make(Config)
	invalidInstallation2 := Installation{
		Name: "TestName",
		Path: "",
	}
	cm.config.AddInstallation("TestRegion", invalidInstallation2)

	err = cm.validateConfigLocked()
	if err == nil {
		t.Error("Expected validation error for empty installation path")
	}

	// Test with invalid icon format
	cm.config = make(Config)
	invalidInstallation3 := Installation{
		Name: "TestName",
		Path: "C:\\Test\\MapleStory.exe",
		Icon: "C:\\Test\\icon.jpg", // Should be PNG
	}
	cm.config.AddInstallation("TestRegion", invalidInstallation3)

	err = cm.validateConfigLocked()
	if err == nil {
		t.Error("Expected validation error for invalid icon format")
	}

	// Test with valid data
	cm.config = make(Config)
	validInstallation := Installation{
		Name: "ValidName",
		Path: "C:\\Valid\\MapleStory.exe",
		Icon: "C:\\Valid\\icon.png",
		Args: "-windowed",
	}
	cm.config.AddInstallation("ValidRegion", validInstallation)

	err = cm.validateConfigLocked()
	if err != nil {
		t.Errorf("Unexpected validation error for valid config: %v", err)
	}
}

func TestConfigManager_BackupAndRecovery(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_backup_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	err = cm.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Create initial valid config
	installation := Installation{
		Name: "TestInstallation",
		Path: "C:\\Test\\MapleStory.exe",
	}
	cm.config.AddInstallation("TestRegion", installation)

	err = cm.SaveConfig()
	if err != nil {
		t.Fatalf("Failed to save initial config: %v", err)
	}

	// Save again to create a backup
	installation2 := Installation{
		Name: "SecondInstallation",
		Path: "C:\\Second\\MapleStory.exe",
	}
	cm.config.AddInstallation("SecondRegion", installation2)

	err = cm.SaveConfig()
	if err != nil {
		t.Fatalf("Failed to save updated config: %v", err)
	}

	// Verify backup was created
	backupPath := cm.configPath + ".backup"
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		t.Error("Backup file was not created")
	}

	// Corrupt the main config file
	corruptData := []byte("{invalid json")
	err = os.WriteFile(cm.configPath, corruptData, 0644)
	if err != nil {
		t.Fatalf("Failed to corrupt config file: %v", err)
	}

	// Try to load - should recover from backup
	err = cm.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to recover from backup: %v", err)
	}

	// Verify data was recovered
	installations := cm.config.GetInstallations("TestRegion")
	if len(installations) != 1 {
		t.Errorf("Expected 1 installation after recovery, got %d", len(installations))
	}

	if installations[0].Name != installation.Name {
		t.Errorf("Expected name '%s' after recovery, got '%s'", installation.Name, installations[0].Name)
	}
}

func TestConfigManager_UpdateConfigSafely(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_safe_update_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	err = cm.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Add initial data
	installation := Installation{
		Name: "OriginalInstallation",
		Path: "C:\\Original\\MapleStory.exe",
	}
	cm.config.AddInstallation("OriginalRegion", installation)

	// Test successful update
	err = cm.UpdateConfigSafely(func(config Config) error {
		newInstallation := Installation{
			Name: "NewInstallation",
			Path: "C:\\New\\MapleStory.exe",
		}
		config.AddInstallation("NewRegion", newInstallation)
		return nil
	})

	if err != nil {
		t.Fatalf("Safe update failed: %v", err)
	}

	// Verify update was applied
	if len(cm.config.GetRegions()) != 2 {
		t.Error("Expected 2 regions after successful update")
	}

	// Test update that causes validation error (should rollback)
	err = cm.UpdateConfigSafely(func(config Config) error {
		invalidInstallation := Installation{
			Name: "", // Invalid empty name
			Path: "C:\\Invalid\\MapleStory.exe",
		}
		config.AddInstallation("InvalidRegion", invalidInstallation)
		return nil
	})

	if err == nil {
		t.Error("Expected error for update with invalid data")
	}

	// Verify rollback - should still have 2 regions
	if len(cm.config.GetRegions()) != 2 {
		t.Error("Config was not properly rolled back after validation failure")
	}
}

func TestConfigManager_RepairConfig(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_repair_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	err = cm.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Create a corrupted config file
	corruptData := []byte("{broken json")
	if cm.configPath == "" {
		// Set a test config path if not set
		testConfigPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
		cm.configPath = testConfigPath
		cm.GetSettings().ConfigPath = testConfigPath
	}
	configDir := filepath.Dir(cm.configPath)
	err = os.MkdirAll(configDir, 0755)
	if err != nil {
		t.Fatalf("Failed to create config dir: %v", err)
	}

	err = os.WriteFile(cm.configPath, corruptData, 0644)
	if err != nil {
		t.Fatalf("Failed to write corrupt config: %v", err)
	}

	// Remove backup file to simulate complete corruption
	backupPath := cm.configPath + ".backup"
	os.Remove(backupPath)

	// Test repair - should create new empty config
	err = cm.RepairConfig()
	if err != nil {
		t.Fatalf("Failed to repair config: %v", err)
	}

	// Verify new empty config was created
	if len(cm.config) != 0 {
		t.Error("Expected empty config after repair")
	}

	// Verify file exists and is valid versioned JSON
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		t.Fatalf("Failed to read repaired config: %v", err)
	}

	var wrapper ConfigWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		t.Fatalf("Repaired config is not valid versioned JSON: %v", err)
	}

	// Verify it's the correct version and empty
	if wrapper.Version != CurrentConfigVersion {
		t.Errorf("Expected version %d, got %d", CurrentConfigVersion, wrapper.Version)
	}
	if len(wrapper.Data) != 0 {
		t.Error("Expected empty config data after repair")
	}
}

func TestConfigManager_GetConfigWithValidation(t *testing.T) {
	cm := NewConfigManager()

	// Test with valid config
	validInstallation := Installation{
		Name: "ValidInstallation",
		Path: "C:\\Valid\\MapleStory.exe",
		Icon: "C:\\Valid\\icon.png",
	}
	cm.config.AddInstallation("ValidRegion", validInstallation)

	config, err := cm.GetConfigWithValidation()
	if err != nil {
		t.Fatalf("Unexpected error for valid config: %v", err)
	}

	if len(config) != 1 {
		t.Error("Expected 1 region in validated config")
	}

	// Test with invalid config
	invalidInstallation := Installation{
		Name: "", // Invalid empty name
		Path: "C:\\Invalid\\MapleStory.exe",
	}
	cm.config.AddInstallation("InvalidRegion", invalidInstallation)

	_, err = cm.GetConfigWithValidation()
	if err == nil {
		t.Error("Expected validation error for invalid config")
	}
}
