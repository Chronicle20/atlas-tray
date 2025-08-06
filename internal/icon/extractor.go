package icon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	// Only support Windows
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("icon extraction only supported on Windows")
	}

	return e.extractFromExecutableWindows(executablePath)
}

// ValidateCustomIcon validates that a custom icon file exists and is accessible
func (e *Extractor) ValidateCustomIcon(iconPath string) error {
	if iconPath == "" {
		return nil // Empty path is valid (no custom icon)
	}

	fileInfo, err := os.Stat(iconPath)
	if os.IsNotExist(err) {
		return fmt.Errorf("custom icon file not found: %s", iconPath)
	}
	if err != nil {
		return fmt.Errorf("error accessing icon file: %v", err)
	}

	// If it's a directory, that's not valid for an icon
	if fileInfo.IsDir() {
		return fmt.Errorf("icon path is a directory, not a file: %s", iconPath)
	}

	// Validate file type (PNG, ICO, etc.)
	ext := strings.ToLower(filepath.Ext(iconPath))
	allowedExtensions := []string{".png", ".ico", ".bmp", ".jpg", ".jpeg"}

	validExtension := false
	for _, allowed := range allowedExtensions {
		if ext == allowed {
			validExtension = true
			break
		}
	}

	if !validExtension {
		return fmt.Errorf("unsupported icon file format: %s (supported: %s)", ext, strings.Join(allowedExtensions, ", "))
	}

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
