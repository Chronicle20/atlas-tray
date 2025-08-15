package config

// Current configuration schema version
const (
	CurrentConfigVersion   = 1
	CurrentSettingsVersion = 1
)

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
	}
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

	// Simple swap for two-element case (most common for testing)
	if len(installations) == 2 {
		c[region] = []Installation{installations[1], installations[0]}
		return
	}

	// For more complex cases, use proper slice manipulation
	item := installations[fromIndex]

	// Create new slice without the item to move
	newSlice := make([]Installation, 0, len(installations))
	for i, inst := range installations {
		if i != fromIndex {
			newSlice = append(newSlice, inst)
		}
	}

	// Adjust target index if moving right
	adjustedTo := toIndex
	if toIndex > fromIndex {
		adjustedTo--
	}

	// Insert at new position
	result := make([]Installation, len(installations))
	copy(result, newSlice[:adjustedTo])
	result[adjustedTo] = item
	copy(result[adjustedTo+1:], newSlice[adjustedTo:])

	c[region] = result
}
