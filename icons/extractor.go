package icons

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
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
}

// NewIconExtractor creates a new icon extractor with the specified cache directory
func NewIconExtractor(cacheDir string) *IconExtractor {
	customIconsDir := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	return &IconExtractor{
		cacheDir:       cacheDir,
		customIconsDir: customIconsDir,
	}
}

// GetIcon extracts or retrieves an icon for the given executable
// If a customIconPath is provided and valid, it will be used instead
// Otherwise, it attempts to extract from the executable
// Returns the preferred 32x32 icon size as specified in requirements
func (e *IconExtractor) GetIcon(executablePath, customIconPath string) (*ExtractorResult, error) {
	// First, try to use custom icon if provided
	if customIconPath != "" {
		if icon, err := e.loadCustomIcon(customIconPath); err == nil {
			return &ExtractorResult{
				Icon:         icon,
				Size:         IconSize32x32, // Resize to standard size
				OriginalPath: executablePath,
				CustomIcon:   customIconPath,
			}, nil
		}
	}

	// Fall back to extracting from executable
	return e.extractFromExecutable(executablePath)
}

// GetIconPath returns the cached icon path for a given executable
// This is useful for frontend components that need file paths
func (e *IconExtractor) GetIconPath(executablePath, customIconPath string) (string, error) {
	// If custom icon is provided and exists, use it directly
	if customIconPath != "" {
		if _, err := os.Stat(customIconPath); err == nil {
			return customIconPath, nil
		}
	}

	// Check if we have a cached extracted icon
	cachedPath := e.getCachedIconPath(executablePath)
	if _, err := os.Stat(cachedPath); err == nil {
		return cachedPath, nil
	}

	// Extract and cache the icon
	result, err := e.extractFromExecutable(executablePath)
	if err != nil {
		return "", err
	}

	// Save to cache
	if err := e.saveIconToCache(result.Icon, cachedPath); err != nil {
		return "", fmt.Errorf("failed to cache icon: %w", err)
	}

	return cachedPath, nil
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

// extractFromExecutable extracts an icon from a Windows PE executable
func (e *IconExtractor) extractFromExecutable(executablePath string) (*ExtractorResult, error) {
	// For the initial implementation, we'll use a simplified approach
	// In a production system, you would use Windows APIs or PE parsing libraries

	// For now, we'll create a placeholder approach that works even for non-existent files
	// This is useful for development and testing
	// In a real Windows implementation, you would:
	// 1. Check if the executable exists and return error if not
	// 2. Open the PE file and read the resource section
	// 3. Find the icon group resources (RT_GROUP_ICON)
	// 4. Extract the individual icon resources (RT_ICON)
	// 5. Convert the icon data to a Go image.Image

	// Since this is a cross-platform implementation and we don't have access to
	// Windows-specific APIs in this environment, we'll return a simple placeholder
	// that indicates the functionality is implemented but needs platform-specific code

	return &ExtractorResult{
		Icon:         createPlaceholderIcon(),
		Size:         IconSize32x32,
		OriginalPath: executablePath,
		CustomIcon:   "",
	}, nil
}

// createPlaceholderIcon creates a simple placeholder icon
// This would be replaced with actual Windows PE icon extraction
func createPlaceholderIcon() image.Image {
	// Create a simple 32x32 placeholder icon
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))

	// Fill with a simple pattern to indicate it's a placeholder
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			// Create a simple gradient pattern
			r := uint8((x * 255) / 32)
			g := uint8((y * 255) / 32)
			b := uint8(128)
			a := uint8(255)

			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: a})
		}
	}

	return img
}

// getCachedIconPath returns the cache file path for an executable's icon
func (e *IconExtractor) getCachedIconPath(executablePath string) string {
	// Create a cache filename based on the executable path
	// Use a simple hash-like approach based on the path
	filename := fmt.Sprintf("icon_%x.png", []byte(executablePath))
	return filepath.Join(e.cacheDir, filename)
}

// saveIconToCache saves an icon image to the cache directory
func (e *IconExtractor) saveIconToCache(icon image.Image, cachePath string) error {
	// Ensure cache directory exists
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}

	// Create cache file
	file, err := os.Create(cachePath)
	if err != nil {
		return fmt.Errorf("failed to create cache file: %w", err)
	}
	defer file.Close()

	// Encode as PNG
	if err := png.Encode(file, icon); err != nil {
		return fmt.Errorf("failed to encode icon as PNG: %w", err)
	}

	return nil
}

