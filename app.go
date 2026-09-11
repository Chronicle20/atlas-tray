package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
	"github.com/Chronicle20/atlas-tray/launcher"
	"github.com/Chronicle20/atlas-tray/tray"
	"github.com/Chronicle20/atlas-tray/validation"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App struct represents the main application
type App struct {
	ctx                 context.Context
	settingsManager     *config.SettingsManager
	configManager       *config.ConfigManager
	trayManager         *tray.TrayManager
	installationManager *launcher.InstallationManager

	// quitFunc shuts the application down. Injected from main.go rather than
	// captured, so the pre-Run window and the tests have a safe nil to check.
	quitFunc func()
}

// Compile-time proof that App is actually registered for the lifecycle
// callbacks it depends on. Wails discovers these by type assertion, so a
// misnamed method is not an error - it is silence, and the app runs with an
// uninitialised ConfigManager. Asserting here turns the next rename or
// signature change in a Wails alpha into a build failure. Calling the methods
// directly from a test does not check this: the old first-run test did exactly
// that and passed while production never invoked them.
var (
	_ application.ServiceStartup  = (*App)(nil)
	_ application.ServiceShutdown = (*App)(nil)
)

// NewApp creates a new App application struct
func NewApp() *App {
	// One settings manager owns settings.json; the config manager shares it so
	// the two cannot overwrite each other's view of the settings
	settingsManager := config.NewSettingsManager()

	return &App{
		settingsManager: settingsManager,
		configManager:   config.NewConfigManagerWithSettings(settingsManager),
	}
}

// ServiceStartup is called when the app starts, before the first window is
// shown. This is ideal for initializing your application state.
//
// The name matters: Wails discovers this by type-asserting the service against
// the application.ServiceStartup interface (application.go:644, services.go:98).
// It was previously called OnStartup, which satisfies nothing, so it never ran -
// the ConfigManager was never told its path and config.json was never loaded or
// created. Every write then failed with "config path not set".
func (a *App) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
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
		// Continue with empty configuration. The failure is retained on the
		// config manager so the frontend can surface it via GetConfigLoadError;
		// nothing will be written back over the unreadable file.
	} else {
		log.Println("Configuration loaded successfully")
	}

	// Initialize installation manager with the loaded configuration
	a.installationManager = launcher.NewInstallationManager(a.configManager.GetConfig())
	log.Println("Installation manager initialized")

	// Note: System tray initialization is handled in main.go after app creation

	return nil
}

