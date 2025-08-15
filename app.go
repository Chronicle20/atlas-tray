package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"time"

	"changeme/config"
	"changeme/launcher"
	"changeme/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App struct represents the main application
type App struct {
	ctx                 context.Context
	settingsManager     *config.SettingsManager
	configManager       *config.ConfigManager
	trayManager         *tray.TrayManager
	installationManager *launcher.InstallationManager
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

	// Initialize installation manager with the loaded configuration
	a.installationManager = launcher.NewInstallationManager(a.configManager.GetConfig())
	log.Println("Installation manager initialized")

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

	// Clean up installation manager and any running processes
	if a.installationManager != nil {
		a.installationManager.Shutdown()
	}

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

// UpdateWindowVisibility saves the current window visibility state to settings
func (a *App) UpdateWindowVisibility(visible bool) error {
	if a.settingsManager == nil {
		return nil // Gracefully handle case where settings manager isn't initialized
	}

	log.Printf("Updating window visibility: %t", visible)
	return a.settingsManager.UpdateWindowVisibility(visible)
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

// ToggleMainWindow toggles the main window visibility via tray manager
func (a *App) ToggleMainWindow() {
	if a.trayManager != nil {
		a.trayManager.ToggleMainWindow()
	}
}

// IsMainWindowVisible returns whether the main window is currently visible
func (a *App) IsMainWindowVisible() bool {
	if a.trayManager != nil {
		return a.trayManager.IsWindowVisible()
	}
	return false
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

// LaunchInstallation launches a MapleStory installation by region and installation index
func (a *App) LaunchInstallation(region string, installationIndex int) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	log.Printf("Launching installation %d from region '%s'", installationIndex, region)
	processID, err := a.installationManager.LaunchInstallation(region, installationIndex)
	if err != nil {
		log.Printf("Failed to launch installation: %v", err)
		return "", err
	}

	log.Printf("Successfully launched installation with process ID: %s", processID)
	return processID, nil
}

// GetRunningProcesses returns all currently running MapleStory processes
func (a *App) GetRunningProcesses() map[string]*launcher.Process {
	if a.installationManager == nil {
		return make(map[string]*launcher.Process)
	}

	return a.installationManager.GetRunningProcesses()
}

// GetAllProcesses returns all MapleStory processes (running, stopped, and failed)
func (a *App) GetAllProcesses() map[string]*launcher.Process {
	if a.installationManager == nil {
		return make(map[string]*launcher.Process)
	}

	return a.installationManager.GetAllProcesses()
}

// TerminateProcess attempts to gracefully terminate a running process
func (a *App) TerminateProcess(processID string) error {
	if a.installationManager == nil {
		return fmt.Errorf("installation manager not initialized")
	}

	log.Printf("Terminating process: %s", processID)
	err := a.installationManager.TerminateProcess(processID)
	if err != nil {
		log.Printf("Failed to terminate process %s: %v", processID, err)
		return err
	}

	log.Printf("Successfully terminated process: %s", processID)
	return nil
}

// ValidateInstallation checks if an installation is valid for launching
func (a *App) ValidateInstallation(region string, installationIndex int) error {
	if a.installationManager == nil {
		return fmt.Errorf("installation manager not initialized")
	}

	return a.installationManager.ValidateInstallation(region, installationIndex)
}

// CleanupCompletedProcesses removes stopped and failed processes from tracking
func (a *App) CleanupCompletedProcesses() {
	if a.installationManager != nil {
		a.installationManager.CleanupCompletedProcesses()
	}
}

// UpdateInstallationManagerConfig updates the installation manager with the current config
func (a *App) UpdateInstallationManagerConfig() {
	if a.installationManager != nil && a.configManager != nil {
		a.installationManager.UpdateConfig(a.configManager.GetConfig())
	}
}

// GetInstallationIconPath returns the icon path for a specific installation
func (a *App) GetInstallationIconPath(region string, installationIndex int) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	return a.installationManager.GetInstallationIconPath(region, installationIndex)
}

// RefreshInstallationIcons clears the icon cache and forces re-extraction
func (a *App) RefreshInstallationIcons() error {
	if a.installationManager == nil {
		return fmt.Errorf("installation manager not initialized")
	}

	log.Println("Refreshing installation icons cache")
	return a.installationManager.RefreshInstallationIcons()
}

// UploadCustomIcon saves a custom icon from base64 encoded data
// Returns the path where the icon was saved
func (a *App) UploadCustomIcon(base64Data string, filename string) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	// Decode base64 data
	iconData, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64 icon data: %v", err)
	}

	iconExtractor := a.installationManager.GetIconExtractor()

	// Validate the icon data
	if err := iconExtractor.ValidateCustomIcon(iconData); err != nil {
		return "", fmt.Errorf("invalid icon data: %v", err)
	}

	// Generate unique filename if not provided
	if filename == "" {
		filename = fmt.Sprintf("custom_icon_%d", time.Now().Unix())
	}

	// Save the custom icon
	iconPath, err := iconExtractor.SaveCustomIcon(iconData, filename)
	if err != nil {
		return "", fmt.Errorf("failed to save custom icon: %v", err)
	}

	log.Printf("Custom icon saved to: %s", iconPath)
	return iconPath, nil
}

