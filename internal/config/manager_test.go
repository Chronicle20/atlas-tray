package config

import (
	"os"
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
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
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
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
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
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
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
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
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

// Integration Tests for full workflow scenarios

func TestManager_FullConfigurationWorkflow(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()

	// Set APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	os.Setenv("APPDATA", tempDir)
	defer os.Setenv("APPDATA", originalAppData)

	// Create manager and perform full initialization
	manager := NewManager()

	// Test LoadSettings (should create default settings)
	err := manager.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Verify default settings
	settings := manager.GetSettings()
	if settings == nil {
		t.Fatal("Settings should not be nil after load")
	}

	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be true by default")
	}

	// Test LoadConfig (should create empty config)
	err = manager.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	config := manager.GetConfig()
	if config == nil {
		t.Fatal("Config should not be nil after load")
	}

	// Test complete CRUD workflow
	// 1. Add entries to different regions
	entry1 := InstallationEntry{
		Name: "MapleStory v83",
		Path: "C:\\Games\\MS\\v83\\MapleStory.exe",
		Args: "-windowed",
		Icon: "custom.png",
	}

	entry2 := InstallationEntry{
		Name: "MapleStory v90",
		Path: "C:\\Games\\MS\\v90\\MapleStory.exe",
	}

	err = manager.AddEntry("GMS", entry1)
	if err != nil {
		t.Fatalf("Failed to add first entry: %v", err)
	}

	err = manager.AddEntry("GMS", entry2)
	if err != nil {
		t.Fatalf("Failed to add second entry: %v", err)
	}

	err = manager.AddEntry("KMS", InstallationEntry{
		Name: "Korean MS",
		Path: "C:\\Games\\KMS\\MapleStory.exe",
	})
	if err != nil {
		t.Fatalf("Failed to add KMS entry: %v", err)
	}

	// 2. Verify entries were added
	updatedConfig := manager.GetConfig()
	if len((*updatedConfig)["GMS"]) != 2 {
		t.Fatalf("Expected 2 GMS entries, got %d", len((*updatedConfig)["GMS"]))
	}

	if len((*updatedConfig)["KMS"]) != 1 {
		t.Fatalf("Expected 1 KMS entry, got %d", len((*updatedConfig)["KMS"]))
	}

	// 3. Test region ordering
	regions := manager.GetRegions()
	expectedOrder := []string{"GMS", "KMS"}
	if len(regions) != len(expectedOrder) {
		t.Fatalf("Expected %d regions, got %d", len(expectedOrder), len(regions))
	}

	for i, region := range regions {
		if region != expectedOrder[i] {
			t.Fatalf("Expected region %s at index %d, got %s", expectedOrder[i], i, region)
		}
	}

	// Add a third entry for proper reordering test
	err = manager.AddEntry("GMS", InstallationEntry{
		Name: "MapleStory v95",
		Path: "C:\\Games\\MS\\v95\\MapleStory.exe",
	})
	if err != nil {
		t.Fatalf("Failed to add third entry: %v", err)
	}

	// 4. Test entry reordering - move first item to the end
	err = manager.MoveEntry("GMS", 0, 2)
	if err != nil {
		t.Fatalf("Failed to move entry: %v", err)
	}

	// Verify order changed - after moving from 0 to 2, should be [v90, v83, v95]
	reorderedConfig := manager.GetConfig()
	if (*reorderedConfig)["GMS"][0].Name != "MapleStory v90" {
		t.Fatalf("Expected first entry to be 'MapleStory v90' after reorder, got %s", (*reorderedConfig)["GMS"][0].Name)
	}
	if (*reorderedConfig)["GMS"][1].Name != "MapleStory v83" {
		t.Fatalf("Expected second entry to be 'MapleStory v83' after reorder, got %s", (*reorderedConfig)["GMS"][1].Name)
	}
	if (*reorderedConfig)["GMS"][2].Name != "MapleStory v95" {
		t.Fatalf("Expected third entry to be 'MapleStory v95' after reorder, got %s", (*reorderedConfig)["GMS"][2].Name)
	}

	// 5. Test entry update
	updatedEntry := InstallationEntry{
		Name: "MapleStory v90 Updated",
		Path: "C:\\Games\\MS\\v90\\MapleStory.exe",
		Args: "-debug",
	}

	err = manager.UpdateEntry("GMS", 0, updatedEntry)
	if err != nil {
		t.Fatalf("Failed to update entry: %v", err)
	}

	// Verify update
	finalConfig := manager.GetConfig()
	if (*finalConfig)["GMS"][0].Name != "MapleStory v90 Updated" {
		t.Fatalf("Expected updated entry name, got %s", (*finalConfig)["GMS"][0].Name)
	}

	if (*finalConfig)["GMS"][0].Args != "-debug" {
		t.Fatalf("Expected updated args, got %s", (*finalConfig)["GMS"][0].Args)
	}

	// 6. Test region rename
	err = manager.RenameRegion("KMS", "KMST")
	if err != nil {
		t.Fatalf("Failed to rename region: %v", err)
	}

	// Verify rename
	renamedConfig := manager.GetConfig()
	if _, exists := (*renamedConfig)["KMS"]; exists {
		t.Fatal("Old region name should not exist after rename")
	}

	if _, exists := (*renamedConfig)["KMST"]; !exists {
		t.Fatal("New region name should exist after rename")
	}

	// 7. Test entry deletion (and auto-region removal)
	err = manager.DeleteEntry("KMST", 0)
	if err != nil {
		t.Fatalf("Failed to delete entry: %v", err)
	}

	// Verify entry and region were deleted
	cleanedConfig := manager.GetConfig()
	if _, exists := (*cleanedConfig)["KMST"]; exists {
		t.Fatal("Empty region should have been automatically deleted")
	}
}

