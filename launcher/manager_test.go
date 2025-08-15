package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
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

func TestConcurrentProcessManagement(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Test initial state
	if manager.processCounter != 0 {
		t.Errorf("Expected initial process counter to be 0, got %d", manager.processCounter)
	}

	if len(manager.instanceCounters) != 0 {
		t.Errorf("Expected initial instance counters to be empty, got %d", len(manager.instanceCounters))
	}
}

func TestProcessIDGeneration(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Test process counter increments
	for i := uint64(1); i <= 5; i++ {
		counter := atomic.AddUint64(&manager.processCounter, 1)
		if counter != i {
			t.Errorf("Expected process counter %d, got %d", i, counter)
		}
	}
}

func TestInstanceCounterTracking(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	installationKey := "NA_TestGame"

	// Test initial count
	count := manager.GetRunningInstanceCount("NA", "TestGame")
	if count != 0 {
		t.Errorf("Expected initial instance count to be 0, got %d", count)
	}

	// Manually simulate adding instances
	manager.counterLock.Lock()
	manager.instanceCounters[installationKey] = 3
	manager.counterLock.Unlock()

	count = manager.GetRunningInstanceCount("NA", "TestGame")
	if count != 3 {
		t.Errorf("Expected instance count to be 3, got %d", count)
	}

	// Test GetAllInstanceCounts
	allCounts := manager.GetAllInstanceCounts()
	if allCounts[installationKey] != 3 {
		t.Errorf("Expected instance count for %s to be 3, got %d", installationKey, allCounts[installationKey])
	}
}

func TestProcessGrouping(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Create test processes for different installations
	process1 := &Process{
		ID:              "NA_Game1_inst1_proc1",
		Region:          "NA",
		InstallationKey: "NA_Game1",
		InstanceNumber:  1,
		Status:          ProcessStatusRunning,
	}

	process2 := &Process{
		ID:              "NA_Game1_inst2_proc2",
		Region:          "NA",
		InstallationKey: "NA_Game1",
		InstanceNumber:  2,
		Status:          ProcessStatusRunning,
	}

	process3 := &Process{
		ID:              "KMS_Game2_inst1_proc3",
		Region:          "KMS",
		InstallationKey: "KMS_Game2",
		InstanceNumber:  1,
		Status:          ProcessStatusRunning,
	}

	// Add processes to manager
	manager.processLock.Lock()
	manager.processes["NA_Game1_inst1_proc1"] = process1
	manager.processes["NA_Game1_inst2_proc2"] = process2
	manager.processes["KMS_Game2_inst1_proc3"] = process3
	manager.processLock.Unlock()

	// Test GetProcessesByInstallation
	naGame1Processes := manager.GetProcessesByInstallation("NA", "Game1")
	if len(naGame1Processes) != 2 {
		t.Errorf("Expected 2 processes for NA_Game1, got %d", len(naGame1Processes))
	}

	kmsGame2Processes := manager.GetProcessesByInstallation("KMS", "Game2")
	if len(kmsGame2Processes) != 1 {
		t.Errorf("Expected 1 process for KMS_Game2, got %d", len(kmsGame2Processes))
	}

	// Test non-existent installation
	nonExistentProcesses := manager.GetProcessesByInstallation("NA", "NonExistent")
	if len(nonExistentProcesses) != 0 {
		t.Errorf("Expected 0 processes for non-existent installation, got %d", len(nonExistentProcesses))
	}
}

func TestCanLaunchConcurrently(t *testing.T) {
	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "Game1", Path: "C:\\test\\game1.exe"},
		{Name: "Game2", Path: "C:\\test\\game2.exe"},
	}

	manager := NewInstallationManager(testConfig)

	// Test valid installations
	if !manager.CanLaunchConcurrently("NA", 0) {
		t.Error("Expected Game1 to support concurrent launches")
	}

	if !manager.CanLaunchConcurrently("NA", 1) {
		t.Error("Expected Game2 to support concurrent launches")
	}

	// Test invalid cases
	if manager.CanLaunchConcurrently("NONEXISTENT", 0) {
		t.Error("Expected false for non-existent region")
	}

	if manager.CanLaunchConcurrently("NA", 10) {
		t.Error("Expected false for out-of-range installation index")
	}
}

func TestEnhancedProcessStructure(t *testing.T) {
	process := &Process{
		ID:              "NA_TestGame_inst1_proc1",
		Region:          "NA",
		InstallationKey: "NA_TestGame",
		InstanceNumber:  1,
		Status:          ProcessStatusRunning,
		StartTime:       time.Now(),
	}

	// Verify all new fields are properly set
	if process.InstallationKey != "NA_TestGame" {
		t.Errorf("Expected InstallationKey 'NA_TestGame', got '%s'", process.InstallationKey)
	}

	if process.InstanceNumber != 1 {
		t.Errorf("Expected InstanceNumber 1, got %d", process.InstanceNumber)
	}

	expectedIDPattern := "NA_TestGame_inst1_proc1"
	if process.ID != expectedIDPattern {
		t.Errorf("Expected ID '%s', got '%s'", expectedIDPattern, process.ID)
	}
}

func TestTerminateAllInstancesForInstallation(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Create some test processes without actual commands
	process1 := &Process{
		ID:              "NA_TestGame_inst1_proc1",
		Region:          "NA",
		InstallationKey: "NA_TestGame",
		InstanceNumber:  1,
		Status:          ProcessStatusStopped, // Not running
	}

	process2 := &Process{
		ID:              "NA_TestGame_inst2_proc2",
		Region:          "NA",
		InstallationKey: "NA_TestGame",
		InstanceNumber:  2,
		Status:          ProcessStatusFailed, // Not running
	}

	// Add processes to manager
	manager.processLock.Lock()
	manager.processes["NA_TestGame_inst1_proc1"] = process1
	manager.processes["NA_TestGame_inst2_proc2"] = process2
	manager.processLock.Unlock()

	// Test termination (should not produce errors for non-running processes)
	errors := manager.TerminateAllInstancesForInstallation("NA", "TestGame")

	// Should not error since neither process is running
	if len(errors) != 0 {
		t.Errorf("Expected 0 errors for non-running processes, got %d", len(errors))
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