// ServiceShutdown is called when the app is shutting down. Any cleanup code
// should go here.
//
// As with ServiceStartup, the name is the registration: Wails asserts against
// application.ServiceShutdown (application.go:665, services.go:118), whose
// method takes no arguments. The former OnShutdown(ctx) matched nothing and
// never ran, so settings were never saved on exit.
func (a *App) ServiceShutdown() error {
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

// GetConfigLoadError returns a user-facing message describing why the
// installation configuration could not be loaded, or an empty string if it
// loaded successfully. The app keeps running with an empty configuration when a
// load fails, so without this the user would see an empty launcher and no
// explanation - a tray app has no console for the log line to reach.
func (a *App) GetConfigLoadError() string {
	if a.configManager == nil {
		return ""
	}

	err := a.configManager.LoadError()
	if err == nil {
		return ""
	}

	return fmt.Sprintf("Your installation configuration could not be loaded and will not be modified: %v", err)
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

// SetTheme persists the user's theme preference. Accepts "light", "dark", or
// "system"; any other value is rejected by the settings manager.
//
// Returns nil when settingsManager is nil, matching UpdateWindowState,
// SetMinimizeToTrayOnClose and SetConfigPath. NewApp always constructs one, so
// that branch is unreachable outside a test.
func (a *App) SetTheme(theme string) error {
	if a.settingsManager == nil {
		return nil
	}

	log.Printf("Setting theme: %s", theme)
	return a.settingsManager.SetTheme(theme)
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

// setQuitFunc registers the application shutdown function. main.go must call
// this before trayManager.Initialize(), which builds the menu.
//
// Unexported deliberately: a func() parameter is not representable in the
// Wails v3 alpha.24 binding generator, which warns and renders it as `any`,
// producing a callable-but-broken method on the JS surface. app.go and
// main.go are both package main, so an unexported method still reaches its
// one caller.
func (a *App) setQuitFunc(quit func()) {
	a.quitFunc = quit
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

// handleWindowMinimise reports whether a minimise request was turned into a
// hide-to-tray. true means the caller must swallow the minimise; false means
// let Windows minimise normally.
//
// Note the return value means the opposite of HandleWindowClose's, which
// reports "allow the close". This one reports "I handled it". They are not
// interchangeable.
//
// It cannot fail, so it returns a plain bool - the Win32 interceptor that calls
// it has no error path to swallow.
//
// Unexported for the same reason as setQuitFunc: its only caller is
// minimizeGate in package main, and nothing in the frontend calls it. Exporting
// it would add a method to the generated JS surface that no caller uses, and
// oblige every future signature change to go through `wails3 generate
// bindings`.
func (a *App) handleWindowMinimise() bool {
	if a.settingsManager == nil {
		log.Println("No settings manager available, allowing normal minimise")
		return false
	}

	if a.trayManager == nil {
		log.Println("No tray manager available, allowing normal minimise")
		return false
	}

	if !a.settingsManager.GetMinimizeToTray() {
		log.Println("Minimise to tray disabled, allowing normal minimise")
		return false
	}

	a.HideMainWindow()
	log.Println("Window hidden to tray instead of minimising")
	return true
}

// LaunchInstallation launches a MapleStory installation by region and installation index.
//
// The LaunchResult, not the error, is how the frontend distinguishes a normal
// launch from an elevated one from a cancelled one — string-matching an error
// message for that would break the moment Windows localizes it.
func (a *App) LaunchInstallation(region string, installationIndex int) (launcher.LaunchResult, error) {
	if a.installationManager == nil {
		return launcher.LaunchResult{}, fmt.Errorf("installation manager not initialized")
	}

	log.Printf("Launching installation %d from region '%s'", installationIndex, region)
	result, err := a.installationManager.LaunchInstallation(region, installationIndex)
	if err != nil {
		log.Printf("Failed to launch installation: %v", err)
		return launcher.LaunchResult{}, err
	}

	if result.Cancelled {
		log.Printf("Launch of installation %d from region '%s' was cancelled at the UAC prompt", installationIndex, region)
		return result, nil
	}

	log.Printf("Successfully launched installation with process ID: %s (elevated: %v)", result.ProcessID, result.Elevated)
	return result, nil
}

// GetRunningProcesses returns all currently running MapleStory processes
func (a *App) GetRunningProcesses() map[string]launcher.ProcessInfo {
	if a.installationManager == nil {
		return make(map[string]launcher.ProcessInfo)
	}

	return processesToInfo(a.installationManager.GetRunningProcesses())
}

// GetAllProcesses returns all MapleStory processes (running, stopped, and failed)
func (a *App) GetAllProcesses() map[string]launcher.ProcessInfo {
	if a.installationManager == nil {
		return make(map[string]launcher.ProcessInfo)
	}

	return processesToInfo(a.installationManager.GetAllProcesses())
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

// IsElevated reports whether atlas-tray is running with administrator rights.
// Always false on non-Windows builds.
func (a *App) IsElevated() bool {
	return launcher.IsProcessElevated()
}

// RestartAsAdministrator relaunches atlas-tray elevated and shuts this instance
// down.
//
// The ordering is the requirement: the elevated instance is confirmed started
// before quitFunc runs, so a declined prompt leaves the user with a running
// launcher rather than none at all. A declined prompt returns nil (FR-29) —
// cancellation is not an error condition, and callers must not read nil as
// "the restart happened": on success this process is already exiting.
func (a *App) RestartAsAdministrator() error {
	if launcher.IsProcessElevated() {
		log.Println("RestartAsAdministrator called while already elevated; nothing to do")
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot determine own executable path: %w", err)
	}

	if err := launcher.RunasSelf(exePath); err != nil {
		if launcher.IsElevationCancelled(err) {
			log.Println("Elevated restart declined at the UAC prompt; continuing unelevated")
			return nil
		}
		return fmt.Errorf("failed to restart as administrator: %w", err)
	}

	if a.quitFunc == nil {
		return fmt.Errorf("elevated instance started but this instance cannot shut down: no quit function registered")
	}

	// The existing shutdown sequence persists window state and settings, and
	// deliberately leaves launched games running.
	log.Println("Elevated instance started; shutting this one down")
	a.quitFunc()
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

// GetInstallationIconDataURL returns the installation's 32x32 icon as an
// RFC 2397 data URL for use as an <img src> in the frontend.
func (a *App) GetInstallationIconDataURL(region string, installationIndex int) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	return a.installationManager.GetInstallationIconDataURL(region, installationIndex)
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
		return "", fmt.Errorf("failed to decode base64 icon data: %w", err)
	}

	iconExtractor := a.installationManager.GetIconExtractor()

	// Validate the icon data
	if err := iconExtractor.ValidateCustomIcon(iconData); err != nil {
		return "", fmt.Errorf("invalid icon data: %w", err)
	}

	// Generate unique filename if not provided
	if filename == "" {
		filename = fmt.Sprintf("custom_icon_%d", time.Now().Unix())
	}

	// Save the custom icon
	iconPath, err := iconExtractor.SaveCustomIcon(iconData, filename)
	if err != nil {
		return "", fmt.Errorf("failed to save custom icon: %w", err)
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
		return fmt.Errorf("failed to delete custom icon: %w", err)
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
		return fmt.Errorf("failed to decode base64 icon data: %w", err)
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
func (a *App) GetFailedProcesses() map[string]launcher.ProcessInfo {
	if a.installationManager == nil {
		return make(map[string]launcher.ProcessInfo)
	}

	return processesToInfo(a.installationManager.GetFailedProcesses())
}

// processesToInfo maps a set of internal launcher.Process records to their
// marshallable launcher.ProcessInfo view. launcher.Process embeds *exec.Cmd
// and cannot cross the Wails binding boundary as-is.
func processesToInfo(processes map[string]*launcher.Process) map[string]launcher.ProcessInfo {
	result := make(map[string]launcher.ProcessInfo, len(processes))
	for id, process := range processes {
		result[id] = process.ToInfo()
	}
	return result
}

// RetryFailedProcess attempts to retry launching a failed installation
func (a *App) RetryFailedProcess(processID string) (launcher.LaunchResult, error) {
	if a.installationManager == nil {
		return launcher.LaunchResult{}, fmt.Errorf("installation manager not initialized")
	}

	// Get the failed process details
	failedProcesses := a.installationManager.GetFailedProcesses()
	process, exists := failedProcesses[processID]
	if !exists {
		return launcher.LaunchResult{}, fmt.Errorf("failed process %s not found", processID)
	}

	// Check if the error is retryable
	if process.Error != nil && !process.Error.Retryable {
		return launcher.LaunchResult{}, fmt.Errorf("process error is not retryable: %s", process.Error.Message)
	}

	// Find the installation index for retry
	region := process.Region
	installationIndex, found := a.installationManager.FindInstallationIndex(region, process.Installation.Name, process.Installation.Path)
	if !found {
		return launcher.LaunchResult{}, fmt.Errorf("installation not found for retry")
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
		if err := cfg.ValidateReorderIndices(region, fromIndex, toIndex); err != nil {
			return err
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

// ValidateSettings validates application settings with comprehensive error handling
func (a *App) ValidateSettings(settings config.Settings) *validation.ValidationResult {
	validator := validation.NewSettingsValidator()
	return validator.ValidateSettings(settings)
}

// RenameRegion renames an existing region with comprehensive validation
func (a *App) RenameRegion(oldName string, newName string) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Renaming region '%s' to '%s'", oldName, newName)

	// Sanitize inputs
	sanitizer := validation.NewInputSanitizer()
	sanitizedOldName := sanitizer.SanitizeRegionName(oldName)
	sanitizedNewName := sanitizer.SanitizeRegionName(newName)

	// Validate new region name
	validator := validation.NewInstallationValidator()
	result := validation.NewValidationResult()
	validator.ValidateRegionName(sanitizedNewName, result)

	if result.HasErrors() {
		firstError := result.GetFirstError()
		if firstError != nil {
			log.Printf("Region name validation failed: %s", firstError.Message)
			return fmt.Errorf("validation failed: %s", firstError.Message)
		}
		return fmt.Errorf("validation failed: unknown error")
	}

	// Use UpdateConfigSafely to perform atomic renaming with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		if err := cfg.ValidateRenameRegion(sanitizedOldName, sanitizedNewName); err != nil {
			return err
		}

		// If names are the same, no renaming needed
		if cfg.IsSameRegionName(sanitizedOldName, sanitizedNewName) {
			return nil
		}

		// Use the existing RenameRegion method from Config model
		cfg.RenameRegion(sanitizedOldName, sanitizedNewName)

		log.Printf("Successfully renamed region '%s' to '%s'", sanitizedOldName, sanitizedNewName)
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

// ValidateInstallationInput validates installation input with comprehensive error handling
func (a *App) ValidateInstallationInput(region string, installation config.Installation) *validation.ValidationResult {
	validator := validation.NewInstallationValidator()
	sanitizer := validation.NewInputSanitizer()

	// Sanitize inputs before validation
	sanitizedInstallation := config.Installation{
		Name: sanitizer.SanitizeInstallationName(installation.Name),
		Path: sanitizer.SanitizePath(installation.Path),
		Icon: sanitizer.SanitizePath(installation.Icon),
		Args: sanitizer.SanitizeArguments(installation.Args),
	}

	sanitizedRegion := sanitizer.SanitizeRegionName(region)

	// Perform comprehensive validation
	return validator.ValidateInstallation(sanitizedInstallation, sanitizedRegion)
}

// AddInstallation adds a new installation to the specified region with comprehensive validation
func (a *App) AddInstallation(region string, installation config.Installation) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Adding installation '%s' to region '%s'", installation.Name, region)

	// Perform comprehensive input validation
	validationResult := a.ValidateInstallationInput(region, installation)
	if validationResult.HasErrors() {
		firstError := validationResult.GetFirstError()
		if firstError != nil {
			log.Printf("Installation validation failed: %s", firstError.Message)
			return fmt.Errorf("validation failed: %s", firstError.Message)
		}
		return fmt.Errorf("validation failed: unknown error")
	}

	// Sanitize inputs
	sanitizer := validation.NewInputSanitizer()
	sanitizedInstallation := config.Installation{
		Name: sanitizer.SanitizeInstallationName(installation.Name),
		Path: sanitizer.SanitizePath(installation.Path),
		Icon: sanitizer.SanitizePath(installation.Icon),
		Args: sanitizer.SanitizeArguments(installation.Args),
	}
	sanitizedRegion := sanitizer.SanitizeRegionName(region)

	// Use UpdateConfigSafely to perform atomic addition with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		// Check if installation name already exists in the region (case-insensitive)
		if err := cfg.ValidateInstallationNameUnique(sanitizedRegion, sanitizedInstallation.Name, -1); err != nil {
			return err
		}

		// Use the existing AddInstallation method from Config model
		cfg.AddInstallation(sanitizedRegion, sanitizedInstallation)

		log.Printf("Successfully added installation '%s' to region '%s'", sanitizedInstallation.Name, sanitizedRegion)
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

// UpdateInstallation updates an existing installation in the specified region with comprehensive validation
func (a *App) UpdateInstallation(region string, installationIndex int, installation config.Installation) error {
	if a.configManager == nil {
		return fmt.Errorf("config manager not initialized")
	}

	log.Printf("Updating installation at index %d in region '%s'", installationIndex, region)

	// Perform comprehensive input validation
	validationResult := a.ValidateInstallationInput(region, installation)
	if validationResult.HasErrors() {
		firstError := validationResult.GetFirstError()
		if firstError != nil {
			log.Printf("Installation validation failed: %s", firstError.Message)
			return fmt.Errorf("validation failed: %s", firstError.Message)
		}
		return fmt.Errorf("validation failed: unknown error")
	}

	// Sanitize inputs
	sanitizer := validation.NewInputSanitizer()
	sanitizedInstallation := config.Installation{
		Name: sanitizer.SanitizeInstallationName(installation.Name),
		Path: sanitizer.SanitizePath(installation.Path),
		Icon: sanitizer.SanitizePath(installation.Icon),
		Args: sanitizer.SanitizeArguments(installation.Args),
	}
	sanitizedRegion := sanitizer.SanitizeRegionName(region)

	// Use UpdateConfigSafely to perform atomic update with rollback capability
	err := a.configManager.UpdateConfigSafely(func(cfg config.Config) error {
		installations, exists := cfg[sanitizedRegion]
		if !exists {
			return fmt.Errorf("region '%s' not found", sanitizedRegion)
		}

		// Validate installation index
		if installationIndex < 0 || installationIndex >= len(installations) {
			return fmt.Errorf("installation index %d is out of bounds (region '%s' has %d installations)", installationIndex, sanitizedRegion, len(installations))
		}

		// Check if installation name already exists in the region (excluding current index, case-insensitive)
		if err := cfg.ValidateInstallationNameUnique(sanitizedRegion, sanitizedInstallation.Name, installationIndex); err != nil {
			return err
		}

		// Use the existing UpdateInstallation method from Config model
		cfg.UpdateInstallation(sanitizedRegion, installationIndex, sanitizedInstallation)

		log.Printf("Successfully updated installation at index %d in region '%s'", installationIndex, sanitizedRegion)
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

// GetValidationErrors returns detailed validation errors for an installation
func (a *App) GetValidationErrors(region string, installation config.Installation) []validation.ValidationError {
	validationResult := a.ValidateInstallationInput(region, installation)
	return validationResult.Errors
}

// SanitizeInstallationInput sanitizes installation input and returns the cleaned data
func (a *App) SanitizeInstallationInput(region string, installation config.Installation) (string, config.Installation) {
	sanitizer := validation.NewInputSanitizer()

	sanitizedInstallation := config.Installation{
		Name: sanitizer.SanitizeInstallationName(installation.Name),
		Path: sanitizer.SanitizePath(installation.Path),
		Icon: sanitizer.SanitizePath(installation.Icon),
		Args: sanitizer.SanitizeArguments(installation.Args),
	}
	sanitizedRegion := sanitizer.SanitizeRegionName(region)

	return sanitizedRegion, sanitizedInstallation
}

// ValidateCustomIconData validates base64 custom icon data for frontend
func (a *App) ValidateCustomIconData(base64Data string) *validation.ValidationResult {
	result := validation.NewValidationResult()

	if base64Data == "" {
		return result // Empty is valid
	}

	// Validate the custom icon
	if err := a.ValidateCustomIcon(base64Data); err != nil {
		result.AddError("icon", "", err.Error(), "INVALID_CUSTOM_ICON")
	}

	return result
}

// OpenFilePickerDialog opens a file picker dialog for selecting executable files
func (a *App) OpenFilePickerDialog() (string, error) {
	log.Println("Opening file picker dialog for executable selection")

	// Dialogs moved onto the App in Wails v3 beta: the package-level
	// application.OpenFileDialog() constructor is gone, and the dialog is now
	// reached through the running application's DialogManager. Get() returns
	// nil before the application is created (tests, or a bound method racing
	// startup), which would otherwise panic on the field access below.
	app := application.Get()
	if app == nil {
		return "", fmt.Errorf("failed to open file picker: application not initialized")
	}

	// Create file dialog with appropriate filters for executable files
	dialog := app.Dialog.OpenFile()
	dialog.SetTitle("Select MapleStory Executable")

	// Add filters for executable files
	dialog.AddFilter("Executable Files (*.exe)", "*.exe")
	dialog.AddFilter("All Files (*.*)", "*.*")

	// Prompt for single file selection
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		log.Printf("File picker dialog error: %v", err)
		return "", fmt.Errorf("failed to open file picker: %w", err)
	}

	if path == "" {
		log.Println("File picker dialog was cancelled by user")
		return "", nil // User cancelled, return empty string
	}

	log.Printf("File selected via file picker: %s", path)
	return path, nil
}
