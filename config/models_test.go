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