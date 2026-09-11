package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Current configuration schema version
const (
	CurrentConfigVersion   = 1
	CurrentSettingsVersion = 1
)

// The three accepted theme preferences. This is the single accepted-value list
// (CS-4): config/settings.go's load coercion, app.go's SetTheme validation, and
// validation/validation.go's validateTheme all reference these. It lives here
// rather than in validation because validation already imports config, and the
// reverse would be an import cycle.
const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// IsValidTheme reports whether theme is one of the three accepted preferences.
// Comparison is exact: settings.json stores lowercase, so "LIGHT" is invalid.
func IsValidTheme(theme string) bool {
	switch theme {
	case ThemeLight, ThemeDark, ThemeSystem:
		return true
	default:
		return false
	}
}

// NormalizeTheme returns theme when it is valid and ThemeLight otherwise.
// Empty means "written by a build predating this field" (CS-2); anything else
// non-empty means a hand-edited file (CS-3). Both resolve to light rather than
// failing, because the load path must not refuse to start.
//
// Note the asymmetry with IsValidTheme, which is intentional: NormalizeTheme
// never rejects, IsValidTheme does, because SetTheme has to tell its caller
// they were wrong.
func NormalizeTheme(theme string) string {
	if IsValidTheme(theme) {
		return theme
	}
	return ThemeLight
}

// Installation represents a single MapleStory installation entry
type Installation struct {
	Name string `json:"name"`           // User-defined name (e.g., "v90", "v97", "1.2.347")
	Path string `json:"path"`           // Full path to the executable
	Icon string `json:"icon,omitempty"` // Optional custom icon path (PNG file)
	Args string `json:"args,omitempty"` // Optional command-line arguments
}

// ConfigWrapper wraps the configuration with version information for migration support
type ConfigWrapper struct {
	Version int                       `json:"version"`
	Data    map[string][]Installation `json:"data"`
}

// Config represents the main configuration structure for MapleStory installations
// It maps regions to their respective installations
type Config map[string][]Installation

// WindowState represents the saved window position, size, and visibility
type WindowState struct {
	X       int  `json:"x"`       // Window X position
	Y       int  `json:"y"`       // Window Y position
	Width   int  `json:"width"`   // Window width
	Height  int  `json:"height"`  // Window height
	Visible bool `json:"visible"` // Window visibility state
}

// SettingsWrapper wraps the settings with version information for migration support
type SettingsWrapper struct {
	Version int      `json:"version"`
	Data    Settings `json:"data"`
}

// Settings represents the application settings stored in settings.json
type Settings struct {
	ConfigPath            string      `json:"configPath"`            // Full path to the config.json file
	Window                WindowState `json:"window"`                // Window state (position and size)
	MinimizeToTrayOnClose bool        `json:"minimizeToTrayOnClose"` // Whether to minimize to tray when closing

	// MinimizeToTray hides the window to the tray when the minimise button is
	// pressed, instead of sending it to the taskbar. Distinct from
	// MinimizeToTrayOnClose, which governs the close button; all four
	// combinations are valid. Defaults to true - see UnmarshalJSON.
	MinimizeToTray bool `json:"minimizeToTray"`

	// DebugConsole opens a console window at startup and sends the log there.
	// Off by default: a production build is linked with -H windowsgui and has
	// no console, which is why a failure inside Wails startup is invisible
	// without this. Editing settings.json by hand is the only way to turn it
	// on, which is deliberate - it is a debugging aid, not a feature.
	DebugConsole bool `json:"debugConsole"`

	// Theme is the user's theme preference: "light", "dark", or "system".
	// Coerced through NormalizeTheme on load, so anything read from here is
	// always one of those three.
	Theme string `json:"theme"`
}

// DefaultSettings returns the default application settings
func DefaultSettings() *Settings {
	return &Settings{
		ConfigPath: "", // Will be set to %APPDATA%/MapleLauncher/config.json at runtime
		Window: WindowState{
			X:       100,
			Y:       100,
			Width:   800,
			Height:  600,
			Visible: false, // Default to hidden since app starts in tray
		},
		MinimizeToTrayOnClose: true,
		MinimizeToTray:        true,
		DebugConsole:          false,
		Theme:                 ThemeLight,
	}
}

// UnmarshalJSON decodes settings with defaults pre-seeded, so a key that is
// absent from settings.json keeps its default instead of collapsing to Go's
// zero value.
//
// This exists for MinimizeToTray specifically (FR-14): it defaults to true, and
// without this hook an existing settings.json written before the field was
// introduced would load as false and then be saved back as false - a plausible
// zero value surviving a missing-key path and reaching disk, which is this
// codebase's characteristic defect.
//
// Both of MigrationManager's decode paths - the versioned wrapper's Data field
// and the legacy flat decode (migration.go:88, :110) - go through this method,
// so neither needs its own default handling and a future third path cannot
// forget it.
//
// Deliberately scoped: the seed contains only MinimizeToTray. Seeding the whole
// of DefaultSettings() would silently change the missing-key behaviour of
// MinimizeToTrayOnClose, Theme, and the window geometry.
//
// Any future field whose default is not its zero value MUST be seeded here.
func (s *Settings) UnmarshalJSON(data []byte) error {
	// A distinct type breaks the recursion; it has identical fields and tags.
	type settingsWire Settings

	wire := settingsWire{MinimizeToTray: true}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}

	*s = Settings(wire)
	return nil
}

