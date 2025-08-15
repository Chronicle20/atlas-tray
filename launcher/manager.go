package launcher

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"

	"changeme/config"
)

// InstallationManager manages the launching and tracking of MapleStory installations
type InstallationManager struct {
	config      config.Config
	configLock  sync.RWMutex
	processes   map[string]*Process
	processLock sync.RWMutex
	ctx         context.Context
	cancelFunc  context.CancelFunc
}

// Process represents a running MapleStory process
type Process struct {
	ID           string              // Unique identifier for this process
	Installation config.Installation // The installation that was launched
	Region       string              // The region this installation belongs to
	Cmd          *exec.Cmd           // The underlying command
	StartTime    time.Time           // When the process was started
	Status       ProcessStatus       // Current status of the process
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

	return &InstallationManager{
		config:     config,
		processes:  make(map[string]*Process),
		ctx:        ctx,
		cancelFunc: cancel,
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
		// Simple argument parsing - split by spaces
		// TODO: In a production environment, you might want more sophisticated argument parsing
		cmd.Args = append(cmd.Args, installation.Args)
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

	// Generate unique process ID
	processID := fmt.Sprintf("%s_%s_%d", region, installation.Name, time.Now().Unix())

	// Create process tracking object
	process := &Process{
		ID:           processID,
		Installation: installation,
		Region:       region,
		Cmd:          cmd,
		StartTime:    time.Now(),
		Status:       ProcessStatusStarting,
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
		log.Printf("Process %s failed: %v", processID, err)
	} else {
		process.Status = ProcessStatusStopped
		log.Printf("Process %s completed successfully", processID)
	}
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
