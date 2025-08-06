package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	AppDirName      = "MapleLauncher"
	SettingsFile    = "settings.json"
	DefaultConfigFile = "config.json"
)

// Manager handles configuration file operations
type Manager struct {
	settings     *Settings
	config       *Config
	settingsPath string
}

// NewManager creates a new configuration manager
func NewManager() *Manager {
	return &Manager{}
}

// LoadSettings loads settings from the standard location
func (m *Manager) LoadSettings() error {
	appDataDir := os.Getenv("APPDATA")
	if appDataDir == "" {
		return fmt.Errorf("APPDATA environment variable not set")
	}

	m.settingsPath = filepath.Join(appDataDir, AppDirName, SettingsFile)
	
	// Create directory if it doesn't exist
	dir := filepath.Dir(m.settingsPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %v", err)
	}

	// Load settings or create defaults
	if _, err := os.Stat(m.settingsPath); os.IsNotExist(err) {
		m.settings = m.defaultSettings(dir)
		return m.SaveSettings()
	}

	data, err := os.ReadFile(m.settingsPath)
	if err != nil {
		return fmt.Errorf("failed to read settings file: %v", err)
	}

	m.settings = &Settings{}
	if err := json.Unmarshal(data, m.settings); err != nil {
		return fmt.Errorf("failed to parse settings file: %v", err)
	}

	return nil
}

// SaveSettings saves current settings to disk
func (m *Manager) SaveSettings() error {
	if m.settings == nil {
		return fmt.Errorf("no settings to save")
	}

	data, err := json.MarshalIndent(m.settings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal settings: %v", err)
	}

	return os.WriteFile(m.settingsPath, data, 0644)
}

// LoadConfig loads the installation configuration
func (m *Manager) LoadConfig() error {
	if m.settings == nil {
		return fmt.Errorf("settings not loaded")
	}

	configPath := m.settings.ConfigPath
	
	// Create config file if it doesn't exist
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		m.config = &Config{}
		return m.SaveConfig()
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %v", err)
	}

	m.config = &Config{}
	if err := json.Unmarshal(data, m.config); err != nil {
		return fmt.Errorf("failed to parse config file: %v", err)
	}

	return nil
}

// SaveConfig saves the current installation configuration
func (m *Manager) SaveConfig() error {
	if m.config == nil || m.settings == nil {
		return fmt.Errorf("config or settings not loaded")
	}

	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %v", err)
	}

	return os.WriteFile(m.settings.ConfigPath, data, 0644)
}

// GetSettings returns the current settings
func (m *Manager) GetSettings() *Settings {
	return m.settings
}

// GetConfig returns the current configuration
func (m *Manager) GetConfig() *Config {
	return m.config
}

// UpdateWindowState updates the window state in settings
func (m *Manager) UpdateWindowState(x, y, width, height int) error {
	if m.settings == nil {
		return fmt.Errorf("settings not loaded")
	}
	
	m.settings.Window = WindowState{
		X:      x,
		Y:      y,
		Width:  width,
		Height: height,
	}
	
	return m.SaveSettings()
}

// defaultSettings creates default settings
func (m *Manager) defaultSettings(appDir string) *Settings {
	return &Settings{
		ConfigPath:           filepath.Join(appDir, DefaultConfigFile),
		MinimizeToTrayOnClose: true,
		Window: WindowState{
			X:      100,
			Y:      100,
			Width:  800,
			Height: 600,
		},
	}
}