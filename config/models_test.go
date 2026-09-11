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

// referenceMove is an independent remove-then-insert implementation used as the
// oracle for MoveInstallation. Names are single letters so failures read as
// strings like "BCDEA".
func referenceMove(names []string, fromIndex, toIndex int) []string {
	item := names[fromIndex]
	without := make([]string, 0, len(names))
	without = append(without, names[:fromIndex]...)
	without = append(without, names[fromIndex+1:]...)

	result := make([]string, 0, len(names))
	result = append(result, without[:toIndex]...)
	result = append(result, item)
	result = append(result, without[toIndex:]...)
	return result
}

func regionNames(c Config, region string) string {
	out := ""
	for _, inst := range c.GetInstallations(region) {
		out += inst.Name
	}
	return out
}

// TestMoveInstallationExhaustive checks every (n, from, to) permutation for
// region sizes 2..6 against a reference remove-then-insert implementation.
func TestMoveInstallationExhaustive(t *testing.T) {
	letters := []string{"A", "B", "C", "D", "E", "F"}

	for n := 2; n <= 6; n++ {
		for from := 0; from < n; from++ {
			for to := 0; to < n; to++ {
				if from == to {
					continue
				}

				config := make(Config)
				for i := 0; i < n; i++ {
					config.AddInstallation("NA", Installation{
						Name: letters[i],
						Path: "C:\\Games\\" + letters[i] + ".exe",
					})
				}

				want := ""
				for _, name := range referenceMove(letters[:n], from, to) {
					want += name
				}

				config.MoveInstallation("NA", from, to)
				got := regionNames(config, "NA")

				if got != want {
					t.Errorf("n=%d from=%d to=%d: got=%s want=%s", n, from, to, got, want)
				}
			}
		}
	}
}

// TestMoveInstallationInvalid verifies out-of-range and no-op moves leave the
// region untouched.
func TestMoveInstallationInvalid(t *testing.T) {
	tests := []struct {
		name             string
		region           string
		fromIndex        int
		toIndex          int
		expectedOrdering string
	}{
		{"unknown region", "EU", 0, 1, "ABC"},
		{"negative from", "NA", -1, 1, "ABC"},
		{"negative to", "NA", 1, -1, "ABC"},
		{"from out of range", "NA", 3, 1, "ABC"},
		{"to out of range", "NA", 1, 3, "ABC"},
		{"same index", "NA", 1, 1, "ABC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := make(Config)
			for _, name := range []string{"A", "B", "C"} {
				config.AddInstallation("NA", Installation{Name: name, Path: "C:\\Games\\" + name + ".exe"})
			}

			config.MoveInstallation(tt.region, tt.fromIndex, tt.toIndex)

			if got := regionNames(config, "NA"); got != tt.expectedOrdering {
				t.Errorf("Expected ordering '%s', got '%s'", tt.expectedOrdering, got)
			}
		})
	}
}

