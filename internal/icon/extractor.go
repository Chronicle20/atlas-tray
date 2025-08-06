package icon

import (
	"fmt"
	"os"
)

// Extractor handles extracting icons from executables
type Extractor struct{}

// New creates a new icon extractor
func New() *Extractor {
	return &Extractor{}
}

// ExtractFromExecutable extracts an icon from a Windows executable
// Returns the path to the extracted icon file, or an error
func (e *Extractor) ExtractFromExecutable(executablePath string) (string, error) {
	// Verify the executable exists
	if _, err := os.Stat(executablePath); os.IsNotExist(err) {
		return "", fmt.Errorf("executable not found: %s", executablePath)
	}

	// TODO: Implement Windows-specific icon extraction
	// This will require platform-specific code using Windows API
	// For now, return an error indicating it's not implemented
	return "", fmt.Errorf("icon extraction not yet implemented")
}

// ValidateCustomIcon validates that a custom icon file exists and is accessible
func (e *Extractor) ValidateCustomIcon(iconPath string) error {
	if iconPath == "" {
		return nil // Empty path is valid (no custom icon)
	}

	if _, err := os.Stat(iconPath); os.IsNotExist(err) {
		return fmt.Errorf("custom icon file not found: %s", iconPath)
	}

	// TODO: Add validation for file type (PNG, ICO, etc.)
	
	return nil
}

// GetIconPath returns the appropriate icon path for an installation entry
// If customIconPath is provided and valid, it returns that
// Otherwise, it attempts to extract from the executable
// Returns empty string if no icon is available
func (e *Extractor) GetIconPath(executablePath, customIconPath string) (string, error) {
	// First try custom icon if provided
	if customIconPath != "" {
		if err := e.ValidateCustomIcon(customIconPath); err == nil {
			return customIconPath, nil
		}
	}

	// Fall back to extracting from executable
	extractedPath, err := e.ExtractFromExecutable(executablePath)
	if err != nil {
		// If extraction fails, return empty path (no icon available)
		return "", nil
	}

	return extractedPath, nil
}