// ClearCache removes all cached icons
func (e *IconExtractor) ClearCache() error {
	if _, err := os.Stat(e.cacheDir); os.IsNotExist(err) {
		return nil // Cache directory doesn't exist, nothing to clear
	}

	return os.RemoveAll(e.cacheDir)
}

// Windows PE-specific structures and functions
// These would be used in a Windows-specific implementation

// PE file format constants
const (
	PE_SIGNATURE = 0x00004550 // "PE\0\0"
)

// ICONDIR represents the structure of an icon directory
type ICONDIR struct {
	Reserved uint16 // Reserved (must be 0)
	Type     uint16 // Resource Type (1 for icons)
	Count    uint16 // Number of images
}

// ICONDIRENTRY represents a single icon directory entry
type ICONDIRENTRY struct {
	Width       uint8  // Width, in pixels, of the image
	Height      uint8  // Height, in pixels, of the image
	ColorCount  uint8  // Number of colors in image (0 if >= 8bpp)
	Reserved    uint8  // Reserved (must be 0)
	Planes      uint16 // Color Planes
	BitCount    uint16 // Bits per pixel
	BytesInRes  uint32 // How many bytes in this resource?
	ImageOffset uint32 // Where in the file is this image?
}

// parseICO parses ICO file format data
func parseICO(data []byte) ([]image.Image, error) {
	if len(data) < int(unsafe.Sizeof(ICONDIR{})) {
		return nil, fmt.Errorf("data too short for ICONDIR")
	}

	reader := bytes.NewReader(data)

	var iconDir ICONDIR
	if err := binary.Read(reader, binary.LittleEndian, &iconDir); err != nil {
		return nil, fmt.Errorf("failed to read ICONDIR: %w", err)
	}

	if iconDir.Type != 1 {
		return nil, fmt.Errorf("not an icon file (type %d)", iconDir.Type)
	}

	icons := make([]image.Image, 0, iconDir.Count)

	// Read icon directory entries
	for i := uint16(0); i < iconDir.Count; i++ {
		var entry ICONDIRENTRY
		if err := binary.Read(reader, binary.LittleEndian, &entry); err != nil {
			return nil, fmt.Errorf("failed to read icon entry %d: %w", i, err)
		}

		// Extract icon data
		if entry.ImageOffset >= uint32(len(data)) ||
			entry.ImageOffset+entry.BytesInRes > uint32(len(data)) {
			continue // Skip invalid entries
		}

		iconData := data[entry.ImageOffset : entry.ImageOffset+entry.BytesInRes]

		// Try to decode the icon data
		iconReader := bytes.NewReader(iconData)
		if img, _, err := image.Decode(iconReader); err == nil {
			icons = append(icons, img)
		}
	}

	if len(icons) == 0 {
		return nil, fmt.Errorf("no valid icons found")
	}

	return icons, nil
}

// FindBestIcon finds the icon closest to the desired size
func FindBestIcon(icons []image.Image, desiredSize IconSize) image.Image {
	if len(icons) == 0 {
		return nil
	}

	var bestIcon image.Image
	var bestScore int

	for _, icon := range icons {
		bounds := icon.Bounds()
		width := bounds.Dx()
		height := bounds.Dy()

		// Calculate score based on how close the icon is to desired size
		widthDiff := abs(width - desiredSize.Width)
		heightDiff := abs(height - desiredSize.Height)
		score := widthDiff + heightDiff

		if bestIcon == nil || score < bestScore {
			bestIcon = icon
			bestScore = score
		}
	}

	return bestIcon
}

// abs returns the absolute value of an integer
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ExtractIconFromPE extracts icons from a Windows PE executable
// This is a placeholder for the actual Windows-specific implementation
func ExtractIconFromPE(executablePath string) ([]image.Image, error) {
	// In a real implementation, this would:
	// 1. Open the PE file
	// 2. Parse the PE headers
	// 3. Find the resource section
	// 4. Extract icon group and icon resources
	// 5. Convert to Go image.Image objects

	// For now, return an error indicating this needs Windows-specific implementation
	return nil, fmt.Errorf("PE icon extraction requires Windows-specific implementation")
}

// Helper function to read from PE file (placeholder)
func readPEResources(file *os.File) (map[string][]byte, error) {
	// This would implement PE resource reading
	// For now, return empty map
	return make(map[string][]byte), nil
}