func TestManager_FilePersistence(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()

	// Set APPDATA for testing
	originalAppData := os.Getenv("APPDATA")
	os.Setenv("APPDATA", tempDir)
	defer os.Setenv("APPDATA", originalAppData)

	// Create first manager instance
	manager1 := NewManager()
	err := manager1.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	err = manager1.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Add some data
	entry := InstallationEntry{
		Name: "Test Entry",
		Path: "/test/path.exe",
		Args: "-test",
	}

	err = manager1.AddEntry("TestRegion", entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}

	// Update window state
	err = manager1.UpdateWindowState(300, 400, 1200, 900)
	if err != nil {
		t.Fatalf("Failed to update window state: %v", err)
	}

	// Create second manager instance to test persistence
	manager2 := NewManager()
	err = manager2.LoadSettings()
	if err != nil {
		t.Fatalf("Failed to load settings with second manager: %v", err)
	}

	err = manager2.LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load config with second manager: %v", err)
	}

	// Verify data persisted
	settings2 := manager2.GetSettings()
	expectedWindow := WindowState{X: 300, Y: 400, Width: 1200, Height: 900}
	if settings2.Window != expectedWindow {
		t.Fatalf("Expected persisted window state %+v, got %+v", expectedWindow, settings2.Window)
	}

	config2 := manager2.GetConfig()
	if len((*config2)["TestRegion"]) != 1 {
		t.Fatalf("Expected 1 persisted entry, got %d", len((*config2)["TestRegion"]))
	}

	persistedEntry := (*config2)["TestRegion"][0]
	if persistedEntry.Name != entry.Name || persistedEntry.Path != entry.Path || persistedEntry.Args != entry.Args {
		t.Fatalf("Entry not persisted correctly: %+v", persistedEntry)
	}
}

