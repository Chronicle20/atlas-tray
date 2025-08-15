package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ConfigManager handles loading, saving, and managing the configuration files
type ConfigManager struct {
	settings   *Settings
	config     Config
	configPath string
}

// NewConfigManager creates a new configuration manager
func NewConfigManager() *ConfigManager {
	return &ConfigManager{
		settings: DefaultSettings(),
		config:   make(Config),
	}
}

// LoadSettings loads the settings.json file from %APPDATA%/MapleLauncher/settings.json
func (cm *ConfigManager) LoadSettings() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	// If settings file doesn't exist, create with defaults
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		// Set default config path
		defaultConfigPath, err := getDefaultConfigPath()
		if err != nil {
			return fmt.Errorf("failed to get default config path: %w", err)
		}
		cm.settings.ConfigPath = defaultConfigPath
		cm.configPath = defaultConfigPath

		// Save default settings
		return cm.SaveSettings()
	}

	// Load existing settings
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return fmt.Errorf("failed to read settings file: %w", err)
	}

	if err := json.Unmarshal(data, cm.settings); err != nil {
		return fmt.Errorf("failed to unmarshal settings: %w", err)
	}

	cm.configPath = cm.settings.ConfigPath
	return nil
}

// SaveSettings saves the current settings to settings.json
func (cm *ConfigManager) SaveSettings() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	data, err := json.MarshalIndent(cm.settings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write settings file: %w", err)
	}

	return nil
}

// LoadConfig loads the config.json file containing MapleStory installations with recovery
func (cm *ConfigManager) LoadConfig() error {
	if cm.configPath == "" {
		return fmt.Errorf("config path not set, load settings first")
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(cm.configPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// If config file doesn't exist, create an empty one
	if _, err := os.Stat(cm.configPath); os.IsNotExist(err) {
		cm.config = make(Config)
		return cm.SaveConfig()
	}

	// Load existing config with error recovery
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// Validate file content before unmarshaling
	if err := cm.validateConfigData(data); err != nil {
		// Try to recover from backup
		if recoveryErr := cm.recoverFromBackup(); recoveryErr != nil {
			return fmt.Errorf("config file is corrupted and recovery failed: %w (original error: %v)", recoveryErr, err)
		}
		// Load the recovered config
		data, err = os.ReadFile(cm.configPath)
		if err != nil {
			return fmt.Errorf("failed to read recovered config file: %w", err)
		}
	}

	var tempConfig Config
	if err := json.Unmarshal(data, &tempConfig); err != nil {
		// Try to recover from backup
		if recoveryErr := cm.recoverFromBackup(); recoveryErr != nil {
			return fmt.Errorf("failed to unmarshal config and recovery failed: %w (original error: %v)", recoveryErr, err)
		}
		// Try unmarshaling again after recovery
		data, err = os.ReadFile(cm.configPath)
		if err != nil {
			return fmt.Errorf("failed to read recovered config file: %w", err)
		}
		if err := json.Unmarshal(data, &tempConfig); err != nil {
			return fmt.Errorf("failed to unmarshal recovered config: %w", err)
		}
	}

	cm.config = tempConfig

	// Validate the loaded configuration
	if err := cm.validateConfig(); err != nil {
		return fmt.Errorf("loaded configuration is invalid: %w", err)
	}

	return nil
}

// SaveConfig saves the current configuration to config.json with atomic write
func (cm *ConfigManager) SaveConfig() error {
	if cm.configPath == "" {
		return fmt.Errorf("config path not set")
	}

	// Validate configuration before saving
	if err := cm.validateConfig(); err != nil {
		return fmt.Errorf("configuration validation failed: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(cm.configPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Create backup if file exists
	if err := cm.createBackup(); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	// Perform atomic write
	if err := cm.atomicWriteConfig(); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// GetConfig returns the current configuration
func (cm *ConfigManager) GetConfig() Config {
	return cm.config
}

// GetSettings returns the current settings
func (cm *ConfigManager) GetSettings() *Settings {
	return cm.settings
}

// SetConfigPath updates the config file path in settings
func (cm *ConfigManager) SetConfigPath(path string) error {
	cm.settings.ConfigPath = path
	cm.configPath = path
	return cm.SaveSettings()
}

// UpdateWindowState updates the window state in settings
func (cm *ConfigManager) UpdateWindowState(x, y, width, height int) error {
	cm.settings.Window.X = x
	cm.settings.Window.Y = y
	cm.settings.Window.Width = width
	cm.settings.Window.Height = height
	return cm.SaveSettings()
}

// SetMinimizeToTrayOnClose updates the minimize to tray setting
func (cm *ConfigManager) SetMinimizeToTrayOnClose(minimize bool) error {
	cm.settings.MinimizeToTrayOnClose = minimize
	return cm.SaveSettings()
}

// getSettingsPath returns the path to the settings.json file
func getSettingsPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "", fmt.Errorf("APPDATA environment variable not set")
	}
	return filepath.Join(appData, "MapleLauncher", "settings.json"), nil
}

// getDefaultConfigPath returns the default path for config.json
func getDefaultConfigPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "", fmt.Errorf("APPDATA environment variable not set")
	}
	return filepath.Join(appData, "MapleLauncher", "config.json"), nil
}

// validateConfig validates the current configuration structure
func (cm *ConfigManager) validateConfig() error {
	var errors []string

	// Check for valid regions and installations
	for region, installations := range cm.config {
		if strings.TrimSpace(region) == "" {
			errors = append(errors, "empty region name found")
			continue
		}

		for i, installation := range installations {
			if strings.TrimSpace(installation.Name) == "" {
				errors = append(errors, fmt.Sprintf("empty installation name in region '%s' at index %d", region, i))
			}
			if strings.TrimSpace(installation.Path) == "" {
				errors = append(errors, fmt.Sprintf("empty installation path for '%s' in region '%s'", installation.Name, region))
			}
			if installation.Icon != "" && !strings.HasSuffix(strings.ToLower(installation.Icon), ".png") {
				errors = append(errors, fmt.Sprintf("invalid icon file format for '%s' in region '%s' (must be PNG)", installation.Name, region))
			}
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed: %s", strings.Join(errors, "; "))
	}

	return nil
}

// validateConfigData validates raw config file data
func (cm *ConfigManager) validateConfigData(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("config file is empty")
	}

	// Check if the data contains valid JSON structure
	var temp interface{}
	if err := json.Unmarshal(data, &temp); err != nil {
		return fmt.Errorf("invalid JSON format: %w", err)
	}

	// Check if it's a valid config structure
	var tempConfig Config
	if err := json.Unmarshal(data, &tempConfig); err != nil {
		return fmt.Errorf("invalid config structure: %w", err)
	}

	return nil
}

// createBackup creates a backup of the existing config file
func (cm *ConfigManager) createBackup() error {
	if _, err := os.Stat(cm.configPath); os.IsNotExist(err) {
		// No existing file to backup
		return nil
	}

	backupPath := cm.configPath + ".backup"
	
	// Read original file
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		return fmt.Errorf("failed to read original config for backup: %w", err)
	}

	// Write backup file
	if err := os.WriteFile(backupPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write backup file: %w", err)
	}

	return nil
}

