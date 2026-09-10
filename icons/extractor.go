package icons

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// IconSize represents the dimensions of an icon
type IconSize struct {
	Width  int
	Height int
}

// Standard icon sizes
var (
	IconSize16x16   = IconSize{Width: 16, Height: 16}
	IconSize32x32   = IconSize{Width: 32, Height: 32}
	IconSize48x48   = IconSize{Width: 48, Height: 48}
	IconSize64x64   = IconSize{Width: 64, Height: 64}
	IconSize128x128 = IconSize{Width: 128, Height: 128}
)

// ExtractorResult represents the result of icon extraction
type ExtractorResult struct {
	Icon         image.Image // The extracted icon image
	Size         IconSize    // The size of the icon
	OriginalPath string      // Path to the original executable
	CustomIcon   string      // Path to custom icon if used instead
}

// IconExtractor handles icon extraction from Windows executables
type IconExtractor struct {
	cacheDir       string // Directory to cache extracted icons
	customIconsDir string // Directory to store custom uploaded icons

	// extract is the platform seam: on Windows it reads the icon out of the
	// PE via win32, elsewhere it returns an error. It is a field rather than a
	// direct call so that the platform-neutral logic above it — precedence,
	// scaling, caching — is testable on a machine that has no win32.
	extract func(string) (image.Image, error)
}

// NewIconExtractor creates a new icon extractor with the specified cache directory
func NewIconExtractor(cacheDir string) *IconExtractor {
	customIconsDir := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	return &IconExtractor{
		cacheDir:       cacheDir,
		customIconsDir: customIconsDir,
		extract:        extractIconImage,
	}
}

// GetIcon returns the 32x32 icon for an installation.
//
// Precedence is fixed: a configured custom icon always wins. If it is
// configured but cannot be loaded, that is an error naming the path — falling
// back to the executable's icon would make a broken custom-icon config
// indistinguishable from a working one.
func (e *IconExtractor) GetIcon(executablePath, customIconPath string) (*ExtractorResult, error) {
	if customIconPath != "" {
		icon, err := e.loadCustomIcon(customIconPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load custom icon %q: %w", customIconPath, err)
		}
		return &ExtractorResult{
			Icon:         ScaleToFit(icon, IconSize32x32.Width),
			Size:         IconSize32x32,
			OriginalPath: executablePath,
			CustomIcon:   customIconPath,
		}, nil
	}

	return e.extractFromExecutable(executablePath)
}

// loadCustomIcon loads a custom icon from a file path
func (e *IconExtractor) loadCustomIcon(iconPath string) (image.Image, error) {
	file, err := os.Open(iconPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open custom icon: %w", err)
	}
	defer file.Close()

	// Try to decode as PNG first
	if filepath.Ext(iconPath) == ".png" {
		img, err := png.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode PNG icon: %w", err)
		}
		return img, nil
	}

	// Try generic image decode for other formats
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	return img, nil
}

// SaveCustomIcon saves an uploaded PNG icon to the custom icons directory
// Returns the path where the icon was saved
func (e *IconExtractor) SaveCustomIcon(iconData []byte, filename string) (string, error) {
	// Ensure custom icons directory exists
	if err := os.MkdirAll(e.customIconsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create custom icons directory: %w", err)
	}

	// Ensure filename has .png extension
	if !strings.HasSuffix(strings.ToLower(filename), ".png") {
		filename += ".png"
	}

	// Create the full path
	iconPath := filepath.Join(e.customIconsDir, filename)

	// Create the file
	file, err := os.Create(iconPath)
	if err != nil {
		return "", fmt.Errorf("failed to create custom icon file: %w", err)
	}
	defer file.Close()

	// Write the icon data
	if _, err := file.Write(iconData); err != nil {
		return "", fmt.Errorf("failed to write custom icon data: %w", err)
	}

	return iconPath, nil
}

// ValidateCustomIcon checks if the provided data is a valid PNG image
func (e *IconExtractor) ValidateCustomIcon(iconData []byte) error {
	// Try to decode the image data
	reader := bytes.NewReader(iconData)
	_, _, err := image.Decode(reader)
	if err != nil {
		return fmt.Errorf("invalid image data: %w", err)
	}

	// Check if it's specifically a PNG by looking at the header
	if len(iconData) < 8 || !bytes.Equal(iconData[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return fmt.Errorf("image must be in PNG format")
	}

	return nil
}

// DeleteCustomIcon removes a custom icon from storage
func (e *IconExtractor) DeleteCustomIcon(iconPath string) error {
	// Only allow deletion of files within the custom icons directory
	if !strings.HasPrefix(iconPath, e.customIconsDir) {
		return fmt.Errorf("can only delete icons from custom icons directory")
	}

	if _, err := os.Stat(iconPath); os.IsNotExist(err) {
		return nil // File doesn't exist, nothing to delete
	}

	return os.Remove(iconPath)
}

// GetCustomIconsDir returns the directory where custom icons are stored
func (e *IconExtractor) GetCustomIconsDir() string {
	return e.customIconsDir
}

// extractFromExecutable reads the icon embedded in an executable and scales it
// to 32x32. It returns an error, and no image, when the executable is missing
// or unreadable, when it carries no icon, or when the platform has no
// extraction implementation. No substitute image is ever produced.
func (e *IconExtractor) extractFromExecutable(executablePath string) (*ExtractorResult, error) {
	if e.extract == nil {
		panic("icons: IconExtractor.extract is nil; construct with NewIconExtractor")
	}

	if _, err := os.Stat(executablePath); err != nil {
		return nil, fmt.Errorf("cannot read executable %q: %w", executablePath, err)
	}

	icon, err := e.extract(executablePath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract icon from %q: %w", executablePath, err)
	}

	return &ExtractorResult{
		Icon:         ScaleToFit(icon, IconSize32x32.Width),
		Size:         IconSize32x32,
		OriginalPath: executablePath,
		CustomIcon:   "",
	}, nil
}

// ClearCache removes all cached icons
func (e *IconExtractor) ClearCache() error {
	if _, err := os.Stat(e.cacheDir); os.IsNotExist(err) {
		return nil // Cache directory doesn't exist, nothing to clear
	}

	return os.RemoveAll(e.cacheDir)
}
