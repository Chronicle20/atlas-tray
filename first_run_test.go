package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestFirstRunExperience validates the complete first-run experience
func TestFirstRunExperience(t *testing.T) {
	// Create a temporary directory to simulate %APPDATA%
	tempDir := t.TempDir()

	// Save original APPDATA environment variable
	originalAppData := os.Getenv("APPDATA")
	defer func() {
		if originalAppData == "" {
			os.Unsetenv("APPDATA")
		} else {
			os.Setenv("APPDATA", originalAppData)
		}
	}()

	// Set APPDATA to our temporary directory for testing
	os.Setenv("APPDATA", tempDir)

	t.Run("First Run - Directory Creation", func(t *testing.T) {
		// Create a new settings manager
		settingsManager := config.NewSettingsManager()

		// Test loading settings (should create directories on first run)
		err := settingsManager.Load()
		if err != nil {
			t.Fatalf("Expected settings to load successfully on first run, got error: %v", err)
		}

		// Verify that the MapleLauncher directory was created
		mapleLauncherDir := filepath.Join(tempDir, "MapleLauncher")
		if _, err := os.Stat(mapleLauncherDir); os.IsNotExist(err) {
			t.Errorf("Expected MapleLauncher directory to be created at %s", mapleLauncherDir)
		}

		// Verify that settings.json was created with defaults
		settingsPath := filepath.Join(mapleLauncherDir, "settings.json")
		if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
			t.Errorf("Expected settings.json to be created at %s", settingsPath)
		}
	})

	t.Run("First Run - Default Settings Initialization", func(t *testing.T) {
		settingsManager := config.NewSettingsManager()
		err := settingsManager.Load()
		if err != nil {
			t.Fatalf("Settings load failed: %v", err)
		}

		settings := settingsManager.GetSettings()

		// Verify default settings values
		if settings.MinimizeToTrayOnClose != true {
			t.Errorf("Expected MinimizeToTrayOnClose to default to true, got %t", settings.MinimizeToTrayOnClose)
		}

		if settings.Window.Width != 800 {
			t.Errorf("Expected default window width to be 800, got %d", settings.Window.Width)
		}

		if settings.Window.Height != 600 {
			t.Errorf("Expected default window height to be 600, got %d", settings.Window.Height)
		}

		if settings.Window.X != 100 {
			t.Errorf("Expected default window X position to be 100, got %d", settings.Window.X)
		}

		if settings.Window.Y != 100 {
			t.Errorf("Expected default window Y position to be 100, got %d", settings.Window.Y)
		}

		if settings.Window.Visible != false {
			t.Errorf("Expected default window visibility to be false (starts in tray), got %t", settings.Window.Visible)
		}

		// Verify config path is set to expected default location
		expectedConfigPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
		if settings.ConfigPath != expectedConfigPath {
			t.Errorf("Expected config path to be %s, got %s", expectedConfigPath, settings.ConfigPath)
		}
	})

	t.Run("First Run - Configuration File Creation", func(t *testing.T) {
		configManager := config.NewConfigManager()

		// Load settings first to set up paths
		settingsManager := config.NewSettingsManager()
		err := settingsManager.Load()
		if err != nil {
			t.Fatalf("Settings load failed: %v", err)
		}

		// Set config path in config manager
		configPath := settingsManager.GetConfigPath()
		err = configManager.SetConfigPath(configPath)
		if err != nil {
			t.Fatalf("Failed to set config path: %v", err)
		}

		// Test loading configuration (should create empty config on first run)
		err = configManager.LoadConfig()
		if err != nil {
			t.Errorf("Expected config to load successfully on first run, got error: %v", err)
		}

		// Save the config to ensure it gets written to disk
		err = configManager.SaveConfig()
		if err != nil {
			t.Errorf("Expected config to save successfully on first run, got error: %v", err)
		}

		// Verify that config.json was created
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			t.Errorf("Expected config.json to be created at %s", configPath)
		}

		// Verify that the config is empty (no regions/installations on first run)
		cfg := configManager.GetConfig()
		if len(cfg) != 0 {
			t.Errorf("Expected empty config on first run, got %d regions", len(cfg))
		}
	})

	t.Run("First Run - App Startup Process", func(t *testing.T) {
		// Create app instance
		app := NewApp()

		// Create context for startup
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// Test startup process
		err := app.OnStartup(ctx, application.ServiceOptions{})
		if err != nil {
			t.Fatalf("Expected successful startup on first run, got error: %v", err)
		}

		// Verify settings were loaded
		settings := app.GetSettings()
		if settings == nil {
			t.Error("Expected settings to be loaded after startup")
		}

		// Verify config was loaded (should be empty)
		cfg := app.GetConfig()
		if cfg == nil {
			t.Error("Expected config to be loaded after startup")
		}

		// Verify installation manager was initialized
		if app.installationManager == nil {
			t.Error("Expected installation manager to be initialized after startup")
		}

		// Test shutdown process
		err = app.OnShutdown(ctx)
		if err != nil {
			t.Errorf("Expected successful shutdown, got error: %v", err)
		}
	})

	t.Run("First Run - Settings Validation", func(t *testing.T) {
		settingsManager := config.NewSettingsManager()
		err := settingsManager.Load()
		if err != nil {
			t.Fatalf("Settings load failed: %v", err)
		}

		// Validate loaded settings - expect config path to be empty initially  
		errors := settingsManager.ValidateSettings()
		// On first run, we expect one error: empty config path
		// This is normal behavior and gets resolved when LoadSettings is called
		if len(errors) != 1 {
			t.Errorf("Expected 1 validation error (empty config path) for first-run settings, got %d: %v", len(errors), errors)
		} else if len(errors) > 0 && !strings.Contains(errors[0].Error(), "config path is empty") {
			t.Errorf("Expected config path error, got: %v", errors[0])
		}
	})

	t.Run("First Run - Directory Permissions", func(t *testing.T) {
		// Verify that directories were created with correct permissions
		mapleLauncherDir := filepath.Join(tempDir, "MapleLauncher")
		
		info, err := os.Stat(mapleLauncherDir)
		if err != nil {
			t.Fatalf("Failed to stat MapleLauncher directory: %v", err)
		}

		if !info.IsDir() {
			t.Error("Expected MapleLauncher to be a directory")
		}

		// Check permissions (on Unix systems)
		if runtime.GOOS != "windows" {
			mode := info.Mode()
			if mode.Perm() != fs.FileMode(0755) {
				t.Errorf("Expected directory permissions to be 0755, got %o", mode.Perm())
			}
		}

		// Check settings file permissions
		settingsPath := filepath.Join(mapleLauncherDir, "settings.json")
		info, err = os.Stat(settingsPath)
		if err != nil {
			t.Fatalf("Failed to stat settings.json: %v", err)
		}

		if runtime.GOOS != "windows" {
			mode := info.Mode()
			if mode.Perm() != fs.FileMode(0644) {
				t.Errorf("Expected settings.json permissions to be 0644, got %o", mode.Perm())
			}
		}
	})
}

