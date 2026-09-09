package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ConfigManager handles loading, saving, and managing the configuration files
type ConfigManager struct {
	// mu guards every field below it. Config is a map, and every bound method
	// on App is callable concurrently from the frontend, so an unguarded
	// read/write pair is a fatal runtime error rather than a recoverable panic.
	// Methods whose name ends in Locked expect the caller to already hold it.
	mu sync.RWMutex
	// settingsManager is the single owner of settings.json; ConfigManager
	// delegates rather than keeping a second copy in a second format
	settingsManager *SettingsManager
	config          Config
	configPath      string
	// loaded is true once config.json has either been read successfully or been
	// written by this manager. While it is false the in-memory config is not
	// authoritative and must never be written over an existing file.
	loaded bool
	// loadErr holds the last LoadConfig failure so it can be surfaced to the
	// user; a log line is invisible in a tray application.
	loadErr error
}

// NewConfigManager creates a new configuration manager with its own settings manager
func NewConfigManager() *ConfigManager {
	return NewConfigManagerWithSettings(NewSettingsManager())
}

// NewConfigManagerWithSettings creates a configuration manager that shares an
// existing settings manager, so both see the same settings state
func NewConfigManagerWithSettings(settingsManager *SettingsManager) *ConfigManager {
	return &ConfigManager{
		settingsManager: settingsManager,
		config:          make(Config),
	}
}

// GetSettingsManager returns the settings manager that owns settings.json
func (cm *ConfigManager) GetSettingsManager() *SettingsManager {
	return cm.settingsManager
}

// LoadSettings loads the settings.json file from %APPDATA%/MapleLauncher/settings.json with migration
func (cm *ConfigManager) LoadSettings() error {
	if err := cm.settingsManager.Load(); err != nil {
		return err
	}

	configPath := cm.settingsManager.GetConfigPath()

	cm.mu.Lock()
	defer cm.mu.Unlock()

	cm.configPath = configPath
	return nil
}

// SaveSettings saves the current settings to settings.json with versioning
func (cm *ConfigManager) SaveSettings() error {
	return cm.settingsManager.Save()
}

// LoadConfig loads the config.json file containing MapleStory installations with migration and recovery
// It records the outcome on the manager: only a successful load marks the
// in-memory configuration as authoritative and therefore safe to write back.
func (cm *ConfigManager) LoadConfig() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	return cm.reloadConfigLocked()
}

// reloadConfigLocked loads the configuration and records the outcome.
// The caller must hold cm.mu for writing.
func (cm *ConfigManager) reloadConfigLocked() error {
	err := cm.loadConfigLocked()
	cm.loadErr = err
	if err == nil {
		cm.loaded = true
	}
	return err
}

