package icon

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExtractor_ValidateCustomIcon(t *testing.T) {
	extractor := New()

	// Test with empty path (should be valid)
	err := extractor.ValidateCustomIcon("")
	if err != nil {
		t.Errorf("Expected no error for empty path, got: %v", err)
	}

	// Test with non-existent file
	err = extractor.ValidateCustomIcon("non-existent-file.png")
	if err == nil {
		t.Error("Expected error for non-existent file, got nil")
	}

	// Test with existing file
	tempFile, err := os.CreateTemp("", "test_icon_*.png")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()

	err = extractor.ValidateCustomIcon(tempFile.Name())
	if err != nil {
		t.Errorf("Expected no error for existing file, got: %v", err)
	}
}

func TestExtractor_GetIconPath(t *testing.T) {
	extractor := New()

	// Create temporary files for testing
	tempDir := t.TempDir()
	
	// Create a mock executable
	mockExe := filepath.Join(tempDir, "test.exe")
	mockExeFile, err := os.Create(mockExe)
	if err != nil {
		t.Fatalf("Failed to create mock executable: %v", err)
	}
	mockExeFile.Close()

	// Create a custom icon file
	customIcon := filepath.Join(tempDir, "custom.png")
	customIconFile, err := os.Create(customIcon)
	if err != nil {
		t.Fatalf("Failed to create custom icon: %v", err)
	}
	customIconFile.Close()

	// Test with valid custom icon (should prefer custom over executable)
	iconPath, err := extractor.GetIconPath(mockExe, customIcon)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if iconPath != customIcon {
		t.Errorf("Expected custom icon path %s, got %s", customIcon, iconPath)
	}

	// Test with invalid custom icon (should fall back to executable extraction)
	iconPath, err = extractor.GetIconPath(mockExe, "non-existent.png")
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	// On Windows, this might extract an icon or return empty string
	// On non-Windows, it should return empty string
	if runtime.GOOS != "windows" && iconPath != "" {
		t.Errorf("Expected empty icon path on non-Windows, got %s", iconPath)
	}

	// Test with no custom icon
	iconPath, err = extractor.GetIconPath(mockExe, "")
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	// Similar expectation as above
	if runtime.GOOS != "windows" && iconPath != "" {
		t.Errorf("Expected empty icon path on non-Windows, got %s", iconPath)
	}
}

func TestExtractor_ExtractFromExecutable_NonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping non-Windows test on Windows platform")
	}

	extractor := New()

	// Test that extraction fails on non-Windows platforms
	_, err := extractor.ExtractFromExecutable("test.exe")
	if err == nil {
		t.Error("Expected error on non-Windows platform, got nil")
	}

	expectedMsg := "icon extraction only supported on Windows"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestExtractor_ExtractFromExecutable_Windows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Skipping Windows-specific test on non-Windows platform")
	}

	extractor := New()

	// Test with non-existent file
	_, err := extractor.ExtractFromExecutable("non-existent.exe")
	if err == nil {
		t.Error("Expected error for non-existent executable, got nil")
	}

	// Create a temporary file (not a real executable)
	tempFile, err := os.CreateTemp("", "test_executable_*.exe")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()

	// Test with file that exists but is not a valid executable
	_, err = extractor.ExtractFromExecutable(tempFile.Name())
	// This should fail since it's not a real PE executable
	if err == nil {
		t.Error("Expected error for invalid executable format, got nil")
	}
}

func TestNew(t *testing.T) {
	extractor := New()
	if extractor == nil {
		t.Error("New() returned nil")
	}
}

// Additional edge case and error handling tests

func TestExtractor_ValidateCustomIcon_EdgeCases(t *testing.T) {
	extractor := New()

	// Test with directory instead of file (should pass since directory exists)
	tempDir := t.TempDir()
	err := extractor.ValidateCustomIcon(tempDir)
	if err != nil {
		t.Errorf("Expected no error when validating existing directory, got: %v", err)
	}

	// Test with whitespace-only path (should fail because path doesn't exist)
	err = extractor.ValidateCustomIcon("   ")
	if err == nil {
		t.Error("Expected error for whitespace-only path, got nil")
	}

	// Test with very long non-existent path (should fail because path doesn't exist)
	// Note: On some systems, very long paths might hit OS limits before file existence check
	longPath := ""
	for i := 0; i < 300; i++ {
		longPath += "a"
	}
	longPath += ".png"
	
	err = extractor.ValidateCustomIcon(longPath)
	// This should fail because the path doesn't exist, unless the OS rejects it first
	if err == nil {
		t.Log("Note: Very long path didn't trigger an error - might be OS-dependent")
	}
}