// TestFirstRunErrorHandling tests error handling during first run
func TestFirstRunErrorHandling(t *testing.T) {
	t.Run("First Run - Read-only Directory", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Skipping read-only directory test on Windows")
		}

		// Create a read-only temporary directory
		readOnlyDir := t.TempDir()
		err := os.Chmod(readOnlyDir, 0555) // Read and execute only
		if err != nil {
			t.Fatalf("Failed to make directory read-only: %v", err)
		}
		defer os.Chmod(readOnlyDir, 0755) // Restore permissions for cleanup

		// Override APPDATA to use read-only directory
		originalAppData := os.Getenv("APPDATA")
		defer func() {
			if originalAppData == "" {
				os.Unsetenv("APPDATA")
			} else {
				os.Setenv("APPDATA", originalAppData)
			}
		}()
		os.Setenv("APPDATA", readOnlyDir)

		// Try to create settings manager
		settingsManager := config.NewSettingsManager()
		err = settingsManager.Load()
		
		// Should fail gracefully but continue with defaults
		if err == nil {
			t.Log("Settings load succeeded despite read-only directory (using defaults)")
		} else {
			// Error is expected, but should be handled gracefully
			if !strings.Contains(err.Error(), "permission denied") && 
			   !strings.Contains(err.Error(), "access is denied") {
				t.Errorf("Expected permission error, got: %v", err)
			}
		}
	})

	t.Run("First Run - Invalid Config Path", func(t *testing.T) {
		// Create a temporary directory to ensure APPDATA is set
		tempDir := t.TempDir()
		
		// Save original APPDATA environment variable
		originalAppData := os.Getenv("APPDATA")
		defer func() {
			if originalAppData == "" {
				os.Unsetenv("APPDATA")
			} else {
				os.Setenv("APPDATA", originalAppData)
			}
		}()
		os.Setenv("APPDATA", tempDir)
		
		configManager := config.NewConfigManager()
		
		// Set an invalid config path
		invalidPath := "/invalid/path/config.json"
		if runtime.GOOS == "windows" {
			invalidPath = "Z:\\invalid\\path\\config.json"
		}
		
		err := configManager.SetConfigPath(invalidPath)
		if err != nil {
			t.Fatalf("Failed to set invalid config path: %v", err)
		}

		// Try to load config - should handle gracefully
		err = configManager.LoadConfig()
		if err != nil {
			// Error is expected, verify it's handled appropriately
			t.Logf("Config load failed as expected: %v", err)
		}

		// Should still return empty config despite error
		cfg := configManager.GetConfig()
		if cfg == nil {
			t.Error("Expected non-nil config even with load error")
		}
	})
}

