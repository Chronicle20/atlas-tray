package config

import (
	"path/filepath"
	"testing"
)

func TestManager_AddEntry(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()
	
	// Create manager and initialize settings
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:           filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window: WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}
	
	// Initialize empty config
	config := make(Config)
	manager.config = &config
	
	// Test adding entry
	entry := InstallationEntry{
		Name: "Test Entry",
		Path: "/path/to/test.exe",
		Args: "-windowed",
	}
	
	err := manager.AddEntry("NA", entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	// Verify entry was added
	if len((*manager.config)["NA"]) != 1 {
		t.Fatalf("Expected 1 entry in NA region, got %d", len((*manager.config)["NA"]))
	}
	
	addedEntry := (*manager.config)["NA"][0]
	if addedEntry.Name != entry.Name || addedEntry.Path != entry.Path || addedEntry.Args != entry.Args {
		t.Fatalf("Entry not added correctly: %+v", addedEntry)
	}
}

func TestManager_DeleteEntry(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()
	
	// Create manager and initialize with test data
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:           filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window: WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}
	
	// Initialize config with test data
	config := Config{
		"NA": []InstallationEntry{
			{Name: "Entry 1", Path: "/path/1.exe"},
			{Name: "Entry 2", Path: "/path/2.exe"},
		},
	}
	manager.config = &config
	
	// Delete first entry
	err := manager.DeleteEntry("NA", 0)
	if err != nil {
		t.Fatalf("Failed to delete entry: %v", err)
	}
	
	// Verify entry was deleted
	if len((*manager.config)["NA"]) != 1 {
		t.Fatalf("Expected 1 entry after deletion, got %d", len((*manager.config)["NA"]))
	}
	
	if (*manager.config)["NA"][0].Name != "Entry 2" {
		t.Fatalf("Wrong entry remained after deletion: %s", (*manager.config)["NA"][0].Name)
	}
}

func TestManager_GetRegions(t *testing.T) {
	// Create manager and initialize with test data
	manager := NewManager()
	
	// Initialize config with multiple regions
	config := Config{
		"ZMS": []InstallationEntry{{Name: "Z Entry", Path: "/z.exe"}},
		"AMS": []InstallationEntry{{Name: "A Entry", Path: "/a.exe"}},
		"MMS": []InstallationEntry{{Name: "M Entry", Path: "/m.exe"}},
	}
	manager.config = &config
	
	// Get regions
	regions := manager.GetRegions()
	
	// Verify alphabetical ordering
	expected := []string{"AMS", "MMS", "ZMS"}
	if len(regions) != len(expected) {
		t.Fatalf("Expected %d regions, got %d", len(expected), len(regions))
	}
	
	for i, region := range regions {
		if region != expected[i] {
			t.Fatalf("Expected region %s at index %d, got %s", expected[i], i, region)
		}
	}
}

func TestManager_RenameRegion(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()
	
	// Create manager and initialize with test data
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:           filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window: WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}
	
	// Initialize config with test data
	config := Config{
		"OldName": []InstallationEntry{
			{Name: "Entry 1", Path: "/path/1.exe"},
		},
	}
	manager.config = &config
	
	// Rename region
	err := manager.RenameRegion("OldName", "NewName")
	if err != nil {
		t.Fatalf("Failed to rename region: %v", err)
	}
	
	// Verify region was renamed
	if _, exists := (*manager.config)["OldName"]; exists {
		t.Fatalf("Old region name still exists")
	}
	
	if _, exists := (*manager.config)["NewName"]; !exists {
		t.Fatalf("New region name does not exist")
	}
	
	if len((*manager.config)["NewName"]) != 1 {
		t.Fatalf("Expected 1 entry in renamed region, got %d", len((*manager.config)["NewName"]))
	}
}

func TestManager_UpdateWindowState(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()
	
	// Create manager and initialize settings
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:           filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window: WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}
	
	// Test updating window state
	newX, newY, newWidth, newHeight := 200, 300, 1024, 768
	err := manager.UpdateWindowState(newX, newY, newWidth, newHeight)
	if err != nil {
		t.Fatalf("Failed to update window state: %v", err)
	}
	
	// Verify state was updated
	expected := WindowState{
		X:      newX,
		Y:      newY,
		Width:  newWidth,
		Height: newHeight,
	}
	
	if manager.settings.Window != expected {
		t.Fatalf("Expected window state %+v, got %+v", expected, manager.settings.Window)
	}
	
	// Test with invalid manager (no settings loaded)
	invalidManager := NewManager()
	err = invalidManager.UpdateWindowState(100, 100, 800, 600)
	if err == nil {
		t.Fatal("Expected error when updating window state with no settings loaded")
	}
}