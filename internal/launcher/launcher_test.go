package launcher

import (
	"os"
	"testing"
)

func TestLauncher_Launch_NonExistentExecutable(t *testing.T) {
	launcher := New()
	
	// Test with non-existent executable
	err := launcher.Launch("non-existent.exe", "")
	if err == nil {
		t.Error("Expected error for non-existent executable, got nil")
	}
	
	expectedMsg := "executable not found: non-existent.exe"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestLauncher_Launch_ValidExecutable(t *testing.T) {
	launcher := New()
	
	// Create a temporary test file
	tempFile, err := os.CreateTemp("", "test_executable_*.exe")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()
	
	// Make it executable (for Windows this step isn't necessary, but good practice)
	err = tempFile.Chmod(0755)
	if err != nil {
		t.Fatalf("Failed to make file executable: %v", err)
	}
	
	// Test launching the file (this will likely fail since it's not a real executable,
	// but it should pass the existence check)
	err = launcher.Launch(tempFile.Name(), "")
	// We expect this to fail since it's not a real executable, but not with "file not found"
	if err != nil && err.Error() == "executable not found: "+tempFile.Name() {
		t.Errorf("File existence check failed when file exists: %v", err)
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"", []string{}},
		{"-windowed", []string{"-windowed"}},
		{"-windowed -debug", []string{"-windowed", "-debug"}},
		{"--config=test.cfg -port 8080", []string{"--config=test.cfg", "-port", "8080"}},
	}
	
	for _, test := range tests {
		result := parseArgs(test.input)
		if len(result) != len(test.expected) {
			t.Errorf("For input '%s': expected %d args, got %d", test.input, len(test.expected), len(result))
			continue
		}
		
		for i, expected := range test.expected {
			if result[i] != expected {
				t.Errorf("For input '%s': expected arg %d to be '%s', got '%s'", test.input, i, expected, result[i])
			}
		}
	}
}

func TestGetExecutableDir(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"C:\\Games\\MapleStory\\MapleStory.exe", "C:\\Games\\MapleStory"},
		{"/home/user/games/maplestory", "/home/user/games"},
		{"simple.exe", "."},
		{"", "."},
	}
	
	for _, test := range tests {
		result := getExecutableDir(test.input)
		if result != test.expected {
			t.Errorf("For input '%s': expected '%s', got '%s'", test.input, test.expected, result)
		}
	}
}

// Additional edge case and error handling tests

func TestLauncher_Launch_EmptyPath(t *testing.T) {
	launcher := New()
	
	// Test with empty executable path
	err := launcher.Launch("", "")
	if err == nil {
		t.Error("Expected error for empty executable path, got nil")
	}
}

func TestLauncher_Launch_WithArguments(t *testing.T) {
	launcher := New()
	
	// Create a temporary test file
	tempFile, err := os.CreateTemp("", "test_executable_*.exe")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	defer tempFile.Close()
	
	// Test with various argument combinations
	testArgs := []string{
		"",
		"-windowed",
		"-windowed -debug",
		"--config=test.cfg -port 8080",
		"-flag=\"quoted value\"",
	}
	
	for _, args := range testArgs {
		// This will likely fail since it's not a real executable,
		// but it should pass argument parsing and file existence checks
		err = launcher.Launch(tempFile.Name(), args)
		// We don't expect success, just that it doesn't panic or fail on argument parsing
		if err != nil && err.Error() == "executable not found: "+tempFile.Name() {
			t.Errorf("File existence check failed when file exists for args '%s': %v", args, err)
		}
	}
}

func TestParseArgs_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "Empty string",
			input:    "",
			expected: []string{},
		},
		{
			name:     "Only spaces",
			input:    "   ",
			expected: []string{},
		},
		{
			name:     "Multiple spaces between args",
			input:    "-flag1    -flag2",
			expected: []string{"-flag1", "-flag2"},
		},
		{
			name:     "Leading and trailing spaces",
			input:    "  -flag1 -flag2  ",
			expected: []string{"-flag1", "-flag2"},
		},
		{
			name:     "Special characters",
			input:    "-config=file.cfg -port=8080",
			expected: []string{"-config=file.cfg", "-port=8080"},
		},
		{
			name:     "Single character flags",
			input:    "-w -d -f",
			expected: []string{"-w", "-d", "-f"},
		},
	}
	
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := parseArgs(test.input)
			if len(result) != len(test.expected) {
				t.Errorf("Expected %d args, got %d", len(test.expected), len(result))
				return
			}
			
			for i, expected := range test.expected {
				if result[i] != expected {
					t.Errorf("Expected arg %d to be '%s', got '%s'", i, expected, result[i])
				}
			}
		})
	}
}

func TestGetExecutableDir_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Root directory Windows",
			input:    "C:\\file.exe",
			expected: "C:",
		},
		{
			name:     "Root directory Unix",
			input:    "/file",
			expected: "",
		},
		{
			name:     "Current directory implied",
			input:    "file.exe",
			expected: ".",
		},
		{
			name:     "Nested directories",
			input:    "a/b/c/d/file.exe",
			expected: "a/b/c/d",
		},
		{
			name:     "Directory with spaces",
			input:    "Program Files/MapleStory/file.exe",
			expected: "Program Files/MapleStory",
		},
		{
			name:     "Mixed separators (Windows style)",
			input:    "C:\\Program Files/MapleStory\\file.exe",
			expected: "C:\\Program Files/MapleStory",
		},
	}
	
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := getExecutableDir(test.input)
			if result != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, result)
			}
		})
	}
}

func TestLauncher_Launch_DirectoryInsteadOfFile(t *testing.T) {
	launcher := New()
	
	// Create a temporary directory
	tempDir := t.TempDir()
	
	// Test with directory path instead of file
	err := launcher.Launch(tempDir, "")
	if err == nil {
		t.Error("Expected error when trying to launch a directory, got nil")
	}
}