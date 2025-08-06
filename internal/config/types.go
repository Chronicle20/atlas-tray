package config

// Settings represents the application settings stored in settings.json
type Settings struct {
	ConfigPath           string        `json:"configPath"`
	Window               WindowState   `json:"window"`
	MinimizeToTrayOnClose bool         `json:"minimizeToTrayOnClose"`
}

// WindowState represents the saved window position and size
type WindowState struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// InstallationEntry represents a single MapleStory installation
type InstallationEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Icon string `json:"icon,omitempty"`
	Args string `json:"args,omitempty"`
}

// Config represents the main configuration file with regions and their installations
type Config map[string][]InstallationEntry