// clone returns a deep copy of the configuration, including the installation
// slices. It is what lets ConfigManager hand out a snapshot instead of its live
// map, so a caller cannot read or write shared state outside the manager's lock.
func (c Config) clone() Config {
	copied := make(Config, len(c))
	for region, installations := range c {
		copied[region] = make([]Installation, len(installations))
		copy(copied[region], installations)
	}
	return copied
}

// GetInstallations returns all installations for a given region
func (c Config) GetInstallations(region string) []Installation {
	return c[region]
}

// AddInstallation adds a new installation to the specified region
func (c Config) AddInstallation(region string, installation Installation) {
	c[region] = append(c[region], installation)
}

// RemoveInstallation removes an installation from the specified region by index
func (c Config) RemoveInstallation(region string, index int) {
	if installations, exists := c[region]; exists && index >= 0 && index < len(installations) {
		c[region] = append(installations[:index], installations[index+1:]...)

		// Remove region if no installations remain
		if len(c[region]) == 0 {
			delete(c, region)
		}
	}
}

// UpdateInstallation updates an existing installation in the specified region
func (c Config) UpdateInstallation(region string, index int, installation Installation) {
	if installations, exists := c[region]; exists && index >= 0 && index < len(installations) {
		c[region][index] = installation
	}
}

// GetRegions returns all available regions sorted alphabetically
func (c Config) GetRegions() []string {
	regions := make([]string, 0, len(c))
	for region := range c {
		regions = append(regions, region)
	}

	// Sort regions alphabetically as per requirements
	for i := 0; i < len(regions)-1; i++ {
		for j := i + 1; j < len(regions); j++ {
			if regions[i] > regions[j] {
				regions[i], regions[j] = regions[j], regions[i]
			}
		}
	}

	return regions
}

// RenameRegion renames an existing region
func (c Config) RenameRegion(oldName, newName string) {
	if installations, exists := c[oldName]; exists && newName != "" {
		c[newName] = installations
		delete(c, oldName)
	}
}

// IsSameRegionName reports whether a and b name the same region under this
// config's case-insensitive, trimmed region-name comparison.
func (c Config) IsSameRegionName(a, b string) bool {
	return strings.ToLower(strings.TrimSpace(a)) == strings.ToLower(strings.TrimSpace(b))
}

// ValidateRenameRegion checks that oldName exists and, if newName differs
// from oldName (case-insensitive, trimmed), that newName does not already
// name another region. Returns nil, including when the rename would be a
// same-name no-op; callers should use IsSameRegionName to decide whether to
// skip the mutation.
func (c Config) ValidateRenameRegion(oldName, newName string) error {
	if _, exists := c[oldName]; !exists {
		return fmt.Errorf("region '%s' not found", oldName)
	}

	if c.IsSameRegionName(oldName, newName) {
		return nil
	}

	for existingRegion := range c {
		if c.IsSameRegionName(existingRegion, newName) {
			return fmt.Errorf("region '%s' already exists", newName)
		}
	}

	return nil
}

// ValidateInstallationNameUnique checks that name does not already exist in
// region (case-insensitive, trimmed), ignoring the installation at
// excludeIndex. Pass excludeIndex -1 to check every installation in the
// region, e.g. when adding a new one.
func (c Config) ValidateInstallationNameUnique(region, name string, excludeIndex int) error {
	installations, exists := c[region]
	if !exists {
		return nil
	}

	normalized := strings.ToLower(strings.TrimSpace(name))
	for i, existing := range installations {
		if i == excludeIndex {
			continue
		}
		if strings.ToLower(strings.TrimSpace(existing.Name)) == normalized {
			return fmt.Errorf("installation '%s' already exists in region '%s'", name, region)
		}
	}

	return nil
}

// ValidateReorderIndices checks that fromIndex and toIndex are valid indices
// for a MoveInstallation reorder within region, returning a descriptive
// error if not. It does not itself perform the move - MoveInstallation
// already no-ops on an equal fromIndex/toIndex.
func (c Config) ValidateReorderIndices(region string, fromIndex, toIndex int) error {
	installations, exists := c[region]
	if !exists {
		return fmt.Errorf("region '%s' not found", region)
	}

	if fromIndex < 0 || fromIndex >= len(installations) {
		return fmt.Errorf("fromIndex %d is out of bounds (region '%s' has %d installations)", fromIndex, region, len(installations))
	}

	if toIndex < 0 || toIndex >= len(installations) {
		return fmt.Errorf("toIndex %d is out of bounds (region '%s' has %d installations)", toIndex, region, len(installations))
	}

	return nil
}

// MoveInstallation moves an installation within a region (for drag-and-drop reordering)
func (c Config) MoveInstallation(region string, fromIndex, toIndex int) {
	installations, exists := c[region]
	if !exists {
		return
	}

	if fromIndex < 0 || fromIndex >= len(installations) ||
		toIndex < 0 || toIndex >= len(installations) ||
		fromIndex == toIndex {
		return
	}

	item := installations[fromIndex]

	// Remove the item, which shifts every later entry down by one
	without := make([]Installation, 0, len(installations)-1)
	without = append(without, installations[:fromIndex]...)
	without = append(without, installations[fromIndex+1:]...)

	// Insert at the target index. toIndex is expressed against the final
	// ordering, so it needs no adjustment after the removal.
	result := make([]Installation, 0, len(installations))
	result = append(result, without[:toIndex]...)
	result = append(result, item)
	result = append(result, without[toIndex:]...)

	c[region] = result
}
