package icons

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestNewIconExtractor(t *testing.T) {
	cacheDir := filepath.Join(os.TempDir(), "test-icon-cache")
	extractor := NewIconExtractor(cacheDir)

	if extractor == nil {
		t.Fatal("NewIconExtractor returned nil")
	}

	if extractor.cacheDir != cacheDir {
		t.Errorf("Expected cache dir %s, got %s", cacheDir, extractor.cacheDir)
	}
}

func TestGetIcon_CustomIcon(t *testing.T) {
	// Create a temporary cache directory
	cacheDir := filepath.Join(os.TempDir(), "test-icon-cache-custom")
	defer os.RemoveAll(cacheDir)

	extractor := NewIconExtractor(cacheDir)

	// Test with non-existent executable and no custom icon
	result, err := extractor.GetIcon("/non/existent/path.exe", "")
	if err != nil {
		t.Errorf("Expected no error for placeholder icon, got: %v", err)
	}

	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	if result.Icon == nil {
		t.Error("Expected icon image, got nil")
	}

	if result.Size != IconSize32x32 {
		t.Errorf("Expected size %v, got %v", IconSize32x32, result.Size)
	}
}

func TestGetIconPath(t *testing.T) {
	// Create a temporary cache directory
	cacheDir := filepath.Join(os.TempDir(), "test-icon-cache-path")
	defer os.RemoveAll(cacheDir)

	extractor := NewIconExtractor(cacheDir)

	// Test getting icon path for a non-existent executable
	path, err := extractor.GetIconPath("/non/existent/path.exe", "")
	if err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}

	if path == "" {
		t.Error("Expected non-empty path")
	}

	// Verify the cached icon file was created
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Errorf("Expected cached icon file to exist at %s", path)
	}
}

func TestFindBestIcon(t *testing.T) {
	// Create test images of different sizes
	icons := []image.Image{
		image.NewRGBA(image.Rect(0, 0, 16, 16)), // 16x16
		image.NewRGBA(image.Rect(0, 0, 32, 32)), // 32x32
		image.NewRGBA(image.Rect(0, 0, 64, 64)), // 64x64
	}

	// Test finding 32x32 icon
	best := FindBestIcon(icons, IconSize32x32)
	if best == nil {
		t.Fatal("Expected best icon, got nil")
	}

	bounds := best.Bounds()
	if bounds.Dx() != 32 || bounds.Dy() != 32 {
		t.Errorf("Expected 32x32 icon, got %dx%d", bounds.Dx(), bounds.Dy())
	}

	// Test with empty slice
	best = FindBestIcon([]image.Image{}, IconSize32x32)
	if best != nil {
		t.Error("Expected nil for empty icon slice")
	}
}

func TestClearCache(t *testing.T) {
	// Create a temporary cache directory
	cacheDir := filepath.Join(os.TempDir(), "test-icon-cache-clear")
	defer os.RemoveAll(cacheDir)

	extractor := NewIconExtractor(cacheDir)

	// Create a dummy cache file
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal("Failed to create cache dir:", err)
	}

	dummyFile := filepath.Join(cacheDir, "dummy.png")
	if err := os.WriteFile(dummyFile, []byte("dummy"), 0644); err != nil {
		t.Fatal("Failed to create dummy file:", err)
	}

	// Verify file exists
	if _, err := os.Stat(dummyFile); os.IsNotExist(err) {
		t.Fatal("Dummy file should exist")
	}

	// Clear cache
	if err := extractor.ClearCache(); err != nil {
		t.Errorf("Failed to clear cache: %v", err)
	}

	// Verify file no longer exists
	if _, err := os.Stat(dummyFile); !os.IsNotExist(err) {
		t.Error("Dummy file should have been deleted")
	}
}

func TestAbsFunction(t *testing.T) {
	tests := []struct {
		input    int
		expected int
	}{
		{5, 5},
		{-5, 5},
		{0, 0},
		{-100, 100},
		{100, 100},
	}

	for _, test := range tests {
		result := abs(test.input)
		if result != test.expected {
			t.Errorf("abs(%d) = %d, expected %d", test.input, result, test.expected)
		}
	}
}

func TestIconSizes(t *testing.T) {
	// Test predefined icon sizes
	if IconSize16x16.Width != 16 || IconSize16x16.Height != 16 {
		t.Error("IconSize16x16 has incorrect dimensions")
	}

	if IconSize32x32.Width != 32 || IconSize32x32.Height != 32 {
		t.Error("IconSize32x32 has incorrect dimensions")
	}

	if IconSize48x48.Width != 48 || IconSize48x48.Height != 48 {
		t.Error("IconSize48x48 has incorrect dimensions")
	}

	if IconSize64x64.Width != 64 || IconSize64x64.Height != 64 {
		t.Error("IconSize64x64 has incorrect dimensions")
	}

	if IconSize128x128.Width != 128 || IconSize128x128.Height != 128 {
		t.Error("IconSize128x128 has incorrect dimensions")
	}
}