// DeleteCustomIcon removes a custom icon from storage
func (a *App) DeleteCustomIcon(iconPath string) error {
	if a.installationManager == nil {
		return fmt.Errorf("installation manager not initialized")
	}

	iconExtractor := a.installationManager.GetIconExtractor()

	if err := iconExtractor.DeleteCustomIcon(iconPath); err != nil {
		return fmt.Errorf("failed to delete custom icon: %v", err)
	}

	log.Printf("Custom icon deleted: %s", iconPath)
	return nil
}

// ValidateCustomIcon checks if the provided base64 icon data is valid
func (a *App) ValidateCustomIcon(base64Data string) error {
	if a.installationManager == nil {
		return fmt.Errorf("installation manager not initialized")
	}

	// Decode base64 data
	iconData, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return fmt.Errorf("failed to decode base64 icon data: %v", err)
	}

	iconExtractor := a.installationManager.GetIconExtractor()
	return iconExtractor.ValidateCustomIcon(iconData)
}

// GetCustomIconsDirectory returns the directory where custom icons are stored
func (a *App) GetCustomIconsDirectory() (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	iconExtractor := a.installationManager.GetIconExtractor()
	return iconExtractor.GetCustomIconsDir(), nil
}

// GetProcessError returns detailed error information for a failed process
func (a *App) GetProcessError(processID string) *launcher.LaunchError {
	if a.installationManager == nil {
		return nil
	}

	return a.installationManager.GetProcessError(processID)
}

// GetFailedProcesses returns all processes that have failed
func (a *App) GetFailedProcesses() map[string]*launcher.Process {
	if a.installationManager == nil {
		return make(map[string]*launcher.Process)
	}

	return a.installationManager.GetFailedProcesses()
}

// RetryFailedProcess attempts to retry launching a failed installation
func (a *App) RetryFailedProcess(processID string) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	// Get the failed process details
	failedProcesses := a.installationManager.GetFailedProcesses()
	process, exists := failedProcesses[processID]
	if !exists {
		return "", fmt.Errorf("failed process %s not found", processID)
	}

	// Check if the error is retryable
	if process.Error != nil && !process.Error.Retryable {
		return "", fmt.Errorf("process error is not retryable: %s", process.Error.Message)
	}

	// Find the installation index for retry
	region := process.Region
	installations := a.installationManager.GetInstallations(region)
	installationIndex := -1
	for i, inst := range installations {
		if inst.Name == process.Installation.Name && inst.Path == process.Installation.Path {
			installationIndex = i
			break
		}
	}

	if installationIndex == -1 {
		return "", fmt.Errorf("installation not found for retry")
	}

	// Clean up the old failed process
	a.installationManager.CleanupCompletedProcesses()

	// Retry the launch
	log.Printf("Retrying failed process: %s (region: %s, installation: %s)", processID, region, process.Installation.Name)
	return a.LaunchInstallation(region, installationIndex)
}

// ReorderInstallationsInRegion reorders installations within a specific region
func (a *App) ReorderInstallationsInRegion(region string, fromIndex int, toIndex int) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Reordering installations in region '%s': moving from index %d to %d", region, fromIndex, toIndex)

	// Use UpdateConfigSafely to perform atomic reordering with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		installations, exists := cfg[region]
		if !exists {
			return fmt.Errorf("region '%s' not found", region)
		}

		// Validate indices
		if fromIndex < 0 || fromIndex >= len(installations) {
			return fmt.Errorf("fromIndex %d is out of bounds (region '%s' has %d installations)", fromIndex, region, len(installations))
		}

		if toIndex < 0 || toIndex >= len(installations) {
			return fmt.Errorf("toIndex %d is out of bounds (region '%s' has %d installations)", toIndex, region, len(installations))
		}

		// If indices are the same, no reordering needed
		if fromIndex == toIndex {
			return nil
		}

		// Use the existing MoveInstallation method from Config model
		cfg.MoveInstallation(region, fromIndex, toIndex)

		log.Printf("Successfully reordered installations in region '%s' from index %d to %d", region, fromIndex, toIndex)
		return nil
	})

	if err != nil {
		log.Printf("Failed to reorder installations: %v", err)
		return err
	}

	// Update the installation manager with the new configuration
	a.UpdateInstallationManagerConfig()

	return nil
}

// RenameRegion renames an existing region
func (a *App) RenameRegion(oldName string, newName string) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Renaming region '%s' to '%s'", oldName, newName)

	// Use UpdateConfigSafely to perform atomic renaming with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		_, exists := cfg[oldName]
		if !exists {
			return fmt.Errorf("region '%s' not found", oldName)
		}

		// Validate new name
		if newName == "" {
			return fmt.Errorf("new region name cannot be empty")
		}

		// Check if new name already exists (unless it's the same as the old name)
		if oldName != newName {
			if _, exists := cfg[newName]; exists {
				return fmt.Errorf("region '%s' already exists", newName)
			}
		}

		// If names are the same, no renaming needed
		if oldName == newName {
			return nil
		}

		// Use the existing RenameRegion method from Config model
		cfg.RenameRegion(oldName, newName)

		log.Printf("Successfully renamed region '%s' to '%s'", oldName, newName)
		return nil
	})

	if err != nil {
		log.Printf("Failed to rename region: %v", err)
		return err
	}

	// Update the installation manager with the new configuration
	a.UpdateInstallationManagerConfig()

	return nil
}

