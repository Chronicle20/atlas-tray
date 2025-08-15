package main

import (
	"context"
	"log"

	"changeme/config"
	"changeme/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App struct represents the main application
type App struct {
	ctx             context.Context
	settingsManager *config.SettingsManager
	configManager   *config.ConfigManager
	trayManager     *tray.TrayManager
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		settingsManager: config.NewSettingsManager(),
		configManager:   config.NewConfigManager(),
	}
}

// OnStartup is called when the app starts, before the first window is shown
// This is ideal for initializing your application state
func (a *App) OnStartup(ctx context.Context, options application.ServiceOptions) error {
	a.ctx = ctx
	log.Println("MapleStory Launcher starting up...")

	// Load settings from %APPDATA%/MapleLauncher/settings.json
	if err := a.settingsManager.Load(); err != nil {
		log.Printf("Warning: Failed to load settings, using defaults: %v", err)
		// Continue with default settings rather than failing startup
	} else {
		log.Println("Settings loaded successfully from settings.json")
	}

	// Validate loaded settings
	if errors := a.settingsManager.ValidateSettings(); len(errors) > 0 {
		log.Println("Settings validation warnings:")
		for _, err := range errors {
			log.Printf("  - %v", err)
		}
		// Reset to defaults if settings are severely invalid
		if len(errors) > 2 { // Arbitrary threshold for "severely invalid"
			log.Println("Resetting to default settings due to validation issues")
			if err := a.settingsManager.Reset(); err != nil {
				log.Printf("Failed to reset settings: %v", err)
			}
		}
	}

	// Load configuration using the settings manager
	if err := a.configManager.LoadSettings(); err != nil {
		log.Printf("Warning: Failed to load configuration settings: %v", err)
		// Continue without failing startup
	}

	if err := a.configManager.LoadConfig(); err != nil {
		log.Printf("Warning: Failed to load installation configuration: %v", err)
		// Continue with empty configuration
	} else {
		log.Println("Configuration loaded successfully")
	}

	// Note: System tray initialization is handled in main.go after app creation

	return nil
}

// OnShutdown is called when the app is shutting down
// Any cleanup code should go here
func (a *App) OnShutdown(ctx context.Context) error {
	log.Println("MapleStory Launcher shutting down...")

	// Save current settings before shutdown
	if a.settingsManager != nil {
		if err := a.settingsManager.Save(); err != nil {
			log.Printf("Warning: Failed to save settings on shutdown: %v", err)
		} else {
			log.Println("Settings saved successfully on shutdown")
		}
	}

	// Save current configuration before shutdown
	if a.configManager != nil {
		if err := a.configManager.SaveConfig(); err != nil {
			log.Printf("Warning: Failed to save configuration on shutdown: %v", err)
		} else {
			log.Println("Configuration saved successfully on shutdown")
		}
	}

	// Clean up system tray
	if a.trayManager != nil {
		a.trayManager.Cleanup()
	}

	// TODO: Cleanup any running processes if needed

	return nil
}

// GetSettings returns the current application settings
func (a *App) GetSettings() *config.Settings {
	if a.settingsManager == nil {
		return config.DefaultSettings()
	}
	settings := a.settingsManager.GetSettings()
	return &settings
}

// GetConfig returns the current installations configuration
func (a *App) GetConfig() config.Config {
	if a.configManager == nil {
		return make(config.Config)
	}
	return a.configManager.GetConfig()
}

// UpdateWindowState saves the current window state to settings
func (a *App) UpdateWindowState(x, y, width, height int) error {
	if a.settingsManager == nil {
		return nil // Gracefully handle case where settings manager isn't initialized
	}

	log.Printf("Updating window state: x=%d, y=%d, width=%d, height=%d", x, y, width, height)
	return a.settingsManager.UpdateWindowState(x, y, width, height)
}

// SetMinimizeToTrayOnClose updates the minimize to tray setting
func (a *App) SetMinimizeToTrayOnClose(minimize bool) error {
	if a.settingsManager == nil {
		return nil
	}

	log.Printf("Setting minimize to tray on close: %t", minimize)
	return a.settingsManager.SetMinimizeToTrayOnClose(minimize)
}

// SetConfigPath updates the configuration file path
func (a *App) SetConfigPath(path string) error {
	if a.settingsManager == nil || a.configManager == nil {
		return nil
	}

	log.Printf("Setting config path: %s", path)

	// Update both managers
	if err := a.settingsManager.SetConfigPath(path); err != nil {
		return err
	}

	return a.configManager.SetConfigPath(path)
}

// SetTrayManager sets the tray manager for the application
func (a *App) SetTrayManager(trayManager *tray.TrayManager) {
	a.trayManager = trayManager
}

// ShowMainWindow shows the main window via tray manager
func (a *App) ShowMainWindow() {
	if a.trayManager != nil {
		a.trayManager.ShowMainWindow()
	}
}

// HideMainWindow hides the main window via tray manager
func (a *App) HideMainWindow() {
	if a.trayManager != nil {
		a.trayManager.HideMainWindow()
	}
}

// HandleWindowClose handles window close event based on minimize to tray setting
// Returns true if the window should be allowed to close, false if it should minimize to tray
func (a *App) HandleWindowClose() bool {
	if a.settingsManager == nil {
		// If no settings manager, allow normal close
		log.Println("No settings manager available, allowing window to close normally")
		return true
	}

	minimizeToTray := a.settingsManager.GetMinimizeToTrayOnClose()
	log.Printf("Window close requested, minimize to tray setting: %t", minimizeToTray)

	if minimizeToTray {
		// Hide the window instead of closing
		a.HideMainWindow()
		log.Println("Window minimized to tray instead of closing")
		return false // Prevent actual window close
	}

	log.Println("Window will close normally")
	return true // Allow normal window close
}
