package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
)

func TestLaunchErrorTypes(t *testing.T) {
	errorTypes := []LaunchErrorType{
		LaunchErrorUnknown,
		LaunchErrorExecutableNotFound,
		LaunchErrorPermissionDenied,
		LaunchErrorInvalidArguments,
		LaunchErrorProcessStartFailed,
		LaunchErrorEarlyTermination,
		LaunchErrorTimeout,
		LaunchErrorDirectoryNotFound,
	}

	expectedStrings := []string{
		"Unknown Error",
		"Executable Not Found",
		"Permission Denied",
		"Invalid Arguments",
		"Process Start Failed",
		"Early Termination",
		"Startup Timeout",
		"Directory Not Found",
	}

	for i, errorType := range errorTypes {
		result := errorType.String()
		if result != expectedStrings[i] {
			t.Errorf("LaunchErrorType %d String() = %s, expected %s", errorType, result, expectedStrings[i])
		}
	}
}

func TestValidateInstallationForLaunch(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Test with nonexistent file
	installation := config.Installation{
		Name: "Test Game",
		Path: "/nonexistent/path/game.exe",
		Args: "",
	}

	err := manager.validateInstallationForLaunch(installation)
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
	if err.Type != LaunchErrorExecutableNotFound {
		t.Errorf("Expected LaunchErrorExecutableNotFound, got %v", err.Type)
	}
	if err.Retryable {
		t.Error("Expected nonexistent file error to be non-retryable")
	}

	// Test with directory instead of file
	tempDir := t.TempDir()
	installation.Path = tempDir

	err = manager.validateInstallationForLaunch(installation)
	if err == nil {
		t.Error("Expected error for directory path")
	}
	if err.Type != LaunchErrorExecutableNotFound {
		t.Errorf("Expected LaunchErrorExecutableNotFound, got %v", err.Type)
	}

	// Test with empty file
	tempFile := filepath.Join(tempDir, "empty.exe")
	emptyFile, createErr := os.Create(tempFile)
	if createErr != nil {
		t.Fatal("Failed to create empty test file:", createErr)
	}
	emptyFile.Close()

	installation.Path = tempFile
	err = manager.validateInstallationForLaunch(installation)
	if err == nil {
		t.Error("Expected error for empty file")
	}
	if err.Type != LaunchErrorExecutableNotFound {
		t.Errorf("Expected LaunchErrorExecutableNotFound, got %v", err.Type)
	}

	// Test with valid file
	validFile := filepath.Join(tempDir, "valid.exe")
	file, createErr := os.Create(validFile)
	if createErr != nil {
		t.Fatal("Failed to create valid test file:", createErr)
	}
	file.WriteString("dummy executable content")
	file.Close()

	installation.Path = validFile
	err = manager.validateInstallationForLaunch(installation)
	if err != nil {
		t.Errorf("Expected no error for valid file, got: %v", err)
	}
}

func TestCategorizeStartupError(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	tests := []struct {
		errorMessage      string
		expectedType      LaunchErrorType
		expectedRetryable bool
	}{
		{
			errorMessage:      "permission denied",
			expectedType:      LaunchErrorPermissionDenied,
			expectedRetryable: true,
		},
		{
			errorMessage:      "access is denied",
			expectedType:      LaunchErrorPermissionDenied,
			expectedRetryable: true,
		},
		{
			errorMessage:      "file not found",
			expectedType:      LaunchErrorExecutableNotFound,
			expectedRetryable: false,
		},
		{
			errorMessage:      "no such file or directory",
			expectedType:      LaunchErrorExecutableNotFound,
			expectedRetryable: false,
		},
		{
			errorMessage:      "directory does not exist",
			expectedType:      LaunchErrorDirectoryNotFound,
			expectedRetryable: true,
		},
		{
			errorMessage:      "unknown error occurred",
			expectedType:      LaunchErrorProcessStartFailed,
			expectedRetryable: true,
		},
	}

	for _, test := range tests {
		err := fmt.Errorf("%s", test.errorMessage)
		launchError := manager.categorizeStartupError(err, "/test/path/game.exe")

		if launchError.Type != test.expectedType {
			t.Errorf("For error '%s', expected type %v, got %v", test.errorMessage, test.expectedType, launchError.Type)
		}

		if launchError.Retryable != test.expectedRetryable {
			t.Errorf("For error '%s', expected retryable %v, got %v", test.errorMessage, test.expectedRetryable, launchError.Retryable)
		}

		if launchError.Message == "" {
			t.Errorf("Expected non-empty message for error: %s", test.errorMessage)
		}

		if launchError.Suggestion == "" {
			t.Errorf("Expected non-empty suggestion for error: %s", test.errorMessage)
		}

		if launchError.Timestamp.IsZero() {
			t.Error("Expected non-zero timestamp")
		}
	}
}