// AddInstallation adds a new installation to the specified region
func (a *App) AddInstallation(region string, installation config.Installation) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Adding installation '%s' to region '%s'", installation.Name, region)

	// Use UpdateConfigSafely to perform atomic addition with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		// Validate installation data
		if installation.Name == "" {
			return fmt.Errorf("installation name cannot be empty")
		}

		if installation.Path == "" {
			return fmt.Errorf("installation path cannot be empty")
		}

		// Check if installation name already exists in the region
		if installations, exists := cfg[region]; exists {
			for _, existing := range installations {
				if existing.Name == installation.Name {
					return fmt.Errorf("installation '%s' already exists in region '%s'", installation.Name, region)
				}
			}
		}

		// Use the existing AddInstallation method from Config model
		cfg.AddInstallation(region, installation)

		log.Printf("Successfully added installation '%s' to region '%s'", installation.Name, region)
		return nil
	})

	if err != nil {
		log.Printf("Failed to add installation: %v", err)
		return err
	}

	// Update the installation manager with the new configuration
	a.UpdateInstallationManagerConfig()

	return nil
}

// UpdateInstallation updates an existing installation in the specified region
func (a *App) UpdateInstallation(region string, installationIndex int, installation config.Installation) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Updating installation at index %d in region '%s'", installationIndex, region)

	// Use UpdateConfigSafely to perform atomic update with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		installations, exists := cfg[region]
		if !exists {
			return fmt.Errorf("region '%s' not found", region)
		}

		// Validate installation index
		if installationIndex < 0 || installationIndex >= len(installations) {
			return fmt.Errorf("installation index %d is out of bounds (region '%s' has %d installations)", installationIndex, region, len(installations))
		}

		// Validate installation data
		if installation.Name == "" {
			return fmt.Errorf("installation name cannot be empty")
		}

		if installation.Path == "" {
			return fmt.Errorf("installation path cannot be empty")
		}

		// Check if installation name already exists in the region (excluding current index)
		for i, existing := range installations {
			if i != installationIndex && existing.Name == installation.Name {
				return fmt.Errorf("installation '%s' already exists in region '%s'", installation.Name, region)
			}
		}

		// Use the existing UpdateInstallation method from Config model
		cfg.UpdateInstallation(region, installationIndex, installation)

		log.Printf("Successfully updated installation at index %d in region '%s'", installationIndex, region)
		return nil
	})

	if err != nil {
		log.Printf("Failed to update installation: %v", err)
		return err
	}

	// Update the installation manager with the new configuration
	a.UpdateInstallationManagerConfig()

	return nil
}

// DeleteInstallation removes an installation from the specified region
func (a *App) DeleteInstallation(region string, installationIndex int) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Deleting installation at index %d from region '%s'", installationIndex, region)

	// Use UpdateConfigSafely to perform atomic deletion with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		installations, exists := cfg[region]
		if !exists {
			return fmt.Errorf("region '%s' not found", region)
		}

		// Validate installation index
		if installationIndex < 0 || installationIndex >= len(installations) {
			return fmt.Errorf("installation index %d is out of bounds (region '%s' has %d installations)", installationIndex, region, len(installations))
		}

		installationName := installations[installationIndex].Name

		// Use the existing RemoveInstallation method from Config model
		cfg.RemoveInstallation(region, installationIndex)

		log.Printf("Successfully deleted installation '%s' from region '%s'", installationName, region)
		return nil
	})

	if err != nil {
		log.Printf("Failed to delete installation: %v", err)
		return err
	}

	// Update the installation manager with the new configuration
	a.UpdateInstallationManagerConfig()

	return nil
}

// OpenFilePickerDialog opens a file picker dialog for selecting executable files
func (a *App) OpenFilePickerDialog() (string, error) {
	log.Println("Opening file picker dialog for executable selection")

	// Create file dialog with appropriate filters for executable files
	dialog := application.OpenFileDialog()
	dialog.SetTitle("Select MapleStory Executable")
	
	// Add filters for executable files
	dialog.AddFilter("Executable Files (*.exe)", "*.exe")
	dialog.AddFilter("All Files (*.*)", "*.*")

	// Prompt for single file selection
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		log.Printf("File picker dialog error: %v", err)
		return "", fmt.Errorf("failed to open file picker: %v", err)
	}

	if path == "" {
		log.Println("File picker dialog was cancelled by user")
		return "", nil // User cancelled, return empty string
	}

	log.Printf("File selected via file picker: %s", path)
	return path, nil
}