// loadConfigLocked reads, migrates and validates config.json into cm.config.
// The caller must hold cm.mu for writing.
func (cm *ConfigManager) loadConfigLocked() error {
	if cm.configPath == "" {
		return fmt.Errorf("config path not set, load settings first")
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(cm.configPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Use migration manager to load and migrate configuration
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	migrationManager := NewMigrationManager(cm.configPath, settingsPath)

	// Attempt to migrate configuration
	migratedConfig, err := migrationManager.MigrateConfig()
	if err != nil {
		// If migration fails, try recovery from backup
		if recoveryErr := cm.recoverFromBackup(); recoveryErr != nil {
			return fmt.Errorf("config migration failed and recovery failed: %w (original error: %v)", recoveryErr, err)
		}

		// Retry migration after recovery
		migratedConfig, err = migrationManager.MigrateConfig()
		if err != nil {
			return fmt.Errorf("config migration failed after recovery: %w", err)
		}
	}

	cm.config = *migratedConfig

	// Validate the loaded configuration
	if err := cm.validateConfigLocked(); err != nil {
		// If validation fails, try recovery as last resort
		if recoveryErr := cm.recoverFromBackup(); recoveryErr != nil {
			return fmt.Errorf("loaded configuration is invalid and recovery failed: %w (original error: %v)", recoveryErr, err)
		}

		// Retry migration and validation after recovery
		migratedConfig, err = migrationManager.MigrateConfig()
		if err != nil {
			return fmt.Errorf("config migration failed after recovery: %w", err)
		}

		cm.config = *migratedConfig
		if err := cm.validateConfigLocked(); err != nil {
			return fmt.Errorf("configuration is still invalid after recovery: %w", err)
		}
	}

	return nil
}

// SaveConfig saves the current configuration to config.json with atomic write and versioning
func (cm *ConfigManager) SaveConfig() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	return cm.saveConfigLocked()
}

// saveConfigLocked performs the versioned atomic write.
// The caller must hold cm.mu for writing.
func (cm *ConfigManager) saveConfigLocked() error {
	if cm.configPath == "" {
		return fmt.Errorf("config path not set")
	}

	// Never write an in-memory configuration that was never successfully loaded
	// over an existing file. Loading is allowed to fail and the app keeps
	// running with an empty config, but that empty config must not reach disk.
	if !cm.loaded {
		if _, err := os.Stat(cm.configPath); err == nil {
			return fmt.Errorf("refusing to overwrite %s: the existing configuration could not be loaded and would be replaced with an empty one; repair or move the file, then restart", cm.configPath)
		}
	}

	// Validate configuration before saving
	if err := cm.validateConfigLocked(); err != nil {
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

	// Use migration manager to save versioned config
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	migrationManager := NewMigrationManager(cm.configPath, settingsPath)

	// Perform atomic versioned write
	if err := cm.atomicWriteVersionedConfig(migrationManager); err != nil {
		return fmt.Errorf("failed to write versioned config file: %w", err)
	}

	// The file on disk is now this manager's own output, so it is authoritative
	cm.loaded = true

	return nil
}

// GetConfig returns a snapshot of the current configuration. The manager's own
// map is never handed out: Config is a map and its mutating methods have value
// receivers, so a caller holding the live map could read or write it long after
// the manager's lock was released, which is exactly the race the lock exists to
// prevent. Callers that need to change the configuration must go through
// UpdateConfigSafely.
func (cm *ConfigManager) GetConfig() Config {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return cm.config.clone()
}

// IsLoaded reports whether the configuration on disk has been successfully
// loaded (or written) by this manager
func (cm *ConfigManager) IsLoaded() bool {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return cm.loaded
}

// LoadError returns the last configuration load failure, or nil if the
// configuration loaded successfully
func (cm *ConfigManager) LoadError() error {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return cm.loadErr
}

// GetSettings returns a copy of the current settings. As with GetConfig the
// settings manager's own value is never shared, so mutating the result has no
// effect on the manager.
func (cm *ConfigManager) GetSettings() *Settings {
	settings := cm.settingsManager.GetSettings()
	return &settings
}

// SetConfigPath updates the config file path in settings
func (cm *ConfigManager) SetConfigPath(path string) error {
	cm.mu.Lock()
	cm.configPath = path
	cm.mu.Unlock()

	return cm.settingsManager.SetConfigPath(path)
}

// UpdateWindowState updates the window state in settings
func (cm *ConfigManager) UpdateWindowState(x, y, width, height int) error {
	return cm.settingsManager.UpdateWindowState(x, y, width, height)
}

// SetMinimizeToTrayOnClose updates the minimize to tray setting
func (cm *ConfigManager) SetMinimizeToTrayOnClose(minimize bool) error {
	return cm.settingsManager.SetMinimizeToTrayOnClose(minimize)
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

// validateConfigLocked validates the current configuration structure.
// The caller must hold cm.mu.
func (cm *ConfigManager) validateConfigLocked() error {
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

// validateConfigData validates raw config file data (supports both versioned and legacy formats)
func (cm *ConfigManager) validateConfigData(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("config file is empty")
	}

	// Check if the data contains valid JSON structure
	var temp interface{}
	if err := json.Unmarshal(data, &temp); err != nil {
		return fmt.Errorf("invalid JSON format: %w", err)
	}

	// Try to parse as versioned config first
	var wrapper ConfigWrapper
	if err := json.Unmarshal(data, &wrapper); err == nil {
		// Check if this is actually a legacy config that parsed as a wrapper
		if wrapper.Version == 0 && wrapper.Data == nil {
			// This is a legacy config, validate as such
			var tempConfig Config
			if err := json.Unmarshal(data, &tempConfig); err != nil {
				return fmt.Errorf("invalid legacy config structure: %w", err)
			}
		} else {
			// This is a versioned config, validate version
			if err := ValidateConfigVersion(wrapper.Version); err != nil {
				return fmt.Errorf("invalid config version: %w", err)
			}
		}
		return nil
	}

	// If it doesn't parse as versioned config, try as legacy
	var tempConfig Config
	if err := json.Unmarshal(data, &tempConfig); err != nil {
		return fmt.Errorf("invalid config structure: %w", err)
	}

	return nil
}

// createBackup creates a backup of the existing config file.
// The caller must hold cm.mu.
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

	// Never replace an existing backup with a file that does not parse. The
	// backup is the only copy left once a config file has been corrupted.
	if err := cm.validateConfigData(data); err != nil {
		return nil
	}

	// Write backup file
	if err := os.WriteFile(backupPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write backup file: %w", err)
	}

	return nil
}

// atomicWriteConfig performs an atomic write of the configuration.
// The caller must hold cm.mu.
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

// atomicWriteVersionedConfig performs an atomic write of the versioned configuration.
// The caller must hold cm.mu.
func (cm *ConfigManager) atomicWriteVersionedConfig(migrationManager *MigrationManager) error {
	// Write to temporary file first using migration manager
	tempPath := cm.configPath + ".tmp"

	// Create temporary migration manager for temp file
	tempMigrationManager := NewMigrationManager(tempPath, migrationManager.settingsPath)

	if err := tempMigrationManager.SaveVersionedConfig(cm.config); err != nil {
		return fmt.Errorf("failed to write versioned temporary file: %w", err)
	}

	// Verify the temporary file can be read back and migrated correctly
	if err := cm.validateVersionedTempFile(tempPath); err != nil {
		os.Remove(tempPath) // Clean up failed temp file
		return fmt.Errorf("versioned temporary file validation failed: %w", err)
	}

	// Atomic move: replace original with temp file
	if err := os.Rename(tempPath, cm.configPath); err != nil {
		os.Remove(tempPath) // Clean up temp file
		return fmt.Errorf("failed to move temporary file to final location: %w", err)
	}

	return nil
}

// validateVersionedTempFile validates that a versioned temporary file can be read and parsed correctly
func (cm *ConfigManager) validateVersionedTempFile(tempPath string) error {
	data, err := os.ReadFile(tempPath)
	if err != nil {
		return fmt.Errorf("failed to read temporary file: %w", err)
	}

	// Try to parse as versioned config
	var wrapper ConfigWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return fmt.Errorf("temporary file contains invalid versioned JSON: %w", err)
	}

	// Validate version
	if err := ValidateConfigVersion(wrapper.Version); err != nil {
		return fmt.Errorf("temporary file contains invalid version: %w", err)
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

// recoverFromBackup attempts to restore the configuration from a backup file.
// The caller must hold cm.mu.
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

// GetConfigWithValidation returns a snapshot of the configuration after
// validating it. As with GetConfig the result is a copy, never the live map.
func (cm *ConfigManager) GetConfigWithValidation() (Config, error) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	if err := cm.validateConfigLocked(); err != nil {
		return nil, err
	}
	return cm.config.clone(), nil
}

// UpdateConfigSafely performs a safe update of the configuration with rollback
// capability. The update function runs against the manager's live map while the
// write lock is held, so it must not retain the map or call back into the
// manager.
func (cm *ConfigManager) UpdateConfigSafely(updateFunc func(Config) error) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	// Create a backup of the current config
	originalConfig := cm.config.clone()

	// Apply the update
	if err := updateFunc(cm.config); err != nil {
		// Rollback on error
		cm.config = originalConfig
		return fmt.Errorf("configuration update failed, rolled back: %w", err)
	}

	// Validate the updated configuration
	if err := cm.validateConfigLocked(); err != nil {
		// Rollback on validation failure
		cm.config = originalConfig
		return fmt.Errorf("updated configuration is invalid, rolled back: %w", err)
	}

	// Save the updated configuration
	if err := cm.saveConfigLocked(); err != nil {
		// Rollback on save failure
		cm.config = originalConfig
		return fmt.Errorf("failed to save updated configuration, rolled back: %w", err)
	}

	return nil
}

// RepairConfig attempts to repair a corrupted configuration
func (cm *ConfigManager) RepairConfig() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	// Try to load the config and identify issues
	if err := cm.reloadConfigLocked(); err == nil {
		return nil // Config is fine
	}

	// Try recovery from backup first
	if err := cm.recoverFromBackup(); err == nil {
		return cm.reloadConfigLocked()
	}

	// If backup recovery fails, create a new empty config. This is the one place
	// where replacing an unreadable file is the intent rather than a bug.
	cm.config = make(Config)
	cm.loaded = true
	if err := cm.saveConfigLocked(); err != nil {
		return fmt.Errorf("failed to create new config file: %w", err)
	}

	return nil
}
