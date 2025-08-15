package config

import (
	"encoding/json"
	"testing"
)

func TestConfigOperations(t *testing.T) {
	config := make(Config)

	// Test adding installations
	installation1 := Installation{
		Name: "v90",
		Path: "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe",
		Icon: "C:\\Icons\\v90.png",
		Args: "-windowed",
	}

	installation2 := Installation{
		Name: "v97",
		Path: "C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe",
	}

	config.AddInstallation("NA", installation1)
	config.AddInstallation("NA", installation2)

	// Test getting installations
	installations := config.GetInstallations("NA")
	if len(installations) != 2 {
		t.Errorf("Expected 2 installations, got %d", len(installations))
	}

	// Test getting regions
	regions := config.GetRegions()
	if len(regions) != 1 || regions[0] != "NA" {
		t.Errorf("Expected region 'NA', got %v", regions)
	}

	// Test moving installation
	config.MoveInstallation("NA", 0, 1)
	installations = config.GetInstallations("NA")
	if installations[0].Name != "v97" {
		t.Errorf("Expected first installation to be 'v97' after move, got '%s'", installations[0].Name)
	}

	// Test removing installation
	config.RemoveInstallation("NA", 0)
	installations = config.GetInstallations("NA")
	if len(installations) != 1 {
		t.Errorf("Expected 1 installation after removal, got %d", len(installations))
	}

	// Test region auto-deletion
	config.RemoveInstallation("NA", 0)
	regions = config.GetRegions()
	if len(regions) != 0 {
		t.Errorf("Expected no regions after removing all installations, got %v", regions)
	}
}

func TestRegionSorting(t *testing.T) {
	config := make(Config)

	config.AddInstallation("KMS", Installation{Name: "test", Path: "test"})
	config.AddInstallation("NA", Installation{Name: "test", Path: "test"})
	config.AddInstallation("MSEA", Installation{Name: "test", Path: "test"})

	regions := config.GetRegions()
	expectedOrder := []string{"KMS", "MSEA", "NA"}

	for i, region := range regions {
		if region != expectedOrder[i] {
			t.Errorf("Region %d: expected '%s', got '%s'", i, expectedOrder[i], region)
		}
	}
}

func TestRenameRegion(t *testing.T) {
	config := make(Config)

	// Add some installations to the original region
	installation1 := Installation{
		Name: "v90",
		Path: "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe",
	}
	installation2 := Installation{
		Name: "v97",
		Path: "C:\\Games\\MapleStory\\NA\\v97\\MapleStory.exe",
	}

	config.AddInstallation("NA", installation1)
	config.AddInstallation("NA", installation2)

	// Verify original region exists
	originalInstallations := config.GetInstallations("NA")
	if len(originalInstallations) != 2 {
		t.Fatalf("Expected 2 installations in original region, got %d", len(originalInstallations))
	}

	// Rename the region
	config.RenameRegion("NA", "North America")

	// Verify old region is gone
	oldInstallations := config.GetInstallations("NA")
	if len(oldInstallations) != 0 {
		t.Errorf("Expected old region 'NA' to be empty after rename, got %d installations", len(oldInstallations))
	}

	// Verify new region has the installations
	newInstallations := config.GetInstallations("North America")
	if len(newInstallations) != 2 {
		t.Errorf("Expected 2 installations in new region 'North America', got %d", len(newInstallations))
	}

	// Verify installation data is preserved
	if newInstallations[0].Name != installation1.Name || newInstallations[1].Name != installation2.Name {
		t.Error("Installation data was not preserved during region rename")
	}

	// Test renaming non-existent region (should do nothing)
	config.RenameRegion("NonExistent", "NewName")
	regions := config.GetRegions()
	if len(regions) != 1 || regions[0] != "North America" {
		t.Errorf("Renaming non-existent region should not affect config, got regions: %v", regions)
	}

	// Test renaming with empty name (should do nothing)
	config.RenameRegion("North America", "")
	finalInstallations := config.GetInstallations("North America")
	if len(finalInstallations) != 2 {
		t.Error("Renaming with empty name should not affect the region")
	}
}

func TestJSONSerialization(t *testing.T) {
	config := make(Config)

	installation := Installation{
		Name: "v90",
		Path: "C:\\Games\\MapleStory\\NA\\v90\\MapleStory.exe",
		Icon: "C:\\Icons\\v90.png",
		Args: "-windowed",
	}

	config.AddInstallation("NA", installation)

	// Test JSON marshaling
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatalf("Failed to marshal config: %v", err)
	}

	// Test JSON unmarshaling
	var newConfig Config
	if err := json.Unmarshal(data, &newConfig); err != nil {
		t.Fatalf("Failed to unmarshal config: %v", err)
	}

	// Verify data integrity
	newInstallations := newConfig.GetInstallations("NA")
	if len(newInstallations) != 1 {
		t.Errorf("Expected 1 installation after unmarshaling, got %d", len(newInstallations))
	}

	if newInstallations[0].Name != installation.Name {
		t.Errorf("Expected name '%s', got '%s'", installation.Name, newInstallations[0].Name)
	}
}

func TestDefaultSettings(t *testing.T) {
	settings := DefaultSettings()

	if settings.Window.Width != 800 || settings.Window.Height != 600 {
		t.Errorf("Expected default window size 800x600, got %dx%d",
			settings.Window.Width, settings.Window.Height)
	}

	if !settings.MinimizeToTrayOnClose {
		t.Error("Expected MinimizeToTrayOnClose to be true by default")
	}

	if settings.ConfigPath != "" {
		t.Error("Expected ConfigPath to be empty in default settings")
	}
}
