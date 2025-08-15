package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// SettingsManager provides a simplified interface for managing application settings
type SettingsManager struct {
	settings *Settings
}

// NewSettingsManager creates a new settings manager with default settings
func NewSettingsManager() *SettingsManager {
	return &SettingsManager{
		settings: DefaultSettings(),
	}
}

// Load loads settings from the default settings path (%APPDATA%/MapleLauncher/settings.json)
func (sm *SettingsManager) Load() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	// If settings file doesn't exist, initialize with defaults
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		// Set default config path
		defaultConfigPath, err := getDefaultConfigPath()
		if err != nil {
			return fmt.Errorf("failed to get default config path: %w", err)
		}
		sm.settings.ConfigPath = defaultConfigPath

		// Save default settings
		return sm.Save()
	}

	// Load existing settings
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return fmt.Errorf("failed to read settings file: %w", err)
	}

	if err := json.Unmarshal(data, sm.settings); err != nil {
		return fmt.Errorf("failed to unmarshal settings: %w", err)
	}

	return nil
}

// Save saves the current settings to the default settings path
func (sm *SettingsManager) Save() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	data, err := json.MarshalIndent(sm.settings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write settings file: %w", err)
	}

	return nil
}

// GetConfigPath returns the current configuration file path
func (sm *SettingsManager) GetConfigPath() string {
	return sm.settings.ConfigPath
}

// SetConfigPath updates the configuration file path and saves settings
func (sm *SettingsManager) SetConfigPath(path string) error {
	sm.settings.ConfigPath = path
	return sm.Save()
}

// GetWindowState returns the current window state
func (sm *SettingsManager) GetWindowState() WindowState {
	return sm.settings.Window
}

// UpdateWindowState updates the window state and saves settings
func (sm *SettingsManager) UpdateWindowState(x, y, width, height int) error {
	sm.settings.Window.X = x
	sm.settings.Window.Y = y
	sm.settings.Window.Width = width
	sm.settings.Window.Height = height
	return sm.Save()
}

// UpdateWindowVisibility updates the window visibility state and saves settings
func (sm *SettingsManager) UpdateWindowVisibility(visible bool) error {
	sm.settings.Window.Visible = visible
	return sm.Save()
}

// GetMinimizeToTrayOnClose returns whether the application should minimize to tray on close
func (sm *SettingsManager) GetMinimizeToTrayOnClose() bool {
	return sm.settings.MinimizeToTrayOnClose
}

// SetMinimizeToTrayOnClose updates the minimize to tray setting and saves
func (sm *SettingsManager) SetMinimizeToTrayOnClose(minimize bool) error {
	sm.settings.MinimizeToTrayOnClose = minimize
	return sm.Save()
}

// GetSettings returns a copy of the current settings
func (sm *SettingsManager) GetSettings() Settings {
	return *sm.settings
}

// ValidateSettings validates the current settings and returns any issues
func (sm *SettingsManager) ValidateSettings() []error {
	var errors []error

	// Validate config path
	if sm.settings.ConfigPath == "" {
		errors = append(errors, fmt.Errorf("config path is empty"))
	} else if !filepath.IsAbs(sm.settings.ConfigPath) {
		errors = append(errors, fmt.Errorf("config path must be absolute: %s", sm.settings.ConfigPath))
	}

	// Validate window dimensions
	if sm.settings.Window.Width <= 0 {
		errors = append(errors, fmt.Errorf("window width must be positive: %d", sm.settings.Window.Width))
	}
	if sm.settings.Window.Height <= 0 {
		errors = append(errors, fmt.Errorf("window height must be positive: %d", sm.settings.Window.Height))
	}

	// Validate minimum reasonable window size
	if sm.settings.Window.Width < 400 {
		errors = append(errors, fmt.Errorf("window width too small (minimum 400): %d", sm.settings.Window.Width))
	}
	if sm.settings.Window.Height < 300 {
		errors = append(errors, fmt.Errorf("window height too small (minimum 300): %d", sm.settings.Window.Height))
	}

	return errors
}

// Reset resets settings to defaults and saves them
func (sm *SettingsManager) Reset() error {
	sm.settings = DefaultSettings()

	// Set default config path
	defaultConfigPath, err := getDefaultConfigPath()
	if err != nil {
		return fmt.Errorf("failed to get default config path: %w", err)
	}
	sm.settings.ConfigPath = defaultConfigPath

	return sm.Save()
}
