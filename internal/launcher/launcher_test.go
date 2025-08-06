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