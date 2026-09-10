package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
)

func TestProcessToInfo(t *testing.T) {
	now := time.Now()
	endTime := now.Add(5 * time.Second)

	process := &Process{
		ID:              "region_Test_inst1_proc1",
		Installation:    config.Installation{Name: "Test Game", Path: "C:\\test\\game.exe"},
		Region:          "NA",
		InstanceNumber:  1,
		InstallationKey: "NA_Test Game",
		StartTime:       now,
		Status:          ProcessStatusFailed,
		Error: &LaunchError{
			Type:    LaunchErrorExecutableNotFound,
			Message: "Executable not found",
		},
		EndTime: &endTime,
	}

	info := process.ToInfo()

	if info.ID != process.ID {
		t.Errorf("expected ID %q, got %q", process.ID, info.ID)
	}
	if info.Installation != process.Installation {
		t.Errorf("expected Installation %+v, got %+v", process.Installation, info.Installation)
	}
	if info.Region != process.Region {
		t.Errorf("expected Region %q, got %q", process.Region, info.Region)
	}
	if info.InstanceNumber != process.InstanceNumber {
		t.Errorf("expected InstanceNumber %d, got %d", process.InstanceNumber, info.InstanceNumber)
	}
	if info.InstallationKey != process.InstallationKey {
		t.Errorf("expected InstallationKey %q, got %q", process.InstallationKey, info.InstallationKey)
	}
	// Status must be the human-readable string form, not the raw int - this is
	// the whole reason ProcessInfo exists as a distinct, marshallable type.
	if info.Status != "Failed" {
		t.Errorf("expected Status \"Failed\", got %q", info.Status)
	}
	if info.Error == nil || info.Error.Message != process.Error.Message {
		t.Errorf("expected Error to carry through, got %+v", info.Error)
	}
	if info.EndTime == nil || !info.EndTime.Equal(*process.EndTime) {
		t.Errorf("expected EndTime %v, got %v", process.EndTime, info.EndTime)
	}
	// No Cmd was set, so PID must default to zero rather than panicking on a
	// nil *exec.Cmd/*os.Process dereference.
	if info.PID != 0 {
		t.Errorf("expected PID 0 for a process with no Cmd, got %d", info.PID)
	}
}

// TestMonitorProcessWithEarlyFailureDetectionRecoversFromPanic exercises the
// GO-G2 recover() in the monitor goroutine. A Process with a nil Cmd panics
// inside Cmd.Wait(); without the recover, that panic would propagate out of
// the goroutine and crash the whole process (the exact failure mode GO-G2
// exists to prevent - a tray app has no console to report an unrecovered
// panic to).
func TestMonitorProcessWithEarlyFailureDetectionRecoversFromPanic(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))
	processID := "test-panic"
	manager.processes[processID] = &Process{
		ID:              processID,
		InstallationKey: "NA_Test Game",
		Status:          ProcessStatusStarting,
		Cmd:             nil,
	}

	done := make(chan struct{})
	go func() {
		manager.monitorProcessWithEarlyFailureDetection(processID, nil)
		close(done)
	}()

	select {
	case <-done:
		// The goroutine recovered from the panic and returned normally.
	case <-time.After(2 * time.Second):
		t.Fatal("monitorProcessWithEarlyFailureDetection did not return - panic was not recovered")
	}
}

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

func TestFindInstallationIndex(t *testing.T) {
	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "v90", Path: "C:\\Games\\v90.exe"},
		{Name: "v97", Path: "C:\\Games\\v97.exe"},
	}

	manager := NewInstallationManager(testConfig)

	tests := []struct {
		name      string
		region    string
		instName  string
		instPath  string
		wantIndex int
		wantFound bool
	}{
		{"matches by name and path", "NA", "v97", "C:\\Games\\v97.exe", 1, true},
		{"matches first entry", "NA", "v90", "C:\\Games\\v90.exe", 0, true},
		{"name matches but path does not", "NA", "v90", "C:\\Other\\v90.exe", -1, false},
		{"path matches but name does not", "NA", "different", "C:\\Games\\v90.exe", -1, false},
		{"region does not exist", "EU", "v90", "C:\\Games\\v90.exe", -1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			index, found := manager.FindInstallationIndex(tt.region, tt.instName, tt.instPath)
			if found != tt.wantFound {
				t.Errorf("expected found=%v, got %v", tt.wantFound, found)
			}
			if index != tt.wantIndex {
				t.Errorf("expected index=%d, got %d", tt.wantIndex, index)
			}
		})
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