func TestGetProcessError(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Test with nonexistent process
	err := manager.GetProcessError("nonexistent")
	if err != nil {
		t.Errorf("Expected nil error for nonexistent process, got %v", err)
	}

	// Test with process that has error
	testError := &LaunchError{
		Type:      LaunchErrorExecutableNotFound,
		Message:   "Test error message",
		Details:   "Test details",
		Timestamp: time.Now(),
		Retryable: false,
	}

	process := &Process{
		ID:     "test_process",
		Status: ProcessStatusFailed,
		Error:  testError,
	}

	manager.processLock.Lock()
	manager.processes["test_process"] = process
	manager.processLock.Unlock()

	retrievedError := manager.GetProcessError("test_process")
	if retrievedError == nil {
		t.Error("Expected error for failed process")
	}

	if retrievedError.Type != testError.Type {
		t.Errorf("Expected error type %v, got %v", testError.Type, retrievedError.Type)
	}

	if retrievedError.Message != testError.Message {
		t.Errorf("Expected message '%s', got '%s'", testError.Message, retrievedError.Message)
	}
}

func TestGetFailedProcesses(t *testing.T) {
	manager := NewInstallationManager(make(config.Config))

	// Add various processes with different statuses
	processes := map[string]*Process{
		"running": {
			ID:     "running",
			Status: ProcessStatusRunning,
		},
		"stopped": {
			ID:     "stopped",
			Status: ProcessStatusStopped,
		},
		"failed1": {
			ID:     "failed1",
			Status: ProcessStatusFailed,
			Error: &LaunchError{
				Type:    LaunchErrorExecutableNotFound,
				Message: "First failure",
			},
		},
		"failed2": {
			ID:     "failed2",
			Status: ProcessStatusFailed,
			Error: &LaunchError{
				Type:    LaunchErrorPermissionDenied,
				Message: "Second failure",
			},
		},
	}

	manager.processLock.Lock()
	for id, process := range processes {
		manager.processes[id] = process
	}
	manager.processLock.Unlock()

	failedProcesses := manager.GetFailedProcesses()

	// Should only return failed processes
	if len(failedProcesses) != 2 {
		t.Errorf("Expected 2 failed processes, got %d", len(failedProcesses))
	}

	if _, exists := failedProcesses["failed1"]; !exists {
		t.Error("Expected failed1 to be in failed processes")
	}

	if _, exists := failedProcesses["failed2"]; !exists {
		t.Error("Expected failed2 to be in failed processes")
	}

	if _, exists := failedProcesses["running"]; exists {
		t.Error("Running process should not be in failed processes")
	}

	if _, exists := failedProcesses["stopped"]; exists {
		t.Error("Stopped process should not be in failed processes")
	}
}

func TestEnhancedProcessErrorFields(t *testing.T) {
	now := time.Now()
	endTime := now.Add(5 * time.Minute)

	process := &Process{
		ID:              "test_process",
		Installation:    config.Installation{Name: "Test Game"},
		Region:          "NA",
		InstanceNumber:  1,
		InstallationKey: "NA_TestGame",
		StartTime:       now,
		Status:          ProcessStatusFailed,
		Error: &LaunchError{
			Type:      LaunchErrorExecutableNotFound,
			Message:   "Test error",
			Timestamp: now,
		},
		EndTime: &endTime,
	}

	// Verify all fields are properly accessible
	if process.Error == nil {
		t.Error("Expected process to have error information")
	}

	if process.Error.Type != LaunchErrorExecutableNotFound {
		t.Errorf("Expected error type %v, got %v", LaunchErrorExecutableNotFound, process.Error.Type)
	}

	if process.EndTime == nil {
		t.Error("Expected process to have end time")
	}

	if !process.EndTime.Equal(endTime) {
		t.Errorf("Expected end time %v, got %v", endTime, *process.EndTime)
	}
}
