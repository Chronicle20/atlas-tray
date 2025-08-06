//go:build wails

package main

import (
	"context"
	"fmt"

	"atlas-tray/internal/config"
	"atlas-tray/internal/icon"
	"atlas-tray/internal/launcher"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App struct
type App struct {
	configManager *config.Manager
	iconExtractor *icon.Extractor
	launcher      *launcher.Launcher
	ctx           context.Context
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		configManager: config.NewManager(),
		iconExtractor: icon.New(),
		launcher:      launcher.New(),
	}
}

// Initialize initializes the configuration
func (a *App) Initialize() {
	// Initialize configuration
	if err := a.configManager.LoadSettings(); err != nil {
		fmt.Printf("Failed to load settings: %v\n", err)
	}

	if err := a.configManager.LoadConfig(); err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
	}
}

// Greet returns a greeting for the given name
func (a *App) Greet(name string) string {
	return fmt.Sprintf("Hello %s, It's show time!", name)
}

// GetConfig returns the current configuration
func (a *App) GetConfig() *config.Config {
	return a.configManager.GetConfig()
}

// GetSettings returns the current settings
func (a *App) GetSettings() *config.Settings {
	return a.configManager.GetSettings()
}

// UpdateWindowState updates the window state in settings
func (a *App) UpdateWindowState(x, y, width, height int) error {
	return a.configManager.UpdateWindowState(x, y, width, height)
}

// AddEntry adds a new installation entry to a region
func (a *App) AddEntry(region string, entry config.InstallationEntry) error {
	return a.configManager.AddEntry(region, entry)
}

// UpdateEntry updates an existing installation entry
func (a *App) UpdateEntry(region string, index int, entry config.InstallationEntry) error {
	return a.configManager.UpdateEntry(region, index, entry)
}

// DeleteEntry removes an installation entry from a region
func (a *App) DeleteEntry(region string, index int) error {
	return a.configManager.DeleteEntry(region, index)
}

// MoveEntry moves an entry within a region (for drag-and-drop reordering)
func (a *App) MoveEntry(region string, fromIndex, toIndex int) error {
	return a.configManager.MoveEntry(region, fromIndex, toIndex)
}

// RenameRegion renames a region
func (a *App) RenameRegion(oldName, newName string) error {
	return a.configManager.RenameRegion(oldName, newName)
}

// GetRegions returns all regions sorted alphabetically
func (a *App) GetRegions() []string {
	return a.configManager.GetRegions()
}

// ExtractIconFromExecutable extracts an icon from the given executable path
// Returns the path to the extracted icon file, or empty string if extraction fails
func (a *App) ExtractIconFromExecutable(executablePath string) string {
	iconPath, err := a.iconExtractor.ExtractFromExecutable(executablePath)
	if err != nil {
		fmt.Printf("Failed to extract icon from %s: %v\n", executablePath, err)
		return ""
	}
	return iconPath
}

// GetIconPathForEntry returns the appropriate icon path for an installation entry
// Prioritizes custom icons, falls back to extracted executable icons
func (a *App) GetIconPathForEntry(executablePath, customIconPath string) string {
	iconPath, err := a.iconExtractor.GetIconPath(executablePath, customIconPath)
	if err != nil {
		fmt.Printf("Failed to get icon path for %s: %v\n", executablePath, err)
		return ""
	}
	return iconPath
}

// LaunchEntry launches a MapleStory installation by region and entry index
// Returns an error message string if launch fails, empty string on success
func (a *App) LaunchEntry(region string, index int) string {
	config := a.configManager.GetConfig()
	if config == nil {
		return "Configuration not loaded"
	}

	regionEntries, exists := (*config)[region]
	if !exists {
		return fmt.Sprintf("Region '%s' not found", region)
	}

	if index < 0 || index >= len(regionEntries) {
		return fmt.Sprintf("Entry index %d out of range for region '%s'", index, region)
	}

	entry := regionEntries[index]

	// Launch the executable
	err := a.launcher.Launch(entry.Path, entry.Args)
	if err != nil {
		return fmt.Sprintf("Failed to launch '%s': %v", entry.Name, err)
	}

	fmt.Printf("Successfully launched '%s' from region '%s'\n", entry.Name, region)
	return ""
}

// SetContext sets the context for the app (used for Wails runtime operations)
func (a *App) SetContext(ctx context.Context) {
	a.ctx = ctx
}

// OpenFileDialog opens a file dialog for selecting executable files
func (a *App) OpenFileDialog() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("context not set")
	}

	result, err := application.OpenFileDialog(a.ctx, application.OpenDialogOptions{
		Title: "Select Executable",
		Filters: []application.FileFilter{
			{
				DisplayName: "Executable Files",
				Pattern:     "*.exe",
			},
			{
				DisplayName: "All Files",
				Pattern:     "*.*",
			},
		},
	})

	if err != nil {
		return "", err
	}

	return result, nil
}
