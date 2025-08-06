package main

import (
	"context"
	"fmt"

	"atlas-tray/internal/config"
)

// App struct
type App struct {
	ctx           context.Context
	configManager *config.Manager
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		configManager: config.NewManager(),
	}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	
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