// atomicWriteConfig performs an atomic write of the configuration
func (cm *ConfigManager) atomicWriteConfig() error {
	data, err := json.MarshalIndent(cm.config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Write to temporary file first
	tempPath := cm.configPath + ".tmp"
	if err := os.WriteFile(tempPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write temporary file: %w", err)
	}

	// Verify the temporary file can be read back
	if err := cm.validateTempFile(tempPath); err != nil {
		os.Remove(tempPath) // Clean up failed temp file
		return fmt.Errorf("temporary file validation failed: %w", err)
	}

	// Atomic move: replace original with temp file
	if err := os.Rename(tempPath, cm.configPath); err != nil {
		os.Remove(tempPath) // Clean up temp file
		return fmt.Errorf("failed to move temporary file to final location: %w", err)
	}

	return nil
}

// validateTempFile validates that a temporary file can be read and parsed correctly
func (cm *ConfigManager) validateTempFile(tempPath string) error {
	data, err := os.ReadFile(tempPath)
	if err != nil {
		return fmt.Errorf("failed to read temporary file: %w", err)
	}

	var testConfig Config
	if err := json.Unmarshal(data, &testConfig); err != nil {
		return fmt.Errorf("temporary file contains invalid JSON: %w", err)
	}

	return nil
}

// recoverFromBackup attempts to restore the configuration from a backup file
func (cm *ConfigManager) recoverFromBackup() error {
	backupPath := cm.configPath + ".backup"
	
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return fmt.Errorf("no backup file available")
	}

	// Validate backup file before restoring
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("failed to read backup file: %w", err)
	}

	if err := cm.validateConfigData(data); err != nil {
		return fmt.Errorf("backup file is also corrupted: %w", err)
	}

	// Restore from backup
	if err := os.WriteFile(cm.configPath, data, 0644); err != nil {
		return fmt.Errorf("failed to restore from backup: %w", err)
	}

	return nil
}

// GetConfigWithValidation returns the configuration after validating it
func (cm *ConfigManager) GetConfigWithValidation() (Config, error) {
	if err := cm.validateConfig(); err != nil {
		return nil, err
	}
	return cm.config, nil
}

// UpdateConfigSafely performs a safe update of the configuration with rollback capability
func (cm *ConfigManager) UpdateConfigSafely(updateFunc func(Config) error) error {
	// Create a backup of the current config
	originalConfig := make(Config)
	for region, installations := range cm.config {
		originalConfig[region] = make([]Installation, len(installations))
		copy(originalConfig[region], installations)
	}

	// Apply the update
	if err := updateFunc(cm.config); err != nil {
		// Rollback on error
		cm.config = originalConfig
		return fmt.Errorf("configuration update failed, rolled back: %w", err)
	}

	// Validate the updated configuration
	if err := cm.validateConfig(); err != nil {
		// Rollback on validation failure
		cm.config = originalConfig
		return fmt.Errorf("updated configuration is invalid, rolled back: %w", err)
	}

	// Save the updated configuration
	if err := cm.SaveConfig(); err != nil {
		// Rollback on save failure
		cm.config = originalConfig
		return fmt.Errorf("failed to save updated configuration, rolled back: %w", err)
	}

	return nil
}

// RepairConfig attempts to repair a corrupted configuration
func (cm *ConfigManager) RepairConfig() error {
	// Try to load the config and identify issues
	if err := cm.LoadConfig(); err == nil {
		return nil // Config is fine
	}

	// Try recovery from backup first
	if err := cm.recoverFromBackup(); err == nil {
		return cm.LoadConfig()
	}

	// If backup recovery fails, create a new empty config
	cm.config = make(Config)
	if err := cm.SaveConfig(); err != nil {
		return fmt.Errorf("failed to create new config file: %w", err)
	}

	return nil
}