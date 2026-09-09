package launcher

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
	"github.com/Chronicle20/atlas-tray/icons"
)

// InstallationManager manages the launching and tracking of MapleStory installations
type InstallationManager struct {
	config           config.Config
	configLock       sync.RWMutex
	processes        map[string]*Process
	processLock      sync.RWMutex
	processCounter   uint64         // Global process counter for unique IDs
	instanceCounters map[string]int // Track running instances per installation key
	counterLock      sync.RWMutex   // Protect instance counters
	ctx              context.Context
	cancelFunc       context.CancelFunc
	iconExtractor    *icons.IconExtractor
}

// Process represents a running MapleStory process
type Process struct {
	ID              string              // Unique identifier for this process
	Installation    config.Installation // The installation that was launched
	Region          string              // The region this installation belongs to
	InstanceNumber  int                 // Instance number for this installation (1, 2, 3, etc.)
	InstallationKey string              // Key to identify the installation (region_installationName)
	Cmd             *exec.Cmd           // The underlying command
	StartTime       time.Time           // When the process was started
	Status          ProcessStatus       // Current status of the process
	Error           *LaunchError        // Error information if the process failed
	EndTime         *time.Time          // When the process ended (if applicable)
}

// ProcessStatus represents the status of a running process
type ProcessStatus int

const (
	ProcessStatusStarting ProcessStatus = iota
	ProcessStatusRunning
	ProcessStatusStopped
	ProcessStatusFailed
)

// LaunchError represents detailed information about launch failures
type LaunchError struct {
	Type       LaunchErrorType `json:"type"`       // Type of error that occurred
	Message    string          `json:"message"`    // Human-readable error message
	Details    string          `json:"details"`    // Additional technical details
	Suggestion string          `json:"suggestion"` // Suggested action to fix the issue
	Timestamp  time.Time       `json:"timestamp"`  // When the error occurred
	Retryable  bool            `json:"retryable"`  // Whether this error can be retried
}

// LaunchErrorType represents the category of launch error
type LaunchErrorType int

const (
	LaunchErrorUnknown LaunchErrorType = iota
	LaunchErrorExecutableNotFound
	LaunchErrorPermissionDenied
	LaunchErrorInvalidArguments
	LaunchErrorProcessStartFailed
	LaunchErrorEarlyTermination
	LaunchErrorTimeout
	LaunchErrorDirectoryNotFound
)

// String returns a human-readable string representation of the launch error type
func (e LaunchErrorType) String() string {
	switch e {
	case LaunchErrorExecutableNotFound:
		return "Executable Not Found"
	case LaunchErrorPermissionDenied:
		return "Permission Denied"
	case LaunchErrorInvalidArguments:
		return "Invalid Arguments"
	case LaunchErrorProcessStartFailed:
		return "Process Start Failed"
	case LaunchErrorEarlyTermination:
		return "Early Termination"
	case LaunchErrorTimeout:
		return "Startup Timeout"
	case LaunchErrorDirectoryNotFound:
		return "Directory Not Found"
	default:
		return "Unknown Error"
	}
}

// String returns a human-readable string representation of the process status
func (s ProcessStatus) String() string {
	switch s {
	case ProcessStatusStarting:
		return "Starting"
	case ProcessStatusRunning:
		return "Running"
	case ProcessStatusStopped:
		return "Stopped"
	case ProcessStatusFailed:
		return "Failed"
	default:
		return "Unknown"
	}
}

// NewInstallationManager creates a new installation manager
func NewInstallationManager(config config.Config) *InstallationManager {
	ctx, cancel := context.WithCancel(context.Background())

	// Create icon cache directory in the user's temp directory
	cacheDir := filepath.Join(os.TempDir(), "atlas-tray", "icon-cache")
	iconExtractor := icons.NewIconExtractor(cacheDir)

	return &InstallationManager{
		config:           config,
		processes:        make(map[string]*Process),
		processCounter:   0,
		instanceCounters: make(map[string]int),
		ctx:              ctx,
		cancelFunc:       cancel,
		iconExtractor:    iconExtractor,
	}
}