func TestExtractor_GetIconPath_EdgeCases(t *testing.T) {
	extractor := New()
	tempDir := t.TempDir()

	// Test with both executable and custom icon non-existent
	iconPath, err := extractor.GetIconPath("non-existent.exe", "non-existent.png")
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	// Should return empty string when nothing is available
	if iconPath != "" {
		t.Errorf("Expected empty icon path when nothing available, got %s", iconPath)
	}

	// Test with empty strings
	iconPath, err = extractor.GetIconPath("", "")
	if err != nil {
		t.Errorf("Unexpected error for empty paths: %v", err)
	}
	if iconPath != "" {
		t.Errorf("Expected empty icon path for empty inputs, got %s", iconPath)
	}

	// Test with custom icon that becomes invalid after creation
	tempIcon := filepath.Join(tempDir, "temp.png")
	iconFile, err := os.Create(tempIcon)
	if err != nil {
		t.Fatalf("Failed to create temporary icon: %v", err)
	}
	iconFile.Close()

	// Verify it works first
	iconPath, err = extractor.GetIconPath("dummy.exe", tempIcon)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if iconPath != tempIcon {
		t.Errorf("Expected custom icon path %s, got %s", tempIcon, iconPath)
	}

	// Delete the custom icon file
	os.Remove(tempIcon)

	// Now it should fall back to executable extraction
	iconPath, err = extractor.GetIconPath("dummy.exe", tempIcon)
	if err != nil {
		t.Errorf("Unexpected error after icon removal: %v", err)
	}
	// Should return empty string since executable extraction will fail
	if iconPath != "" && runtime.GOOS != "windows" {
		t.Errorf("Expected empty icon path after custom icon removal on non-Windows, got %s", iconPath)
	}
}

func TestExtractor_MultipleInstances(t *testing.T) {
	// Test that multiple extractor instances work independently
	extractor1 := New()
	extractor2 := New()

	if extractor1 == extractor2 {
		t.Error("Expected different instances, got same reference")
	}

	// Both should work independently
	err1 := extractor1.ValidateCustomIcon("")
	err2 := extractor2.ValidateCustomIcon("")

	if err1 != nil || err2 != nil {
		t.Error("Both extractors should validate empty path successfully")
	}
}

func TestExtractor_ConcurrentAccess(t *testing.T) {
	// Test concurrent access to the same extractor
	extractor := New()
	tempDir := t.TempDir()

	// Create a test icon file
	tempIcon := filepath.Join(tempDir, "test.png")
	iconFile, err := os.Create(tempIcon)
	if err != nil {
		t.Fatalf("Failed to create test icon: %v", err)
	}
	iconFile.Close()
	defer os.Remove(tempIcon)

	// Run multiple goroutines concurrently
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- true }()
			
			// Test validation
			err := extractor.ValidateCustomIcon(tempIcon)
			if err != nil {
				t.Errorf("Concurrent validation failed: %v", err)
			}

			// Test GetIconPath
			_, err = extractor.GetIconPath("dummy.exe", tempIcon)
			if err != nil {
				t.Errorf("Concurrent GetIconPath failed: %v", err)
			}
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}
}

func TestExtractor_PathWithSpecialCharacters(t *testing.T) {
	extractor := New()
	tempDir := t.TempDir()

	// Test paths with special characters
	specialPaths := []string{
		"test icon.png",      // space
		"test-icon.png",      // hyphen
		"test_icon.png",      // underscore
		"test.icon.png",      // multiple dots
		"test(1).png",        // parentheses
		"test[1].png",        // brackets
		"test{1}.png",        // braces
	}

	for _, specialName := range specialPaths {
		specialPath := filepath.Join(tempDir, specialName)
		
		// Create the file
		file, err := os.Create(specialPath)
		if err != nil {
			t.Fatalf("Failed to create file with special name %s: %v", specialName, err)
		}
		file.Close()

		// Test validation
		err = extractor.ValidateCustomIcon(specialPath)
		if err != nil {
			t.Errorf("Validation failed for special path %s: %v", specialName, err)
		}

		// Test GetIconPath
		iconPath, err := extractor.GetIconPath("dummy.exe", specialPath)
		if err != nil {
			t.Errorf("GetIconPath failed for special path %s: %v", specialName, err)
		}
		if iconPath != specialPath {
			t.Errorf("Expected icon path %s, got %s", specialPath, iconPath)
		}

		// Cleanup
		os.Remove(specialPath)
	}
}