func TestManager_MoveEntry(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()

	// Create manager and initialize with test data
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}

	// Initialize config with multiple entries
	config := Config{
		"NA": []InstallationEntry{
			{Name: "Entry 1", Path: "/path/1.exe"},
			{Name: "Entry 2", Path: "/path/2.exe"},
			{Name: "Entry 3", Path: "/path/3.exe"},
		},
	}
	manager.config = &config

	// Test moving entry from position 0 to position 2
	err := manager.MoveEntry("NA", 0, 2)
	if err != nil {
		t.Fatalf("Failed to move entry: %v", err)
	}

	// Verify new order: [Entry 2, Entry 1, Entry 3]
	// When moving from 0 to 2, the item goes to position 1 after adjustment
	entries := (*manager.config)["NA"]
	expected := []string{"Entry 2", "Entry 1", "Entry 3"}

	for i, expectedName := range expected {
		if entries[i].Name != expectedName {
			t.Fatalf("Expected entry %s at position %d, got %s", expectedName, i, entries[i].Name)
		}
	}

	// Test moving entry from position 2 to position 0
	err = manager.MoveEntry("NA", 2, 0)
	if err != nil {
		t.Fatalf("Failed to move entry back: %v", err)
	}

	// Verify new order: [Entry 3, Entry 2, Entry 1]
	entries = (*manager.config)["NA"]
	originalExpected := []string{"Entry 3", "Entry 2", "Entry 1"}

	for i, expectedName := range originalExpected {
		if entries[i].Name != expectedName {
			t.Fatalf("Expected entry %s at position %d after move back, got %s", expectedName, i, entries[i].Name)
		}
	}

	// Test error cases
	err = manager.MoveEntry("NonExistent", 0, 1)
	if err == nil {
		t.Error("Expected error when moving entry in non-existent region")
	}

	err = manager.MoveEntry("NA", -1, 1)
	if err == nil {
		t.Error("Expected error with invalid fromIndex")
	}

	err = manager.MoveEntry("NA", 0, 10)
	if err == nil {
		t.Error("Expected error with invalid toIndex")
	}
}

func TestManager_UpdateEntry(t *testing.T) {
	// Create temp directory for test
	tempDir := t.TempDir()

	// Create manager and initialize with test data
	manager := NewManager()
	manager.settingsPath = filepath.Join(tempDir, "settings.json")
	manager.settings = &Settings{
		ConfigPath:            filepath.Join(tempDir, "config.json"),
		MinimizeToTrayOnClose: true,
		Window:                WindowState{X: 100, Y: 100, Width: 800, Height: 600},
	}

	// Initialize config with test data
	config := Config{
		"NA": []InstallationEntry{
			{Name: "Original Entry", Path: "/original/path.exe", Args: "-original"},
		},
	}
	manager.config = &config

	// Test updating entry
	updatedEntry := InstallationEntry{
		Name: "Updated Entry",
		Path: "/updated/path.exe",
		Args: "-updated",
		Icon: "/custom/icon.png",
	}

	err := manager.UpdateEntry("NA", 0, updatedEntry)
	if err != nil {
		t.Fatalf("Failed to update entry: %v", err)
	}

	// Verify entry was updated
	entry := (*manager.config)["NA"][0]
	if entry.Name != updatedEntry.Name {
		t.Errorf("Expected name %s, got %s", updatedEntry.Name, entry.Name)
	}
	if entry.Path != updatedEntry.Path {
		t.Errorf("Expected path %s, got %s", updatedEntry.Path, entry.Path)
	}
	if entry.Args != updatedEntry.Args {
		t.Errorf("Expected args %s, got %s", updatedEntry.Args, entry.Args)
	}
	if entry.Icon != updatedEntry.Icon {
		t.Errorf("Expected icon %s, got %s", updatedEntry.Icon, entry.Icon)
	}

	// Test error cases
	err = manager.UpdateEntry("NonExistent", 0, updatedEntry)
	if err == nil {
		t.Error("Expected error when updating entry in non-existent region")
	}

	err = manager.UpdateEntry("NA", 10, updatedEntry)
	if err == nil {
		t.Error("Expected error when updating entry at invalid index")
	}

	err = manager.UpdateEntry("NA", -1, updatedEntry)
	if err == nil {
		t.Error("Expected error when updating entry at negative index")
	}
}