func TestValidateReorderIndices(t *testing.T) {
	tests := []struct {
		name      string
		region    string
		fromIndex int
		toIndex   int
		wantErr   bool
	}{
		{"valid move", "NA", 0, 2, false},
		{"same index is valid (no-op)", "NA", 1, 1, false},
		{"region not found", "EU", 0, 1, true},
		{"fromIndex negative", "NA", -1, 1, true},
		{"fromIndex out of range", "NA", 3, 1, true},
		{"toIndex negative", "NA", 1, -1, true},
		{"toIndex out of range", "NA", 1, 3, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := make(Config)
			for _, name := range []string{"A", "B", "C"} {
				cfg.AddInstallation("NA", Installation{Name: name, Path: "C:\\Games\\" + name + ".exe"})
			}

			err := cfg.ValidateReorderIndices(tt.region, tt.fromIndex, tt.toIndex)
			if tt.wantErr && err == nil {
				t.Errorf("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateInstallationNameUnique(t *testing.T) {
	tests := []struct {
		name         string
		region       string
		checkName    string
		excludeIndex int
		wantErr      bool
	}{
		{"unique name is valid", "NA", "New Name", -1, false},
		{"exact duplicate rejected", "NA", "v90", -1, true},
		{"case-insensitive duplicate rejected", "NA", "  V90  ", -1, true},
		{"duplicate excluded by index is valid", "NA", "v90", 0, false},
		{"duplicate not excluded by a different index", "NA", "v90", 1, true},
		{"region with no installations is always valid", "EU", "v90", -1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := make(Config)
			cfg.AddInstallation("NA", Installation{Name: "v90", Path: "C:\\Games\\v90.exe"})
			cfg.AddInstallation("NA", Installation{Name: "v97", Path: "C:\\Games\\v97.exe"})

			err := cfg.ValidateInstallationNameUnique(tt.region, tt.checkName, tt.excludeIndex)
			if tt.wantErr && err == nil {
				t.Errorf("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateRenameRegionAndIsSameRegionName(t *testing.T) {
	tests := []struct {
		name    string
		oldName string
		newName string
		wantErr bool
	}{
		{"rename to unused name is valid", "NA", "NA2", false},
		{"same name (exact) is a valid no-op", "NA", "NA", false},
		{"same name (case/whitespace) is a valid no-op", "NA", "  na  ", false},
		{"old region not found", "EU", "EU2", true},
		{"new name collides with another existing region", "NA", "KMS", true},
		{"new name collides case-insensitively", "NA", "kms", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := make(Config)
			cfg.AddInstallation("NA", Installation{Name: "v90", Path: "C:\\Games\\v90.exe"})
			cfg.AddInstallation("KMS", Installation{Name: "v90", Path: "C:\\Games\\v90.exe"})

			err := cfg.ValidateRenameRegion(tt.oldName, tt.newName)
			if tt.wantErr && err == nil {
				t.Errorf("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error, got %v", err)
			}
		})
	}
}

func TestIsSameRegionName(t *testing.T) {
	cfg := make(Config)

	if !cfg.IsSameRegionName("NA", "na") {
		t.Error("expected case-insensitive match to be true")
	}
	if !cfg.IsSameRegionName(" NA ", "NA") {
		t.Error("expected trimmed match to be true")
	}
	if cfg.IsSameRegionName("NA", "EU") {
		t.Error("expected different names to be false")
	}
}

func TestIsValidTheme(t *testing.T) {
	tests := []struct {
		theme string
		want  bool
	}{
		{"light", true},
		{"dark", true},
		{"system", true},
		{"", false},
		{"blue", false},
		{"LIGHT", false}, // case-sensitive: the file stores lowercase only
		{" light", false},
	}

	for _, tt := range tests {
		if got := IsValidTheme(tt.theme); got != tt.want {
			t.Errorf("IsValidTheme(%q) = %v, want %v", tt.theme, got, tt.want)
		}
	}
}

func TestNormalizeTheme(t *testing.T) {
	tests := []struct {
		name  string
		theme string
		want  string
	}{
		{"empty means a build predating the field (CS-2)", "", ThemeLight},
		{"light passes through", "light", ThemeLight},
		{"dark passes through", "dark", ThemeDark},
		{"system passes through", "system", ThemeSystem},
		{"hand-edited garbage coerces to light (CS-3)", "blue", ThemeLight},
		{"wrong case is not a valid value", "LIGHT", ThemeLight},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeTheme(tt.theme); got != tt.want {
				t.Errorf("NormalizeTheme(%q) = %q, want %q", tt.theme, got, tt.want)
			}
		})
	}
}

func TestDefaultSettingsTheme(t *testing.T) {
	// FR-2/CS-1: a fresh install must look exactly like the current build.
	if got := DefaultSettings().Theme; got != ThemeLight {
		t.Errorf("DefaultSettings().Theme = %q, want %q", got, ThemeLight)
	}
}

// TestDefaultSettingsMinimizeToTray covers FR-14 for the no-file case:
// MigrateSettings returns DefaultSettings() when settings.json is absent
// (config/migration.go:76-79), so this is the only guard for a fresh install.
func TestDefaultSettingsMinimizeToTray(t *testing.T) {
	if got := DefaultSettings().MinimizeToTray; got != true {
		t.Errorf("DefaultSettings().MinimizeToTray = %v, want true", got)
	}
}