// UpdateConfig updates the configuration and reloads the installation manager
func (im *InstallationManager) UpdateConfig(config config.Config) {
	im.configLock.Lock()
	defer im.configLock.Unlock()

	im.config = config
	log.Printf("Installation manager configuration updated with %d regions", len(config))
}

// LaunchInstallation launches a MapleStory installation by region and installation index
func (im *InstallationManager) LaunchInstallation(region string, installationIndex int) (string, error) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	// Validate region exists
	installations, exists := im.config[region]
	if !exists {
		return "", fmt.Errorf("region '%s' not found", region)
	}

	// Validate installation index
	if installationIndex < 0 || installationIndex >= len(installations) {
		return "", fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	installation := installations[installationIndex]

	// Enhanced validation with detailed error reporting
	if launchErr := im.validateInstallationForLaunch(installation); launchErr != nil {
		return "", fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
	}

	// Create command. Deliberately not exec.CommandContext: a launched game is
	// independent of the launcher (requirement 2.5), and binding it to the
	// manager's context would kill it when the launcher exits. The context
	// governs the manager's own goroutines only.
	cmd := exec.Command(installation.Path)

	// Add command-line arguments if specified
	if installation.Args != "" {
		args, err := parseArguments(installation.Args)
		if err != nil {
			return "", fmt.Errorf("%s: %s", LaunchErrorInvalidArguments.String(), fmt.Sprintf("Failed to parse arguments '%s': %v", installation.Args, err))
		}
		cmd.Args = append(cmd.Args, args...)
	}

	// Set working directory to the directory containing the executable
	workingDir := getExecutableDirectory(installation.Path)
	cmd.Dir = workingDir

	// Validate working directory exists
	if _, err := os.Stat(workingDir); os.IsNotExist(err) {
		return "", fmt.Errorf("%s: Working directory does not exist: %s", LaunchErrorDirectoryNotFound.String(), workingDir)
	}

	// Configure process attributes based on platform
	if runtime.GOOS == "windows" {
		// Configure process to run detached on Windows
		// Using basic SysProcAttr for cross-platform compatibility
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	// Start the process with detailed error handling
	if err := cmd.Start(); err != nil {
		launchErr := im.categorizeStartupError(err, installation.Path)
		return "", fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
	}

	// Create installation key for instance tracking
	installationKey := fmt.Sprintf("%s_%s", region, installation.Name)

	// Generate unique process ID using atomic counter for better concurrency
	processCounter := atomic.AddUint64(&im.processCounter, 1)

	// Get and increment instance number for this installation
	im.counterLock.Lock()
	instanceNumber := im.instanceCounters[installationKey] + 1
	im.instanceCounters[installationKey] = instanceNumber
	im.counterLock.Unlock()

	// Generate unique process ID combining counter and instance info
	processID := fmt.Sprintf("%s_inst%d_proc%d", installationKey, instanceNumber, processCounter)

	// Create process tracking object
	process := &Process{
		ID:              processID,
		Installation:    installation,
		Region:          region,
		InstanceNumber:  instanceNumber,
		InstallationKey: installationKey,
		Cmd:             cmd,
		StartTime:       time.Now(),
		Status:          ProcessStatusStarting,
	}

	// Add to process tracking
	im.processLock.Lock()
	im.processes[processID] = process
	im.processLock.Unlock()

	log.Printf("Launched '%s' from region '%s' (PID: %d, Process ID: %s)",
		installation.Name, region, cmd.Process.Pid, processID)

	// Start enhanced monitoring with early failure detection
	go im.monitorProcessWithEarlyFailureDetection(processID)

	// Wait briefly to detect immediate startup failures
	time.Sleep(100 * time.Millisecond)

	// Check if process is still running after brief delay. The read of Status
	// and the promotion to Running must happen under the same lock hold: the
	// monitor goroutine writes Status concurrently.
	im.processLock.Lock()
	currentProcess, exists := im.processes[processID]

	var launchErr *LaunchError
	failed := false

	if exists {
		switch currentProcess.Status {
		case ProcessStatusFailed:
			// Process failed immediately, report the error
			failed = true
			launchErr = currentProcess.Error
		case ProcessStatusStarting:
			// Mark as running after successful start verification. Only promote
			// from Starting; the monitor may already have recorded an exit.
			currentProcess.Status = ProcessStatusRunning
		}
	}
	im.processLock.Unlock()

	if failed {
		if launchErr != nil {
			return "", fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
		}
		return "", fmt.Errorf("Process failed to start successfully")
	}

	return processID, nil
}

// monitorProcess monitors a process and updates its status when it terminates
func (im *InstallationManager) monitorProcess(processID string) {
	im.processLock.RLock()
	process, exists := im.processes[processID]
	im.processLock.RUnlock()

	if !exists {
		return
	}

	// Wait for the process to complete
	err := process.Cmd.Wait()

	im.processLock.Lock()
	defer im.processLock.Unlock()

	if err != nil {
		process.Status = ProcessStatusFailed
		log.Printf("Process %s (instance %d) failed: %v", processID, process.InstanceNumber, err)
	} else {
		process.Status = ProcessStatusStopped
		log.Printf("Process %s (instance %d) completed successfully", processID, process.InstanceNumber)
	}

	// Decrement the instance counter for this installation
	im.counterLock.Lock()
	if count := im.instanceCounters[process.InstallationKey]; count > 0 {
		im.instanceCounters[process.InstallationKey] = count - 1
		// Clean up counter if no instances are running
		if im.instanceCounters[process.InstallationKey] == 0 {
			delete(im.instanceCounters, process.InstallationKey)
		}
	}
	im.counterLock.Unlock()
}

// GetRunningProcesses returns a list of all currently running processes
func (im *InstallationManager) GetRunningProcesses() map[string]*Process {
	im.processLock.RLock()
	defer im.processLock.RUnlock()

	// Create a copy to avoid concurrent access issues
	result := make(map[string]*Process)
	for id, process := range im.processes {
		if process.Status == ProcessStatusRunning || process.Status == ProcessStatusStarting {
			result[id] = process
		}
	}

	return result
}

// GetAllProcesses returns all processes (running, stopped, and failed)
func (im *InstallationManager) GetAllProcesses() map[string]*Process {
	im.processLock.RLock()
	defer im.processLock.RUnlock()

	// Create a copy to avoid concurrent access issues
	result := make(map[string]*Process)
	for id, process := range im.processes {
		result[id] = process
	}

	return result
}

// CleanupCompletedProcesses removes stopped and failed processes from tracking
func (im *InstallationManager) CleanupCompletedProcesses() {
	im.processLock.Lock()
	defer im.processLock.Unlock()

	for id, process := range im.processes {
		if process.Status == ProcessStatusStopped || process.Status == ProcessStatusFailed {
			delete(im.processes, id)
		}
	}
}

// TerminateProcess attempts to gracefully terminate a running process
func (im *InstallationManager) TerminateProcess(processID string) error {
	im.processLock.RLock()
	process, exists := im.processes[processID]
	im.processLock.RUnlock()

	if !exists {
		return fmt.Errorf("process %s not found", processID)
	}

	if process.Status != ProcessStatusRunning {
		return fmt.Errorf("process %s is not running (status: %s)", processID, process.Status.String())
	}

	// Attempt graceful termination
	if process.Cmd.Process != nil {
		if err := process.Cmd.Process.Signal(syscall.SIGTERM); err != nil {
			// If graceful termination fails, force kill
			if killErr := process.Cmd.Process.Kill(); killErr != nil {
				return fmt.Errorf("failed to terminate process: %v", killErr)
			}
		}

		log.Printf("Terminated process %s", processID)
	}

	return nil
}

// Shutdown gracefully shuts down the installation manager
func (im *InstallationManager) Shutdown() {
	log.Println("Shutting down installation manager...")

	// Cancel context to stop the manager's own operations. Launched games are
	// not bound to this context and keep running.
	im.cancelFunc()

	// Launched games outlive the launcher (requirement 2.5). Stop tracking them
	// rather than terminating them.
	runningProcesses := im.GetRunningProcesses()
	if len(runningProcesses) > 0 {
		log.Printf("Installation manager shutting down with %d processes still running", len(runningProcesses))
		for id, process := range runningProcesses {
			log.Printf("  - %s: %s (%s)", id, process.Installation.Name, process.Region)
		}
	}

	im.processLock.Lock()
	im.processes = make(map[string]*Process)
	im.processLock.Unlock()

	im.counterLock.Lock()
	im.instanceCounters = make(map[string]int)
	im.counterLock.Unlock()

	log.Println("Installation manager shutdown complete")
}

// GetInstallations returns all installations for a specific region
func (im *InstallationManager) GetInstallations(region string) []config.Installation {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	return im.config.GetInstallations(region)
}

// GetRegions returns all available regions
func (im *InstallationManager) GetRegions() []string {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	return im.config.GetRegions()
}

// ValidateInstallation checks if an installation is valid for launching
func (im *InstallationManager) ValidateInstallation(region string, installationIndex int) error {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	// Check if region exists
	installations, exists := im.config[region]
	if !exists {
		return fmt.Errorf("region '%s' not found", region)
	}

	// Check if installation index is valid
	if installationIndex < 0 || installationIndex >= len(installations) {
		return fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	installation := installations[installationIndex]

	// Check if executable exists
	if _, err := os.Stat(installation.Path); os.IsNotExist(err) {
		return fmt.Errorf("executable not found at path: %s", installation.Path)
	}

	return nil
}

// getExecutableDirectory extracts the directory path from an executable path
func getExecutableDirectory(execPath string) string {
	// Find the last occurrence of backslash or forward slash
	lastSlash := -1
	for i := len(execPath) - 1; i >= 0; i-- {
		if execPath[i] == '\\' || execPath[i] == '/' {
			lastSlash = i
			break
		}
	}

	if lastSlash == -1 {
		return "." // Current directory if no path separator found
	}

	return execPath[:lastSlash]
}

// parseArguments parses a command line argument string into individual arguments
// Supports quoted arguments, escaped quotes, and proper space handling
func parseArguments(args string) ([]string, error) {
	var result []string
	var current strings.Builder
	inQuotes := false
	escapeNext := false

	for i, char := range args {
		switch {
		case escapeNext:
			// Previous character was a backslash, add this character literally
			current.WriteRune(char)
			escapeNext = false

		case char == '\\':
			// Check if this is escaping a quote
			if i+1 < len(args) && (args[i+1] == '"' || args[i+1] == '\'') {
				escapeNext = true
			} else {
				// Regular backslash, add it literally
				current.WriteRune(char)
			}

		case char == '"' || char == '\'':
			// Toggle quote state
			inQuotes = !inQuotes

		case char == ' ' || char == '\t':
			if inQuotes {
				// Inside quotes, preserve whitespace
				current.WriteRune(char)
			} else {
				// Outside quotes, space is a separator
				if current.Len() > 0 {
					result = append(result, current.String())
					current.Reset()
				}
			}

		default:
			// Regular character
			current.WriteRune(char)
		}
	}

	// Check for unclosed quotes
	if inQuotes {
		return nil, fmt.Errorf("unclosed quote in arguments")
	}

	// Add the final argument if there is one
	if current.Len() > 0 {
		result = append(result, current.String())
	}

	return result, nil
}

// GetInstallationIconPath returns the icon path for a specific installation
// This handles both custom icons and extracted executable icons
func (im *InstallationManager) GetInstallationIconPath(region string, installationIndex int) (string, error) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	// Validate region and installation index
	installations, exists := im.config[region]
	if !exists {
		return "", fmt.Errorf("region '%s' not found", region)
	}

	if installationIndex < 0 || installationIndex >= len(installations) {
		return "", fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	installation := installations[installationIndex]

	// Use the icon extractor to get the icon path
	iconPath, err := im.iconExtractor.GetIconPath(installation.Path, installation.Icon)
	if err != nil {
		return "", fmt.Errorf("failed to get icon for installation '%s': %v", installation.Name, err)
	}

	return iconPath, nil
}

// GetInstallationIcon extracts and returns the icon for a specific installation
func (im *InstallationManager) GetInstallationIcon(region string, installationIndex int) (*icons.ExtractorResult, error) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	// Validate region and installation index
	installations, exists := im.config[region]
	if !exists {
		return nil, fmt.Errorf("region '%s' not found", region)
	}

	if installationIndex < 0 || installationIndex >= len(installations) {
		return nil, fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	installation := installations[installationIndex]

	// Use the icon extractor to get the icon
	result, err := im.iconExtractor.GetIcon(installation.Path, installation.Icon)
	if err != nil {
		return nil, fmt.Errorf("failed to extract icon for installation '%s': %v", installation.Name, err)
	}

	return result, nil
}

// GetProcessesByInstallation returns all processes for a specific installation
func (im *InstallationManager) GetProcessesByInstallation(region, installationName string) map[string]*Process {
	im.processLock.RLock()
	defer im.processLock.RUnlock()

	installationKey := fmt.Sprintf("%s_%s", region, installationName)
	result := make(map[string]*Process)

	for id, process := range im.processes {
		if process.InstallationKey == installationKey {
			result[id] = process
		}
	}

	return result
}

// GetRunningInstanceCount returns the number of running instances for a specific installation
func (im *InstallationManager) GetRunningInstanceCount(region, installationName string) int {
	im.counterLock.RLock()
	defer im.counterLock.RUnlock()

	installationKey := fmt.Sprintf("%s_%s", region, installationName)
	return im.instanceCounters[installationKey]
}

// GetAllInstanceCounts returns a map of all installation keys to their running instance counts
func (im *InstallationManager) GetAllInstanceCounts() map[string]int {
	im.counterLock.RLock()
	defer im.counterLock.RUnlock()

	result := make(map[string]int)
	for key, count := range im.instanceCounters {
		result[key] = count
	}

	return result
}

// CanLaunchConcurrently checks if an installation supports concurrent launches
// For now, all installations support concurrent launches, but this method allows
// for future configuration-based restrictions
func (im *InstallationManager) CanLaunchConcurrently(region string, installationIndex int) bool {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	// Validate that the installation exists
	installations, exists := im.config[region]
	if !exists || installationIndex < 0 || installationIndex >= len(installations) {
		return false
	}

	// For now, all installations support concurrent launches
	// This could be extended to check configuration flags in the future
	return true
}

// TerminateAllInstancesForInstallation terminates all running instances of a specific installation
func (im *InstallationManager) TerminateAllInstancesForInstallation(region, installationName string) []error {
	processes := im.GetProcessesByInstallation(region, installationName)
	var errors []error

	for processID, process := range processes {
		if process.Status == ProcessStatusRunning {
			if err := im.TerminateProcess(processID); err != nil {
				errors = append(errors, fmt.Errorf("failed to terminate process %s: %v", processID, err))
			}
		}
	}

	return errors
}

// RefreshInstallationIcons clears the icon cache and forces re-extraction
// This can be useful when executables are updated or custom icons change
func (im *InstallationManager) RefreshInstallationIcons() error {
	return im.iconExtractor.ClearCache()
}

// GetIconExtractor returns the underlying icon extractor for direct access
// This allows other parts of the application to use icon extraction functionality
func (im *InstallationManager) GetIconExtractor() *icons.IconExtractor {
	return im.iconExtractor
}

// validateInstallationForLaunch performs comprehensive validation before launch
func (im *InstallationManager) validateInstallationForLaunch(installation config.Installation) *LaunchError {
	// Check if executable exists
	if _, err := os.Stat(installation.Path); os.IsNotExist(err) {
		return &LaunchError{
			Type:       LaunchErrorExecutableNotFound,
			Message:    fmt.Sprintf("Executable not found at path: %s", installation.Path),
			Details:    "The specified executable file does not exist",
			Suggestion: "Please verify the executable path is correct and the file exists",
			Timestamp:  time.Now(),
			Retryable:  false,
		}
	} else if err != nil {
		return &LaunchError{
			Type:       LaunchErrorPermissionDenied,
			Message:    fmt.Sprintf("Cannot access executable: %s", installation.Path),
			Details:    err.Error(),
			Suggestion: "Check file permissions and ensure the file is not locked by another process",
			Timestamp:  time.Now(),
			Retryable:  true,
		}
	}

	// Check if file is actually executable (basic check)
	fileInfo, err := os.Stat(installation.Path)
	if err == nil {
		if fileInfo.IsDir() {
			return &LaunchError{
				Type:       LaunchErrorExecutableNotFound,
				Message:    "Path points to a directory, not an executable file",
				Details:    fmt.Sprintf("The path %s is a directory", installation.Path),
				Suggestion: "Please select the executable file (.exe) instead of the directory",
				Timestamp:  time.Now(),
				Retryable:  false,
			}
		}

		// Check file size (empty files are suspicious)
		if fileInfo.Size() == 0 {
			return &LaunchError{
				Type:       LaunchErrorExecutableNotFound,
				Message:    "Executable file is empty",
				Details:    "The executable file has zero bytes",
				Suggestion: "The executable file may be corrupted. Try reinstalling the game",
				Timestamp:  time.Now(),
				Retryable:  false,
			}
		}
	}

	return nil // No errors found
}

// categorizeStartupError categorizes errors that occur during process startup
func (im *InstallationManager) categorizeStartupError(err error, executablePath string) *LaunchError {
	errorMsg := err.Error()
	errorType := LaunchErrorProcessStartFailed
	suggestion := "Try running the executable directly to identify the issue"
	retryable := true

	// Categorize based on error message content
	if strings.Contains(strings.ToLower(errorMsg), "permission") || strings.Contains(strings.ToLower(errorMsg), "access") {
		errorType = LaunchErrorPermissionDenied
		suggestion = "Check file permissions or try running as administrator"
	} else if strings.Contains(strings.ToLower(errorMsg), "not found") || strings.Contains(strings.ToLower(errorMsg), "no such file") {
		errorType = LaunchErrorExecutableNotFound
		suggestion = "Verify the executable path is correct"
		retryable = false
	} else if strings.Contains(strings.ToLower(errorMsg), "directory") {
		errorType = LaunchErrorDirectoryNotFound
		suggestion = "Ensure the game installation directory exists"
	}

	return &LaunchError{
		Type:       errorType,
		Message:    fmt.Sprintf("Failed to start %s: %s", filepath.Base(executablePath), errorMsg),
		Details:    err.Error(),
		Suggestion: suggestion,
		Timestamp:  time.Now(),
		Retryable:  retryable,
	}
}

// categorizeRuntimeError categorizes errors that occur during process execution
func (im *InstallationManager) categorizeRuntimeError(err error) *LaunchError {
	errorMsg := err.Error()
	errorType := LaunchErrorUnknown
	suggestion := "Check the game's log files for more information"
	retryable := true

	// Try to extract exit code if available
	if exitError, ok := err.(*exec.ExitError); ok {
		exitCode := exitError.ExitCode()
		switch exitCode {
		case 1:
			suggestion = "General error occurred. Check game configuration and files"
		case 2:
			suggestion = "Invalid arguments or configuration. Check launch parameters"
		case 126:
			errorType = LaunchErrorPermissionDenied
			suggestion = "Permission denied. Try running as administrator"
		case 127:
			errorType = LaunchErrorExecutableNotFound
			suggestion = "Command not found. Check if all dependencies are installed"
			retryable = false
		default:
			if exitCode > 0 {
				suggestion = fmt.Sprintf("Process exited with code %d. Check game documentation for this error code", exitCode)
			}
		}
		return &LaunchError{
			Type:       errorType,
			Message:    fmt.Sprintf("Process terminated with exit code %d", exitCode),
			Details:    errorMsg,
			Suggestion: suggestion,
			Timestamp:  time.Now(),
			Retryable:  retryable,
		}
	}

	return &LaunchError{
		Type:       errorType,
		Message:    "Process terminated unexpectedly",
		Details:    errorMsg,
		Suggestion: suggestion,
		Timestamp:  time.Now(),
		Retryable:  retryable,
	}
}

// monitorProcessWithEarlyFailureDetection monitors a process with enhanced failure detection
func (im *InstallationManager) monitorProcessWithEarlyFailureDetection(processID string) {
	im.processLock.RLock()
	process, exists := im.processes[processID]
	im.processLock.RUnlock()

	if !exists {
		return
	}

	// Early failure detection - check if process dies quickly
	go func() {
		time.Sleep(2 * time.Second) // Give process time to initialize

		// Check if process is still alive
		if process.Cmd.ProcessState == nil {
			// Process is still running, check if it's actually responsive
			if err := process.Cmd.Process.Signal(syscall.Signal(0)); err != nil {
				// Process is not responsive, mark as failed
				im.processLock.Lock()
				if process.Status == ProcessStatusStarting {
					process.Status = ProcessStatusFailed
					now := time.Now()
					process.EndTime = &now
					process.Error = &LaunchError{
						Type:       LaunchErrorEarlyTermination,
						Message:    "Process became unresponsive during startup",
						Details:    err.Error(),
						Suggestion: "Try launching the executable directly to check for missing dependencies or configuration issues",
						Timestamp:  now,
						Retryable:  true,
					}
					log.Printf("Process %s became unresponsive during startup: %v", processID, err)
				}
				im.processLock.Unlock()
			}
		} else if process.Cmd.ProcessState.Exited() {
			// Process exited quickly, this might be an early failure
			exitCode := process.Cmd.ProcessState.ExitCode()
			if exitCode != 0 {
				im.processLock.Lock()
				if process.Status == ProcessStatusStarting {
					process.Status = ProcessStatusFailed
					now := time.Now()
					process.EndTime = &now
					process.Error = &LaunchError{
						Type:       LaunchErrorEarlyTermination,
						Message:    fmt.Sprintf("Process exited quickly with code %d", exitCode),
						Details:    "Process terminated during startup phase",
						Suggestion: "Check if all required game files and dependencies are present",
						Timestamp:  now,
						Retryable:  true,
					}
					log.Printf("Process %s exited early with code %d", processID, exitCode)
				}
				im.processLock.Unlock()
			}
		}
	}()

	// Wait for the process to complete
	err := process.Cmd.Wait()

	im.processLock.Lock()
	defer im.processLock.Unlock()

	now := time.Now()
	process.EndTime = &now

	if err != nil {
		// Only update status if it hasn't been marked as failed already by early detection
		if process.Status != ProcessStatusFailed {
			process.Status = ProcessStatusFailed
			process.Error = im.categorizeRuntimeError(err)
		}
		log.Printf("Process %s (instance %d) failed: %v", processID, process.InstanceNumber, err)
	} else {
		process.Status = ProcessStatusStopped
		log.Printf("Process %s (instance %d) completed successfully", processID, process.InstanceNumber)
	}

	// Decrement the instance counter for this installation
	im.counterLock.Lock()
	if count := im.instanceCounters[process.InstallationKey]; count > 0 {
		im.instanceCounters[process.InstallationKey] = count - 1
		// Clean up counter if no instances are running
		if im.instanceCounters[process.InstallationKey] == 0 {
			delete(im.instanceCounters, process.InstallationKey)
		}
	}
	im.counterLock.Unlock()
}

// GetProcessError returns the error details for a failed process
func (im *InstallationManager) GetProcessError(processID string) *LaunchError {
	im.processLock.RLock()
	defer im.processLock.RUnlock()

	if process, exists := im.processes[processID]; exists {
		return process.Error
	}
	return nil
}

// GetFailedProcesses returns all processes that have failed
func (im *InstallationManager) GetFailedProcesses() map[string]*Process {
	im.processLock.RLock()
	defer im.processLock.RUnlock()

	result := make(map[string]*Process)
	for id, process := range im.processes {
		if process.Status == ProcessStatusFailed {
			result[id] = process
		}
	}

	return result
}
