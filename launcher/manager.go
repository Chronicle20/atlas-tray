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

	"changeme/config"
	"changeme/icons"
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
}

// ProcessStatus represents the status of a running process
type ProcessStatus int

const (
	ProcessStatusStarting ProcessStatus = iota
	ProcessStatusRunning
	ProcessStatusStopped
	ProcessStatusFailed
)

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

	// Validate executable path exists
	if _, err := os.Stat(installation.Path); os.IsNotExist(err) {
		return "", fmt.Errorf("executable not found at path: %s", installation.Path)
	}

	// Create command
	cmd := exec.CommandContext(im.ctx, installation.Path)

	// Add command-line arguments if specified
	if installation.Args != "" {
		args, err := parseArguments(installation.Args)
		if err != nil {
			return "", fmt.Errorf("failed to parse arguments '%s': %v", installation.Args, err)
		}
		cmd.Args = append(cmd.Args, args...)
	}

	// Set working directory to the directory containing the executable
	cmd.Dir = getExecutableDirectory(installation.Path)

	// Configure process attributes based on platform
	if runtime.GOOS == "windows" {
		// Configure process to run detached on Windows
		// Using basic SysProcAttr for cross-platform compatibility
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	// Start the process
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start process: %v", err)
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

	// Start monitoring the process in a goroutine
	go im.monitorProcess(processID)

	// Mark as running after successful start
	process.Status = ProcessStatusRunning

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

	// Cancel context to stop any ongoing operations
	im.cancelFunc()

	// Optionally terminate all running processes (depending on requirements)
	// For now, we'll just log the running processes and let them continue
	runningProcesses := im.GetRunningProcesses()
	if len(runningProcesses) > 0 {
		log.Printf("Installation manager shutting down with %d processes still running", len(runningProcesses))
		for id, process := range runningProcesses {
			log.Printf("  - %s: %s (%s)", id, process.Installation.Name, process.Region)
		}
	}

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
