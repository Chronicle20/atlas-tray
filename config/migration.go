package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// MigrationManager handles configuration and settings schema migrations
type MigrationManager struct {
	configPath   string
	settingsPath string
}

// NewMigrationManager creates a new migration manager
func NewMigrationManager(configPath, settingsPath string) *MigrationManager {
	return &MigrationManager{
		configPath:   configPath,
		settingsPath: settingsPath,
	}
}

// MigrateConfig migrates configuration file to the latest version
func (mm *MigrationManager) MigrateConfig() (*Config, error) {
	if _, err := os.Stat(mm.configPath); os.IsNotExist(err) {
		// No existing config file, return empty config
		config := make(Config)
		return &config, nil
	}

	data, err := os.ReadFile(mm.configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Try to parse as versioned config first
	var wrapper ConfigWrapper
	if err := json.Unmarshal(data, &wrapper); err == nil {
		// Check if this is actually a legacy config that parsed as a wrapper
		if wrapper.Version == 0 && wrapper.Data == nil {
			// This is a legacy config, fall through to legacy parsing
		} else {
			// Successfully parsed as versioned config
			if wrapper.Version > CurrentConfigVersion {
				return nil, fmt.Errorf("config version %d is newer than supported version %d", wrapper.Version, CurrentConfigVersion)
			}

			// Apply migrations if needed
			migratedData, err := mm.migrateConfigData(wrapper.Version, wrapper.Data)
			if err != nil {
				return nil, fmt.Errorf("failed to migrate config from version %d: %w", wrapper.Version, err)
			}

			config := Config(migratedData)
			return &config, nil
		}
	}

	// Try to parse as legacy config (version 0 - no version field)
	var legacyConfig Config
	if err := json.Unmarshal(data, &legacyConfig); err != nil {
		return nil, fmt.Errorf("failed to parse config file as legacy or versioned format: %w", err)
	}

	// Migrate legacy config to current version
	migratedData, err := mm.migrateConfigData(0, map[string][]Installation(legacyConfig))
	if err != nil {
		return nil, fmt.Errorf("failed to migrate legacy config: %w", err)
	}

	config := Config(migratedData)
	return &config, nil
}

// MigrateSettings migrates settings file to the latest version
func (mm *MigrationManager) MigrateSettings() (*Settings, error) {
	if _, err := os.Stat(mm.settingsPath); os.IsNotExist(err) {
		// No existing settings file, return default settings
		return DefaultSettings(), nil
	}

	data, err := os.ReadFile(mm.settingsPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read settings file: %w", err)
	}

	// Try to parse as versioned settings first. Seed Data with the same
	// defaults Settings.UnmarshalJSON applies, so a wrapper with a version but
	// no "data" key (or a "data" key that omits minimizeToTray) still ends up
	// with the documented default rather than the zero value silently
	// surviving to the next save.
	wrapper := SettingsWrapper{Data: Settings{MinimizeToTray: true}}
	if err := json.Unmarshal(data, &wrapper); err == nil {
		// Check if this is actually a legacy settings that parsed as a wrapper
		if wrapper.Version == 0 {
			// This might be a legacy settings, fall through to legacy parsing
		} else {
			// Successfully parsed as versioned settings
			if wrapper.Version > CurrentSettingsVersion {
				return nil, fmt.Errorf("settings version %d is newer than supported version %d", wrapper.Version, CurrentSettingsVersion)
			}

			// Apply migrations if needed
			migratedData, err := mm.migrateSettingsData(wrapper.Version, wrapper.Data)
			if err != nil {
				return nil, fmt.Errorf("failed to migrate settings from version %d: %w", wrapper.Version, err)
			}

			return &migratedData, nil
		}
	}

	// Try to parse as legacy settings (version 0 - no version field)
	var legacySettings Settings
	if err := json.Unmarshal(data, &legacySettings); err != nil {
		return nil, fmt.Errorf("failed to parse settings file as legacy or versioned format: %w", err)
	}

	// Migrate legacy settings to current version
	migratedData, err := mm.migrateSettingsData(0, legacySettings)
	if err != nil {
		return nil, fmt.Errorf("failed to migrate legacy settings: %w", err)
	}

	return &migratedData, nil
}

// SaveVersionedConfig saves configuration with version information
func (mm *MigrationManager) SaveVersionedConfig(config Config) error {
	wrapper := ConfigWrapper{
		Version: CurrentConfigVersion,
		Data:    map[string][]Installation(config),
	}

	data, err := json.MarshalIndent(wrapper, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal versioned config: %w", err)
	}

	if err := os.WriteFile(mm.configPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write versioned config: %w", err)
	}

	return nil
}

// SaveVersionedSettings saves settings with version information
func (mm *MigrationManager) SaveVersionedSettings(settings Settings) error {
	wrapper := SettingsWrapper{
		Version: CurrentSettingsVersion,
		Data:    settings,
	}

	data, err := json.MarshalIndent(wrapper, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal versioned settings: %w", err)
	}

	if err := os.WriteFile(mm.settingsPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write versioned settings: %w", err)
	}

	return nil
}

// migrateConfigData applies config migrations from source version to current version
func (mm *MigrationManager) migrateConfigData(fromVersion int, data map[string][]Installation) (map[string][]Installation, error) {
	currentData := data

	// Apply migrations sequentially from source version to current version
	for version := fromVersion; version < CurrentConfigVersion; version++ {
		var err error
		currentData, err = mm.applyConfigMigration(version, version+1, currentData)
		if err != nil {
			return nil, fmt.Errorf("failed to migrate config from version %d to %d: %w", version, version+1, err)
		}
	}

	return currentData, nil
}

// migrateSettingsData applies settings migrations from source version to current version
func (mm *MigrationManager) migrateSettingsData(fromVersion int, data Settings) (Settings, error) {
	currentData := data

	// Apply migrations sequentially from source version to current version
	for version := fromVersion; version < CurrentSettingsVersion; version++ {
		var err error
		currentData, err = mm.applySettingsMigration(version, version+1, currentData)
		if err != nil {
			return Settings{}, fmt.Errorf("failed to migrate settings from version %d to %d: %w", version, version+1, err)
		}
	}

	return currentData, nil
}

// applyConfigMigration applies a specific config migration
func (mm *MigrationManager) applyConfigMigration(fromVersion, toVersion int, data map[string][]Installation) (map[string][]Installation, error) {
	switch fromVersion {
	case 0:
		// Migration from legacy (no version) to version 1
		// Currently no changes needed, just add version info
		return data, nil
	default:
		// No migration needed or unknown version
		return data, nil
	}
}

// applySettingsMigration applies a specific settings migration
func (mm *MigrationManager) applySettingsMigration(fromVersion, toVersion int, data Settings) (Settings, error) {
	switch fromVersion {
	case 0:
		// Migration from legacy (no version) to version 1
		// Currently no changes needed, just add version info
		return data, nil
	default:
		// No migration needed or unknown version
		return data, nil
	}
}

// ValidateConfigVersion checks if a config version is supported
func ValidateConfigVersion(version int) error {
	if version < 0 {
		return fmt.Errorf("invalid config version: %d (must be non-negative)", version)
	}
	if version > CurrentConfigVersion {
		return fmt.Errorf("config version %d is newer than supported version %d", version, CurrentConfigVersion)
	}
	return nil
}

// ValidateSettingsVersion checks if a settings version is supported
func ValidateSettingsVersion(version int) error {
	if version < 0 {
		return fmt.Errorf("invalid settings version: %d (must be non-negative)", version)
	}
	if version > CurrentSettingsVersion {
		return fmt.Errorf("settings version %d is newer than supported version %d", version, CurrentSettingsVersion)
	}
	return nil
}

// IsLegacyConfig checks if a config file is in legacy format (no version info)
func IsLegacyConfig(data []byte) bool {
	var wrapper ConfigWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		// If it can't be parsed as versioned config, it might be legacy
		var legacyConfig Config
		return json.Unmarshal(data, &legacyConfig) == nil
	}

	// Even if it parses as a wrapper, check if it has the required version field
	// A legacy config will parse but have Version: 0 and Data: nil
	// A proper versioned config will have a valid version and data structure
	return wrapper.Version == 0 && wrapper.Data == nil
}

// IsLegacySettings checks if a settings file is in legacy format (no version info)
func IsLegacySettings(data []byte) bool {
	var wrapper SettingsWrapper
	if err := json.Unmarshal(data, &wrapper); err != nil {
		// If it can't be parsed as versioned settings, it might be legacy
		var legacySettings Settings
		return json.Unmarshal(data, &legacySettings) == nil
	}

	// Even if it parses as a wrapper, check if it has the required version field
	// A legacy settings file will parse but have Version: 0 and Data with empty fields
	// A proper versioned settings will have a valid version
	return wrapper.Version == 0
}
