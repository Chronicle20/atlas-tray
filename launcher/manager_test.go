package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"changeme/config"
)

func TestNewInstallationManager(t *testing.T) {
	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{
			Name: "Test Game",
			Path: "C:\\test\\game.exe",
			Args: "-windowed",
		},
	}

	manager := NewInstallationManager(testConfig)

	if manager == nil {
		t.Fatal("Expected non-nil installation manager")
	}

	if len(manager.config) != 1 {
		t.Errorf("Expected 1 region in config, got %d", len(manager.config))
	}

	if len(manager.processes) != 0 {
		t.Errorf("Expected 0 processes initially, got %d", len(manager.processes))
	}
}

func TestUpdateConfig(t *testing.T) {
	initialConfig := make(config.Config)
	initialConfig["NA"] = []config.Installation{
		{Name: "Initial Game", Path: "C:\\test\\initial.exe"},
	}

	manager := NewInstallationManager(initialConfig)

	// Update with new config
	newConfig := make(config.Config)
	newConfig["NA"] = []config.Installation{
		{Name: "Updated Game", Path: "C:\\test\\updated.exe"},
	}
	newConfig["KMS"] = []config.Installation{
		{Name: "Korean Game", Path: "C:\\test\\korean.exe"},
	}

	manager.UpdateConfig(newConfig)

	regions := manager.GetRegions()
	if len(regions) != 2 {
		t.Errorf("Expected 2 regions after update, got %d", len(regions))
	}

	naInstallations := manager.GetInstallations("NA")
	if len(naInstallations) != 1 || naInstallations[0].Name != "Updated Game" {
		t.Error("Expected updated NA installation")
	}

	kmsInstallations := manager.GetInstallations("KMS")
	if len(kmsInstallations) != 1 || kmsInstallations[0].Name != "Korean Game" {
		t.Error("Expected new KMS installation")
	}
}

func TestValidateInstallation(t *testing.T) {
	// Create a temporary executable file for testing
	tempDir := t.TempDir()
	tempExe := filepath.Join(tempDir, "test.exe")

	// Create the temp file
	file, err := os.Create(tempExe)
	if err != nil {
		t.Fatal("Failed to create temp executable:", err)
	}
	file.Close()

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{
			Name: "Valid Game",
			Path: tempExe,
		},
		{
			Name: "Invalid Game",
			Path: "C:\\nonexistent\\game.exe",
		},
	}

	manager := NewInstallationManager(testConfig)

	// Test valid installation
	err = manager.ValidateInstallation("NA", 0)
	if err != nil {
		t.Errorf("Expected valid installation to pass validation, got error: %v", err)
	}

	// Test invalid installation (nonexistent file)
	err = manager.ValidateInstallation("NA", 1)
	if err == nil {
		t.Error("Expected invalid installation to fail validation")
	}

	// Test nonexistent region
	err = manager.ValidateInstallation("NONEXISTENT", 0)
	if err == nil {
		t.Error("Expected nonexistent region to fail validation")
	}

	// Test out of range index
	err = manager.ValidateInstallation("NA", 5)
	if err == nil {
		t.Error("Expected out of range index to fail validation")
	}
}

func TestLaunchInstallationValidation(t *testing.T) {
	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{
			Name: "Nonexistent Game",
			Path: "C:\\nonexistent\\game.exe",
		},
	}

	manager := NewInstallationManager(testConfig)

	// Test launching nonexistent executable
	_, err := manager.LaunchInstallation("NA", 0)
	if err == nil {
		t.Error("Expected error when launching nonexistent executable")
	}

	// Test launching from nonexistent region
	_, err = manager.LaunchInstallation("NONEXISTENT", 0)
	if err == nil {
		t.Error("Expected error when launching from nonexistent region")
	}

	// Test launching with out of range index
	_, err = manager.LaunchInstallation("NA", 5)
	if err == nil {
		t.Error("Expected error when launching with out of range index")
	}
}

func TestProcessTracking(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Initially should have no processes
	running := manager.GetRunningProcesses()
	if len(running) != 0 {
		t.Errorf("Expected 0 running processes initially, got %d", len(running))
	}

	all := manager.GetAllProcesses()
	if len(all) != 0 {
		t.Errorf("Expected 0 total processes initially, got %d", len(all))
	}
}

