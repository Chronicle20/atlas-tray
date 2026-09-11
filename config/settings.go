package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// SettingsManager provides a simplified interface for managing application settings
type SettingsManager struct {
	// mu guards settings. App exposes GetSettings alongside UpdateWindowState,
	// UpdateWindowVisibility and SetMinimizeToTrayOnClose, all callable
	// concurrently from the frontend, so the shared *Settings is read and
	// written from several goroutines. Methods whose name ends in Locked expect
	// the caller to already hold it.
	mu       sync.RWMutex
	settings *Settings
}

// NewSettingsManager creates a new settings manager with default settings
func NewSettingsManager() *SettingsManager {
	return &SettingsManager{
		settings: DefaultSettings(),
	}
}

// Load loads settings from the default settings path
// (%APPDATA%/MapleLauncher/settings.json). Reading goes through the migration
// manager, so a legacy flat file is migrated to the versioned wrapper rather
// than being discarded.
func (sm *SettingsManager) Load() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	_, statErr := os.Stat(settingsPath)
	settingsFileExists := statErr == nil

	migrationManager := NewMigrationManager("", settingsPath)

	migratedSettings, err := migrationManager.MigrateSettings()
	if err != nil {
		return fmt.Errorf("settings migration failed: %w", err)
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings = migratedSettings

	// Set default config path if empty
	if sm.settings.ConfigPath == "" {
		defaultConfigPath, err := getDefaultConfigPath()
		if err != nil {
			return fmt.Errorf("failed to get default config path: %w", err)
		}
		sm.settings.ConfigPath = defaultConfigPath
	}

	// Carry CS-2/CS-3 on every load, because CurrentSettingsVersion stays at 1
	// and there is no migration step to do it once. This does not itself write:
	// an existing file with no theme key is normalized in memory and only gains
	// "theme":"light" on disk at the next settings write of any kind, which is
	// how ConfigPath already behaves.
	sm.settings.Theme = NormalizeTheme(sm.settings.Theme)

	// Persist defaults for a first run so the file exists from the outset
	if !settingsFileExists {
		return sm.saveLocked()
	}

	return nil
}

// Save saves the current settings to the default settings path in the versioned
// wrapper format
func (sm *SettingsManager) Save() error {
	// Take the write lock even though nothing here mutates settings: two
	// concurrent saves would otherwise write settings.json at the same time and
	// could interleave into a truncated file.
	sm.mu.Lock()
	defer sm.mu.Unlock()

	return sm.saveLocked()
}

// saveLocked writes settings.json. The caller must hold sm.mu.
func (sm *SettingsManager) saveLocked() error {
	settingsPath, err := getSettingsPath()
	if err != nil {
		return fmt.Errorf("failed to get settings path: %w", err)
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	migrationManager := NewMigrationManager("", settingsPath)

	if err := migrationManager.SaveVersionedSettings(*sm.settings); err != nil {
		return fmt.Errorf("failed to save versioned settings: %w", err)
	}

	return nil
}

// GetConfigPath returns the current configuration file path
func (sm *SettingsManager) GetConfigPath() string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.ConfigPath
}

// SetConfigPath updates the configuration file path and saves settings
func (sm *SettingsManager) SetConfigPath(path string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.ConfigPath = path
	return sm.saveLocked()
}

// GetWindowState returns the current window state
func (sm *SettingsManager) GetWindowState() WindowState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.Window
}

// UpdateWindowState updates the window state and saves settings
func (sm *SettingsManager) UpdateWindowState(x, y, width, height int) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.Window.X = x
	sm.settings.Window.Y = y
	sm.settings.Window.Width = width
	sm.settings.Window.Height = height
	return sm.saveLocked()
}

// UpdateWindowVisibility updates the window visibility state and saves settings
func (sm *SettingsManager) UpdateWindowVisibility(visible bool) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.Window.Visible = visible
	return sm.saveLocked()
}

// GetMinimizeToTrayOnClose returns whether the application should minimize to tray on close
func (sm *SettingsManager) GetMinimizeToTrayOnClose() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.MinimizeToTrayOnClose
}

// GetMinimizeToTray reports whether the minimise button should hide the window
// to the tray. Read from the Win32 message loop's UI thread inside the minimise
// interceptor while SetMinimizeToTray may be writing, so the RLock is
// load-bearing rather than ceremonial.
func (sm *SettingsManager) GetMinimizeToTray() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.MinimizeToTray
}

// GetDebugConsole reports whether the debug console should be opened at startup.
// There is no setter: this is turned on by editing settings.json by hand, and is
// read once during startup before the window exists.
func (sm *SettingsManager) GetDebugConsole() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.DebugConsole
}

// SetMinimizeToTrayOnClose updates the minimize to tray setting and saves
func (sm *SettingsManager) SetMinimizeToTrayOnClose(minimize bool) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.MinimizeToTrayOnClose = minimize
	return sm.saveLocked()
}

// SetMinimizeToTray updates the minimise-to-tray setting and saves.
func (sm *SettingsManager) SetMinimizeToTray(minimize bool) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.MinimizeToTray = minimize
	return sm.saveLocked()
}

// GetTheme returns the current theme preference. Load coerces the stored value,
// so this is always "light", "dark", or "system".
func (sm *SettingsManager) GetTheme() string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.Theme
}

// SetTheme validates and persists the theme preference. Validating here rather
// than only in app.go means the invariant holds for every caller, including
// tests and any future non-Wails entry point.
func (sm *SettingsManager) SetTheme(theme string) error {
	// Reject before taking the write lock so a bad value cannot leave a
	// half-applied state behind.
	if !IsValidTheme(theme) {
		return fmt.Errorf("invalid theme %q: must be light, dark, or system", theme)
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.Theme = theme
	return sm.saveLocked()
}

// GetSettings returns a copy of the current settings
func (sm *SettingsManager) GetSettings() Settings {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return *sm.settings
}

// ValidateSettings validates the current settings and returns any issues
func (sm *SettingsManager) ValidateSettings() []error {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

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
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings = DefaultSettings()

	// Set default config path
	defaultConfigPath, err := getDefaultConfigPath()
	if err != nil {
		return fmt.Errorf("failed to get default config path: %w", err)
	}
	sm.settings.ConfigPath = defaultConfigPath

	return sm.saveLocked()
}
