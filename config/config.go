package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// LoadConfig loads the config.json file containing MapleStory installations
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

	// Load existing config
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, &cm.config); err != nil {
		return fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return nil
}

// SaveConfig saves the current configuration to config.json
func (cm *ConfigManager) SaveConfig() error {
	if cm.configPath == "" {
		return fmt.Errorf("config path not set")
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(cm.configPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	data, err := json.MarshalIndent(cm.config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(cm.configPath, data, 0644); err != nil {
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