func TestCleanupCompletedProcesses(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Manually add some test processes
	manager.processes["test1"] = &Process{
		ID:     "test1",
		Status: ProcessStatusRunning,
	}
	manager.processes["test2"] = &Process{
		ID:     "test2",
		Status: ProcessStatusStopped,
	}
	manager.processes["test3"] = &Process{
		ID:     "test3",
		Status: ProcessStatusFailed,
	}

	// Before cleanup
	if len(manager.processes) != 3 {
		t.Errorf("Expected 3 processes before cleanup, got %d", len(manager.processes))
	}

	// Cleanup completed processes
	manager.CleanupCompletedProcesses()

	// After cleanup, only running processes should remain
	if len(manager.processes) != 1 {
		t.Errorf("Expected 1 process after cleanup, got %d", len(manager.processes))
	}

	if manager.processes["test1"] == nil {
		t.Error("Expected running process to remain after cleanup")
	}
}

func TestGetExecutableDirectory(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"C:\\Games\\MapleStory\\game.exe", "C:\\Games\\MapleStory"},
		{"C:/Games/MapleStory/game.exe", "C:/Games/MapleStory"},
		{"/usr/local/bin/game", "/usr/local/bin"},
		{"game.exe", "."},
		{"game", "."},
	}

	for _, test := range tests {
		result := getExecutableDirectory(test.input)
		if result != test.expected {
			t.Errorf("getExecutableDirectory(%s) = %s, expected %s", test.input, result, test.expected)
		}
	}
}

func TestProcessStatus(t *testing.T) {
	statuses := []ProcessStatus{
		ProcessStatusStarting,
		ProcessStatusRunning,
		ProcessStatusStopped,
		ProcessStatusFailed,
	}

	expectedStrings := []string{
		"Starting",
		"Running",
		"Stopped",
		"Failed",
	}

	for i, status := range statuses {
		result := status.String()
		if result != expectedStrings[i] {
			t.Errorf("Status %d String() = %s, expected %s", status, result, expectedStrings[i])
		}
	}
}

func TestShutdown(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Add a mock running process
	manager.processes["test1"] = &Process{
		ID:        "test1",
		Status:    ProcessStatusRunning,
		StartTime: time.Now(),
	}

	// Should not panic
	manager.Shutdown()

	// Context should be cancelled (we can't directly test this without exposing ctx)
	// but we can verify the manager is still in a valid state
	if manager.processes == nil {
		t.Error("Expected processes map to still exist after shutdown")
	}
}

func TestParseArguments(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
		hasError bool
	}{
		// Basic arguments
		{"-windowed", []string{"-windowed"}, false},
		{"-windowed -nobgm", []string{"-windowed", "-nobgm"}, false},
		{"--config=test.cfg --debug", []string{"--config=test.cfg", "--debug"}, false},
		
		// Arguments with values
		{"-resolution 1920x1080", []string{"-resolution", "1920x1080"}, false},
		{"-config test.cfg -debug", []string{"-config", "test.cfg", "-debug"}, false},
		
		// Quoted arguments
		{"-name \"My Character\"", []string{"-name", "My Character"}, false},
		{"-path \"C:\\Program Files\\Game\\game.exe\"", []string{"-path", "C:\\Program Files\\Game\\game.exe"}, false},
		{"'single quoted'", []string{"single quoted"}, false},
		
		// Mixed quotes
		{"-arg1 \"quoted value\" -arg2 'single quoted' -arg3 normal", []string{"-arg1", "quoted value", "-arg2", "single quoted", "-arg3", "normal"}, false},
		
		// Escaped quotes
		{"-message \"He said \\\"Hello\\\"\"", []string{"-message", "He said \"Hello\""}, false},
		{"-path 'C:\\Users\\John\\'s Files'", []string{"-path", "C:\\Users\\John's Files"}, false},
		
		// Multiple spaces and tabs
		{"  -windowed    -debug  ", []string{"-windowed", "-debug"}, false},
		{"-arg1\t\t-arg2", []string{"-arg1", "-arg2"}, false},
		
		// Empty and whitespace
		{"", []string{}, false},
		{"   ", []string{}, false},
		
		// Error cases
		{"-unclosed \"quote", nil, true},
		{"-unclosed 'quote", nil, true},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("Test%d_%s", i, test.input), func(t *testing.T) {
			result, err := parseArguments(test.input)
			
			if test.hasError {
				if err == nil {
					t.Errorf("Expected error for input '%s', but got none", test.input)
				}
				return
			}
			
			if err != nil {
				t.Errorf("Unexpected error for input '%s': %v", test.input, err)
				return
			}
			
			if len(result) != len(test.expected) {
				t.Errorf("Input '%s': expected %d arguments, got %d", test.input, len(test.expected), len(result))
				t.Errorf("Expected: %v", test.expected)
				t.Errorf("Got: %v", result)
				return
			}
			
			for j, arg := range result {
				if arg != test.expected[j] {
					t.Errorf("Input '%s': argument %d: expected '%s', got '%s'", test.input, j, test.expected[j], arg)
				}
			}
		})
	}
}
