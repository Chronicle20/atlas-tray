//go:build !wails

package main

import (
	"atlas-tray/internal/config"
)

// App struct for testing (stub)
type App struct {
	configManager *config.Manager
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		configManager: config.NewManager(),
	}
}

// Initialize initializes the configuration
func (a *App) Initialize() {
	_ = a.configManager.LoadSettings()
	_ = a.configManager.LoadConfig()
}

// Stub methods for testing
func (a *App) Greet(name string) string {
	return "Hello " + name
}

func (a *App) GetConfig() *config.Config {
	return a.configManager.GetConfig()
}

func (a *App) GetSettings() *config.Settings {
	return a.configManager.GetSettings()
}

func (a *App) UpdateWindowState(x, y, width, height int) error {
	return a.configManager.UpdateWindowState(x, y, width, height)
}

func (a *App) AddEntry(region string, entry config.InstallationEntry) error {
	return a.configManager.AddEntry(region, entry)
}

func (a *App) UpdateEntry(region string, index int, entry config.InstallationEntry) error {
	return a.configManager.UpdateEntry(region, index, entry)
}

func (a *App) DeleteEntry(region string, index int) error {
	return a.configManager.DeleteEntry(region, index)
}

func (a *App) MoveEntry(region string, fromIndex, toIndex int) error {
	return a.configManager.MoveEntry(region, fromIndex, toIndex)
}

func (a *App) RenameRegion(oldName, newName string) error {
	return a.configManager.RenameRegion(oldName, newName)
}

func (a *App) GetRegions() []string {
	return a.configManager.GetRegions()
}

func (a *App) ExtractIconFromExecutable(executablePath string) string {
	return ""
}

func (a *App) GetIconPathForEntry(executablePath, customIconPath string) string {
	return ""
}

func (a *App) LaunchEntry(region string, index int) string {
	return ""
}

func (a *App) OpenFileDialog() (string, error) {
	return "", nil
}