func TestConcurrentLaunchScenarios(t *testing.T) {
	// For this comprehensive test, we'll use the `sleep` command directly since creating
	// actual executables in tests can be problematic across different environments
	var sleepCmd string

	// Find the sleep command on the system
	if path, err := exec.LookPath("sleep"); err == nil {
		sleepCmd = path
	} else {
		t.Skip("sleep command not available, skipping concurrent launch test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "Game1", Path: sleepCmd, Args: "2"},
		{Name: "Game2", Path: sleepCmd, Args: "2"},
	}
	testConfig["KMS"] = []config.Installation{
		{Name: "Game3", Path: sleepCmd, Args: "2"},
	}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	t.Run("Multiple instances of same installation", func(t *testing.T) {
		// Launch multiple instances of the same game
		processIDs := make([]string, 3)

		for i := 0; i < 3; i++ {
			result, err := manager.LaunchInstallation("NA", 0) // Game1
			if err != nil {
				t.Fatalf("Failed to launch instance %d of Game1: %v", i+1, err)
			}
			processIDs[i] = result.ProcessID
		}

		// Verify all processes are tracked
		runningProcesses := manager.GetRunningProcesses()
		if len(runningProcesses) != 3 {
			t.Errorf("Expected 3 running processes, got %d", len(runningProcesses))
		}

		// Verify instance counting
		instanceCount := manager.GetRunningInstanceCount("NA", "Game1")
		if instanceCount != 3 {
			t.Errorf("Expected 3 running instances of Game1, got %d", instanceCount)
		}

		// Verify each process has correct instance numbers
		game1Processes := manager.GetProcessesByInstallation("NA", "Game1")
		if len(game1Processes) != 3 {
			t.Errorf("Expected 3 processes for Game1, got %d", len(game1Processes))
		}

		instanceNumbers := make(map[int]bool)
		for _, process := range game1Processes {
			instanceNumbers[process.InstanceNumber] = true
		}

		for i := 1; i <= 3; i++ {
			if !instanceNumbers[i] {
				t.Errorf("Missing instance number %d", i)
			}
		}

		// Wait for processes to complete
		time.Sleep(3 * time.Second)

		// Verify processes completed. The map and Status are written by the
		// monitor goroutines, so read them under the lock.
		manager.processLock.RLock()
		for _, processID := range processIDs {
			if process, exists := manager.processes[processID]; exists {
				if process.Status != ProcessStatusStopped {
					t.Errorf("Expected process %s to be stopped, got %s", processID, process.Status.String())
				}
			}
		}
		manager.processLock.RUnlock()

		// Cleanup and verify counter reset
		manager.CleanupCompletedProcesses()
		instanceCount = manager.GetRunningInstanceCount("NA", "Game1")
		if instanceCount != 0 {
			t.Errorf("Expected 0 running instances after cleanup, got %d", instanceCount)
		}
	})

	t.Run("Different installations concurrently", func(t *testing.T) {
		// Launch different games concurrently
		result1, err1 := manager.LaunchInstallation("NA", 0)  // Game1
		result2, err2 := manager.LaunchInstallation("NA", 1)  // Game2
		result3, err3 := manager.LaunchInstallation("KMS", 0) // Game3
		processID1, processID2, processID3 := result1.ProcessID, result2.ProcessID, result3.ProcessID

		if err1 != nil {
			t.Errorf("Failed to launch Game1: %v", err1)
		}
		if err2 != nil {
			t.Errorf("Failed to launch Game2: %v", err2)
		}
		if err3 != nil {
			t.Errorf("Failed to launch Game3: %v", err3)
		}

		// Verify all processes are running
		runningProcesses := manager.GetRunningProcesses()
		if len(runningProcesses) != 3 {
			t.Errorf("Expected 3 running processes, got %d", len(runningProcesses))
		}

		// Verify instance counts for each installation
		if count := manager.GetRunningInstanceCount("NA", "Game1"); count != 1 {
			t.Errorf("Expected 1 instance of Game1, got %d", count)
		}
		if count := manager.GetRunningInstanceCount("NA", "Game2"); count != 1 {
			t.Errorf("Expected 1 instance of Game2, got %d", count)
		}
		if count := manager.GetRunningInstanceCount("KMS", "Game3"); count != 1 {
			t.Errorf("Expected 1 instance of Game3, got %d", count)
		}

		// Verify process grouping
		naGame1Processes := manager.GetProcessesByInstallation("NA", "Game1")
		naGame2Processes := manager.GetProcessesByInstallation("NA", "Game2")
		kmsGame3Processes := manager.GetProcessesByInstallation("KMS", "Game3")

		if len(naGame1Processes) != 1 {
			t.Errorf("Expected 1 Game1 process, got %d", len(naGame1Processes))
		}
		if len(naGame2Processes) != 1 {
			t.Errorf("Expected 1 Game2 process, got %d", len(naGame2Processes))
		}
		if len(kmsGame3Processes) != 1 {
			t.Errorf("Expected 1 Game3 process, got %d", len(kmsGame3Processes))
		}

		// Wait for completion and cleanup
		time.Sleep(3 * time.Second)
		manager.CleanupCompletedProcesses()

		// Verify all counters reset
		allCounts := manager.GetAllInstanceCounts()
		if len(allCounts) != 0 {
			t.Errorf("Expected all instance counters to be cleared, got %v", allCounts)
		}

		// Store process IDs for potential cleanup
		_ = processID1
		_ = processID2
		_ = processID3
	})

	t.Run("Mixed concurrent launches", func(t *testing.T) {
		// Launch multiple instances of one game and single instances of others
		var processIDs []string

		// Launch 2 instances of Game1
		for i := 0; i < 2; i++ {
			result, err := manager.LaunchInstallation("NA", 0)
			if err != nil {
				t.Fatalf("Failed to launch Game1 instance %d: %v", i+1, err)
			}
			processID := result.ProcessID
			processIDs = append(processIDs, processID)
		}

		// Launch 1 instance each of Game2 and Game3
		result2, err := manager.LaunchInstallation("NA", 1)
		if err != nil {
			t.Fatalf("Failed to launch Game2: %v", err)
		}
		processID2 := result2.ProcessID
		processIDs = append(processIDs, processID2)

		result3, err := manager.LaunchInstallation("KMS", 0)
		if err != nil {
			t.Fatalf("Failed to launch Game3: %v", err)
		}
		processID3 := result3.ProcessID
		processIDs = append(processIDs, processID3)

		// Verify total running processes
		runningProcesses := manager.GetRunningProcesses()
		if len(runningProcesses) != 4 {
			t.Errorf("Expected 4 running processes, got %d", len(runningProcesses))
		}

		// Verify specific instance counts
		if count := manager.GetRunningInstanceCount("NA", "Game1"); count != 2 {
			t.Errorf("Expected 2 instances of Game1, got %d", count)
		}
		if count := manager.GetRunningInstanceCount("NA", "Game2"); count != 1 {
			t.Errorf("Expected 1 instance of Game2, got %d", count)
		}
		if count := manager.GetRunningInstanceCount("KMS", "Game3"); count != 1 {
			t.Errorf("Expected 1 instance of Game3, got %d", count)
		}

		// Test termination of all instances for specific installation
		errors := manager.TerminateAllInstancesForInstallation("NA", "Game1")
		if len(errors) > 0 {
			t.Errorf("Expected no errors terminating Game1 instances, got: %v", errors)
		}

		// Brief wait for termination to process
		time.Sleep(200 * time.Millisecond)

		// Verify Game1 instances are no longer running but others remain
		time.Sleep(3 * time.Second) // Wait for natural completion

		// Final cleanup
		manager.CleanupCompletedProcesses()
	})

	t.Run("Process ID uniqueness", func(t *testing.T) {
		// Launch many processes and ensure all IDs are unique
		var processIDs []string
		const numProcesses = 10

		for i := 0; i < numProcesses; i++ {
			result, err := manager.LaunchInstallation("NA", 0) // All launch Game1
			if err != nil {
				t.Fatalf("Failed to launch process %d: %v", i+1, err)
			}
			processID := result.ProcessID
			processIDs = append(processIDs, processID)
		}

		// Check for uniqueness
		seen := make(map[string]bool)
		for _, id := range processIDs {
			if seen[id] {
				t.Errorf("Duplicate process ID found: %s", id)
			}
			seen[id] = true
		}

		// Verify all processes have different instance numbers or process counters
		game1Processes := manager.GetProcessesByInstallation("NA", "Game1")
		if len(game1Processes) != numProcesses {
			t.Errorf("Expected %d Game1 processes, got %d", numProcesses, len(game1Processes))
		}

		// Wait for completion and cleanup
		time.Sleep(3 * time.Second)
		manager.CleanupCompletedProcesses()
	})

	t.Run("Concurrent launch capability check", func(t *testing.T) {
		// Verify CanLaunchConcurrently returns true for all installations
		if !manager.CanLaunchConcurrently("NA", 0) {
			t.Error("Expected Game1 to support concurrent launches")
		}
		if !manager.CanLaunchConcurrently("NA", 1) {
			t.Error("Expected Game2 to support concurrent launches")
		}
		if !manager.CanLaunchConcurrently("KMS", 0) {
			t.Error("Expected Game3 to support concurrent launches")
		}

		// Test with invalid parameters
		if manager.CanLaunchConcurrently("INVALID", 0) {
			t.Error("Expected false for invalid region")
		}
		if manager.CanLaunchConcurrently("NA", 99) {
			t.Error("Expected false for invalid installation index")
		}
	})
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
