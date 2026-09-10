package launcher

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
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
	config      config.Config
	configLock  sync.RWMutex
	processes   map[string]*Process
	processLock sync.RWMutex
	// shutdown is set by Shutdown under processLock and read by trackProcess
	// under the same lock, so an insert can never land after the shutdown
	// snapshot was taken. Guarded by processLock; do not read it unlocked.
	shutdown         bool
	processCounter   uint64         // Global process counter for unique IDs
	instanceCounters map[string]int // Track running instances per installation key
	counterLock      sync.RWMutex   // Protect instance counters
	ctx              context.Context
	cancelFunc       context.CancelFunc
	iconExtractor    *icons.IconExtractor

	// startUnelevated is the normal CreateProcess start, injectable so the
	// fallback orchestration can be driven from a Linux test without a win32
	// call. Defaulted in NewInstallationManager.
	//
	// Test-injection seam only: set it before the manager is used
	// concurrently. There is no lock protecting reads of this field, so
	// assigning it after launches may already be in flight is a data race.
	startUnelevated func(cmd *exec.Cmd) error

	// elevationRequired remembers which installations Windows refused to
	// start unelevated, so subsequent launches skip the doomed CreateProcess
	// attempt. In-memory and per-process by design (PRD §6): persisting it
	// would mean a config migration, and the cost of not persisting it is one
	// wasted start per installation per session.
	elevationRequired map[string]struct{}
	elevationLock     sync.Mutex

	// elevatedLaunch is the ShellExecuteEx runas path, injectable so the
	// fallback orchestration can be driven from a Linux test.
	//
	// Test-injection seam only: set it before the manager is used
	// concurrently. There is no lock protecting reads of this field, so
	// assigning it after launches may already be in flight is a data race.
	elevatedLaunch func(installation config.Installation, workingDir string) (processWaiter, error)

	// selfElevated reports whether atlas-tray itself is running elevated.
	// Injectable because the real implementation hard-returns false on Linux,
	// which would make the terminate guard untestable there.
	//
	// Test-injection seam only: set it before the manager is used
	// concurrently. There is no lock protecting reads of this field, so
	// assigning it after launches may already be in flight is a data race.
	selfElevated func() bool
}

// Process represents a running MapleStory process
type Process struct {
	ID              string              // Unique identifier for this process
	Installation    config.Installation // The installation that was launched
	Region          string              // The region this installation belongs to
	InstanceNumber  int                 // Instance number for this installation (1, 2, 3, etc.)
	InstallationKey string              // Key to identify the installation (region_installationName)
	Cmd             *exec.Cmd           // The underlying command; nil for an elevated launch
	waiter          processWaiter       // How this process's termination is observed
	Elevated        bool                // Launched through the ShellExecuteEx runas path
	StartTime       time.Time           // When the process was started
	Status          ProcessStatus       // Current status of the process
	Error           *LaunchError        // Error information if the process failed
	EndTime         *time.Time          // When the process ended (if applicable)
}

// processWaiter reports the termination of a launched process. It abstracts the
// two ways this application can learn that a game exited: exec.Cmd.Wait for a
// normally launched process, and a handle wait for one started through
// ShellExecuteEx, which returns a handle rather than an *exec.Cmd.
//
// One interface keeps monitorProcessWithEarlyFailureDetection a single code
// path. That matters more than it looks: the monitor distinguishes a
// termination during startup from a runtime failure, takes processLock and
// counterLock in a specific order, and recovers panics because an uncaught
// panic in a tray app is a silent process death. A second copy of it would
// drift.
type processWaiter interface {
	// Wait blocks until the process terminates, returning nil for a clean exit
	// or a non-nil error describing the failure. It is called exactly once,
	// from the monitor goroutine.
	Wait() error

	// PID returns the process ID, or 0 if unavailable.
	PID() int

	// Cancel abandons an in-flight Wait and releases any OS resources. It is
	// idempotent and safe to call concurrently with Wait.
	Cancel()
}

// cmdWaiter waits on a normally launched process through exec.Cmd.
type cmdWaiter struct {
	cmd *exec.Cmd
}

// Wait blocks on cmd.Wait. Cmd.Wait is the only source of truth for
// termination: polling Cmd.ProcessState races Wait's write to it, and probing
// liveness with Signal(syscall.Signal(0)) is meaningless on Windows, where any
// signal other than Kill fails regardless of whether the process is alive.
func (w *cmdWaiter) Wait() error {
	if w.cmd == nil {
		return errWaitAbandoned
	}
	return w.cmd.Wait()
}

// PID returns the launched process's ID, or 0 before it has started.
func (w *cmdWaiter) PID() int {
	if w.cmd == nil || w.cmd.Process == nil {
		return 0
	}
	return w.cmd.Process.Pid
}

// Cancel is a no-op. A launched game is independent of the launcher and must
// outlive it, so there is nothing to release and nothing to interrupt: the
// process is reaped by the OS, not by this application.
func (w *cmdWaiter) Cancel() {}

// errWaitAbandoned reports that this application stopped watching a process,
// not that the process failed. Shutdown produces it. The game is still running.
var errWaitAbandoned = errors.New("stopped tracking process")

// exitCoder is satisfied by *exec.ExitError and by exitCodeError, so runtime
// error categorization works for both launch strategies.
type exitCoder interface {
	ExitCode() int
}

// exitCodeError reports a non-zero exit from a process this application waited
// on by handle rather than through exec.Cmd. Fabricating an *exec.ExitError
// instead is not portably possible and would lie about the error's provenance.
type exitCodeError struct {
	code int
}

func (e exitCodeError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func (e exitCodeError) ExitCode() int { return e.code }

// exitWaiter returns the waiter that observes this process's termination.
// Several tests, and any Process built before waiters existed, set only Cmd;
// synthesizing a cmdWaiter for that case keeps one code path in the monitor
// rather than a nil check at every call site. Returns nil when the process has
// neither, which the monitor treats as "nothing to watch".
func (p *Process) exitWaiter() processWaiter {
	if p.waiter != nil {
		return p.waiter
	}
	if p.Cmd != nil {
		return &cmdWaiter{cmd: p.Cmd}
	}
	return nil
}

// LaunchResult describes how a launch resolved, so the frontend can pick the
// right feedback without string-matching an error message.
//
// It lives in this package rather than in app.go (a deliberate deviation from
// PRD §5) for the same reason ProcessInfo does: it is produced here, and the
// fallback orchestration tests need to assert on it without importing the root
// package, which does not build on WSL.
type LaunchResult struct {
	ProcessID      string `json:"processId"`      // empty when Cancelled
	Elevated       bool   `json:"elevated"`       // launched through the runas path
	Cancelled      bool   `json:"cancelled"`      // the user declined the UAC prompt
	FirstElevation bool   `json:"firstElevation"` // first elevated launch of this installation this session
}

// ProcessInfo is the marshallable view of a Process exposed to the frontend.
// Process itself embeds *exec.Cmd (unexported fields, io.Reader/io.Writer
// fields, OS process handles) and carries no JSON tags, so it cannot cross
// the Wails binding boundary. ProcessInfo carries only what the frontend
// needs to render process state.
type ProcessInfo struct {
	ID              string              `json:"id"`
	Installation    config.Installation `json:"installation"`
	Region          string              `json:"region"`
	InstanceNumber  int                 `json:"instanceNumber"`
	InstallationKey string              `json:"installationKey"`
	PID             int                 `json:"pid,omitempty"`
	Elevated        bool                `json:"elevated"`
	StartTime       time.Time           `json:"startTime"`
	Status          string              `json:"status"`
	Error           *LaunchError        `json:"error,omitempty"`
	EndTime         *time.Time          `json:"endTime,omitempty"`
}

// ToInfo converts a Process into its marshallable ProcessInfo representation.
func (p *Process) ToInfo() ProcessInfo {
	info := ProcessInfo{
		ID:              p.ID,
		Installation:    p.Installation,
		Region:          p.Region,
		InstanceNumber:  p.InstanceNumber,
		InstallationKey: p.InstallationKey,
		StartTime:       p.StartTime,
		Status:          p.Status.String(),
		Error:           p.Error,
		EndTime:         p.EndTime,
	}
	info.Elevated = p.Elevated
	if w := p.exitWaiter(); w != nil {
		info.PID = w.PID()
	}
	return info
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
	// Appended, never inserted: LaunchErrorType is serialized as an integer in
	// LaunchError.Type, so moving an existing member relabels every error
	// already recorded against it.
	LaunchErrorElevationRequired
	LaunchErrorElevationCancelled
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
	case LaunchErrorElevationRequired:
		return "Elevation Required"
	case LaunchErrorElevationCancelled:
		return "Elevation Cancelled"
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
		config:            config,
		processes:         make(map[string]*Process),
		processCounter:    0,
		instanceCounters:  make(map[string]int),
		ctx:               ctx,
		cancelFunc:        cancel,
		iconExtractor:     iconExtractor,
		startUnelevated:   func(cmd *exec.Cmd) error { return cmd.Start() },
		elevationRequired: make(map[string]struct{}),
		elevatedLaunch:    elevatedLaunch,
		selfElevated:      IsProcessElevated,
	}
}

// IsProcessElevated reports whether atlas-tray is running with an elevated
// token. Memoized: a process's elevation cannot change during its lifetime, and
// both the frontend and the terminate guard ask repeatedly.
var IsProcessElevated = sync.OnceValue(isProcessElevated)

// RunasSelf relaunches exePath elevated through the shell's runas verb. Returns
// an ERROR_CANCELLED-bearing error if the user declines the prompt.
func RunasSelf(exePath string) error { return runasSelf(exePath) }

// needsElevation reports whether this installation is already known to
// require administrator rights in this session.
func (im *InstallationManager) needsElevation(installationKey string) bool {
	im.elevationLock.Lock()
	defer im.elevationLock.Unlock()

	_, known := im.elevationRequired[installationKey]
	return known
}

// markNeedsElevation records that this installation requires administrator
// rights. Called only after an elevated launch has actually succeeded, so a
// cancelled or failed attempt does not poison the set.
func (im *InstallationManager) markNeedsElevation(installationKey string) {
	im.elevationLock.Lock()
	defer im.elevationLock.Unlock()

	im.elevationRequired[installationKey] = struct{}{}
}

// UpdateConfig updates the configuration and reloads the installation manager
func (im *InstallationManager) UpdateConfig(config config.Config) {
	im.configLock.Lock()
	defer im.configLock.Unlock()

	im.config = config
	log.Printf("Installation manager configuration updated with %d regions", len(config))
}

// resolveInstallation copies the installation identified by region and index.
//
// The copy is the point: config.Installation is a flat struct of value fields,
// so this is a genuine snapshot and nothing downstream can observe a concurrent
// UpdateConfig mutating it mid-launch. That guarantee used to come from holding
// configLock for the whole of LaunchInstallation, which is exactly what a
// blocking UAC dialog made untenable.
func (im *InstallationManager) resolveInstallation(region string, installationIndex int) (config.Installation, error) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	installations, exists := im.config[region]
	if !exists {
		return config.Installation{}, fmt.Errorf("region '%s' not found", region)
	}

	if installationIndex < 0 || installationIndex >= len(installations) {
		return config.Installation{}, fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	return installations[installationIndex], nil
}

// buildCommand assembles the unelevated launch command.
//
// Deliberately not exec.CommandContext: a launched game is independent of the
// launcher (requirement 2.5), and binding it to the manager's context would
// kill it when the launcher exits. The context governs the manager's own
// goroutines only.
func buildCommand(installation config.Installation, workingDir string) (*exec.Cmd, error) {
	cmd := exec.Command(installation.Path)

	if installation.Args != "" {
		args, err := parseArguments(installation.Args)
		if err != nil {
			return nil, fmt.Errorf("%s: Failed to parse arguments '%s': %w", LaunchErrorInvalidArguments.String(), installation.Args, err)
		}
		cmd.Args = append(cmd.Args, args...)
	}

	cmd.Dir = workingDir

	// Configure process attributes based on platform (build-tagged; see
	// sysprocattr_windows.go / sysprocattr_other.go)
	configureDetachedProcess(cmd)

	return cmd, nil
}

// start launches the installation and returns a waiter for its termination,
// whether the launch was elevated, and whether this was the first elevated
// launch of this installation in this session.
//
// No lock may be held by the caller: the elevated path blocks for as long as
// the UAC consent dialog is on screen.
//
// A nil error is a guarantee of a non-nil waiter; callers rely on this and do
// not nil-check before calling waiter.PID().
func (im *InstallationManager) start(installation config.Installation, workingDir, installationKey string) (processWaiter, bool, bool, error) {
	// FR-14: an installation already known to need elevation skips the
	// attempt that is guaranteed to fail. FR-32: it is not a first elevation
	// either, so the informational toast does not repeat.
	if im.needsElevation(installationKey) {
		waiter, err := im.elevatedLaunch(installation, workingDir)
		if err != nil {
			return nil, false, false, err
		}
		return waiter, true, false, nil
	}

	cmd, err := buildCommand(installation, workingDir)
	if err != nil {
		return nil, false, false, err
	}

	err = im.startUnelevated(cmd)
	switch {
	case err == nil:
		// FR-16: nothing is recorded. When atlas-tray is itself elevated
		// this is the branch every launch takes, with no special-casing.
		return &cmdWaiter{cmd: cmd}, false, false, nil

	case !isElevationRequired(err):
		// FR-12: every other start failure keeps its existing behavior.
		return nil, false, false, err
	}

	// FR-11/FR-12: only error 740 gets here.
	waiter, elevErr := im.elevatedLaunch(installation, workingDir)
	if elevErr != nil {
		// A 1223 (user cancelled the UAC prompt) is returned un-joined and
		// un-categorized. errorHasCode uses errors.As, which stops at the
		// first match of the target type in the joined tree; err (740) is
		// the same type and would be visited first, so joining here would
		// make isElevationCancelled see 740 instead of 1223 and silently
		// break the cancellation path. Keep it bare.
		if isElevationCancelled(elevErr) {
			return nil, false, false, elevErr
		}
		// Any other elevated-launch failure joins with the original 740 so
		// categorizeStartupError still sees that elevation was required
		// (isElevationRequired matches via errors.Is through the join) while
		// the elevated attempt's own failure text is preserved in the
		// error's Message/Details.
		return nil, false, false, errors.Join(err, elevErr)
	}

	// FR-13: recorded only after the elevated launch actually succeeded.
	//
	// Known and accepted: two simultaneous first launches of the same
	// installation can both reach this point (both get 740, both elevate,
	// both mark needsElevation) and both return FirstElevation: true,
	// producing two identical toasts. Benign — the user already saw two UAC
	// prompts — and not worth serializing per key for.
	im.markNeedsElevation(installationKey)
	return waiter, true, true, nil
}

// errManagerShutDown reports that the manager stopped tracking processes
// before this launch could be registered. The message is user-facing: it must
// say what happened to the game, because the game itself was already started.
var errManagerShutDown = errors.New("the launcher is shutting down; the game was started but will no longer be tracked")

// trackProcess registers a freshly started process, unless the manager has
// already shut down.
//
// The shutdown check and the insert share one processLock hold, which is the
// whole point: Shutdown sets im.shutdown, snapshots and clears the map in a
// single critical section, so an insert either happens before that section
// (and is in the snapshot Shutdown cancels) or is refused here. There is no
// window in which a tracked process is invisible to Shutdown and therefore
// left with an uncancelled waiter.
func (im *InstallationManager) trackProcess(process *Process) error {
	im.processLock.Lock()
	defer im.processLock.Unlock()

	if im.shutdown {
		return errManagerShutDown
	}

	im.processes[process.ID] = process
	return nil
}

// LaunchInstallation launches a MapleStory installation by region and installation index.
//
// The phases matter. No lock is held during the start phase, because starting
// can block for as long as a UAC consent dialog is on screen, and holding
// configLock across that would stall every config reader in the application.
func (im *InstallationManager) LaunchInstallation(region string, installationIndex int) (LaunchResult, error) {
	// Phase 1 - resolve. configLock is held only long enough to copy.
	installation, err := im.resolveInstallation(region, installationIndex)
	if err != nil {
		return LaunchResult{}, err
	}

	// Phase 2 - validate. No locks held.
	if launchErr := im.validateInstallationForLaunch(installation); launchErr != nil {
		return LaunchResult{}, fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
	}

	// Validate the argument string here as well as in buildCommand, so a parse
	// failure produces its own specific message rather than being funnelled
	// through startup-error categorization.
	if installation.Args != "" {
		if _, parseErr := parseArguments(installation.Args); parseErr != nil {
			return LaunchResult{}, fmt.Errorf("%s: Failed to parse arguments '%s': %w", LaunchErrorInvalidArguments.String(), installation.Args, parseErr)
		}
	}

	workingDir := getExecutableDirectory(installation.Path)
	if _, statErr := os.Stat(workingDir); os.IsNotExist(statErr) {
		return LaunchResult{}, fmt.Errorf("%s: Working directory does not exist: %s", LaunchErrorDirectoryNotFound.String(), workingDir)
	}

	// Phase 3 - start. No locks held; this is where UAC may block.
	installationKey := fmt.Sprintf("%s_%s", region, installation.Name)

	waiter, elevated, firstElevation, err := im.start(installation, workingDir, installationKey)
	switch {
	case err != nil && isElevationCancelled(err):
		// FR-17/FR-33: the user declined the UAC prompt. That is a
		// deliberate choice, not a failure. Returning here, before phase 4,
		// is what keeps the instance counter and the process map untouched.
		return LaunchResult{Cancelled: true}, nil

	case err != nil:
		launchErr := im.categorizeStartupError(err, installation.Path)
		return LaunchResult{}, fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
	}

	// Phase 4 - track, monitor, and watch for an immediate failure.
	processCounter := atomic.AddUint64(&im.processCounter, 1)

	im.counterLock.Lock()
	instanceNumber := im.instanceCounters[installationKey] + 1
	im.instanceCounters[installationKey] = instanceNumber
	im.counterLock.Unlock()

	processID := fmt.Sprintf("%s_inst%d_proc%d", installationKey, instanceNumber, processCounter)

	process := &Process{
		ID:              processID,
		Installation:    installation,
		Region:          region,
		InstanceNumber:  instanceNumber,
		InstallationKey: installationKey,
		Cmd:             cmdOf(waiter),
		waiter:          waiter,
		Elevated:        elevated,
		StartTime:       time.Now(),
		Status:          ProcessStatusStarting,
	}

	if err := im.trackProcess(process); err != nil {
		// The manager shut down while this launch was in its start phase. The
		// game itself was already started and keeps running (requirement 2.5);
		// what we give up here is our handle on it. Release the waiter so its
		// OS handle and any parked wait goroutine are not stranded (FR-20),
		// and report the failure rather than returning a LaunchResult the
		// caller would read as a tracked, monitored success.
		if waiter != nil {
			waiter.Cancel()
		}
		log.Printf("Abandoned tracking of '%s' from region '%s' (Process ID: %s): %v",
			installation.Name, region, processID, err)
		return LaunchResult{}, err
	}

	log.Printf("Launched '%s' from region '%s' (PID: %d, Process ID: %s, elevated: %v)",
		installation.Name, region, waiter.PID(), processID, elevated)

	// Start enhanced monitoring with early failure detection. The waiter is
	// passed directly rather than re-derived from a fresh im.processes lookup:
	// see the comment on the not-found branch below for why that lookup alone
	// cannot be trusted to still find this entry.
	go im.monitorProcessWithEarlyFailureDetection(processID, waiter)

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
			return LaunchResult{}, fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
		}
		return LaunchResult{}, fmt.Errorf("Process failed to start successfully")
	}

	return LaunchResult{
		ProcessID:      processID,
		Elevated:       elevated,
		FirstElevation: firstElevation,
	}, nil
}

// cmdOf returns the *exec.Cmd behind a waiter, or nil for a waiter that has
// none. Process.Cmd is retained for the unelevated path and for the existing
// tests that reach into it; an elevated process legitimately has none.
func cmdOf(waiter processWaiter) *exec.Cmd {
	if w, ok := waiter.(*cmdWaiter); ok {
		return w.cmd
	}
	return nil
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

	// An unelevated process cannot terminate an elevated one; the attempt fails
	// silently. Say so instead of reporting a generic failure the user cannot
	// act on.
	if process.Elevated && !im.selfElevated() {
		return fmt.Errorf("'%s' is running with administrator rights and cannot be terminated "+
			"by an unelevated launcher. Restart atlas-tray as administrator, or close the game window.",
			process.Installation.Name)
	}

	// An elevated process has no *exec.Cmd (it was started via ShellExecuteEx,
	// which returns a handle rather than a Cmd), so it has no OS handle this
	// method can signal or kill.
	if process.Cmd == nil || process.Cmd.Process == nil {
		return fmt.Errorf("process %s has no terminable OS handle", processID)
	}

	// Attempt graceful termination
	if err := process.Cmd.Process.Signal(syscall.SIGTERM); err != nil {
		// If graceful termination fails, force kill
		if killErr := process.Cmd.Process.Kill(); killErr != nil {
			return fmt.Errorf("failed to terminate process: %v", killErr)
		}
	}

	log.Printf("Terminated process %s", processID)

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
	//
	// Marking the manager shut down, snapshotting the tracked processes and
	// clearing the map all happen in one critical section, and trackProcess
	// checks the same flag under the same lock. That is what makes the
	// launch/shutdown interleaving impossible rather than merely unlikely: a
	// launch either inserts before this section (and is therefore in the
	// snapshot, so its waiter is cancelled below) or observes shutdown == true
	// and never inserts at all (and cancels its own waiter). There is no third
	// ordering in which an inserted process is missing from the snapshot.
	//
	// Everything that reads a Process field happens inside that section too:
	// the monitor goroutine writes Status, EndTime and Error under processLock,
	// so reading them from the snapshot after the unlock would be a data race.
	// Only the waiters — which are immutable per process and whose Cancel is
	// safe to call concurrently with Wait — leave the section.
	im.processLock.Lock()
	im.shutdown = true
	trackedProcesses := im.processes
	im.processes = make(map[string]*Process)

	waiters := make([]processWaiter, 0, len(trackedProcesses))
	stillRunning := make([]string, 0, len(trackedProcesses))
	for id, process := range trackedProcesses {
		if w := process.exitWaiter(); w != nil {
			waiters = append(waiters, w)
		}
		if process.Status == ProcessStatusRunning || process.Status == ProcessStatusStarting {
			stillRunning = append(stillRunning, fmt.Sprintf("  - %s: %s (%s)", id, process.Installation.Name, process.Region))
		}
	}
	im.processLock.Unlock()

	if len(stillRunning) > 0 {
		log.Printf("Installation manager shutting down with %d processes still running", len(stillRunning))
		for _, line := range stillRunning {
			log.Println(line)
		}
	}

	// Release every in-flight wait, outside the lock: Cancel touches OS handles
	// and must not run under processLock. A handle wait that nobody stops
	// strands its goroutine and its OS handle for the lifetime of the game —
	// invisible in production, where the app is exiting anyway, but a real leak
	// in the in-process tests. Cancel does not terminate the game.
	for _, w := range waiters {
		w.Cancel()
	}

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

// FindInstallationIndex returns the index of the installation in region whose
// name and path match, or -1 and false if none does. Used to relocate a
// failed process's installation for retry, since a Process snapshot carries
// a copy of the installation rather than a live index into the config.
func (im *InstallationManager) FindInstallationIndex(region, name, path string) (int, bool) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	installations, exists := im.config[region]
	if !exists {
		return -1, false
	}

	for i, inst := range installations {
		if inst.Name == name && inst.Path == path {
			return i, true
		}
	}

	return -1, false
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
		return "", fmt.Errorf("failed to get icon for installation '%s': %w", installation.Name, err)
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
		return nil, fmt.Errorf("failed to extract icon for installation '%s': %w", installation.Name, err)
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
				errors = append(errors, fmt.Errorf("failed to terminate process %s: %w", processID, err))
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

	// Numeric classification runs BEFORE the substring ladder, and must stay
	// there. The ladder's first branch matches "permission" or "access", and a
	// localized ERROR_ELEVATION_REQUIRED message can contain either — which
	// would report an elevation failure as Permission Denied and prevent the
	// fallback from ever firing.
	switch {
	case isElevationRequired(err):
		errorType = LaunchErrorElevationRequired
		suggestion = "This installation requires administrator rights"

	case isElevationCancelled(err):
		errorType = LaunchErrorElevationCancelled
		suggestion = "Approve the User Account Control prompt to launch this installation"

	// Categorize based on error message content
	case strings.Contains(strings.ToLower(errorMsg), "permission") || strings.Contains(strings.ToLower(errorMsg), "access"):
		errorType = LaunchErrorPermissionDenied
		suggestion = "Check file permissions or try running as administrator"

	case strings.Contains(strings.ToLower(errorMsg), "not found") || strings.Contains(strings.ToLower(errorMsg), "no such file"):
		errorType = LaunchErrorExecutableNotFound
		suggestion = "Verify the executable path is correct"
		retryable = false

	case strings.Contains(strings.ToLower(errorMsg), "directory"):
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

	// An elevated process exits with a DWORD from GetExitCodeProcess, not an
	// *exec.ExitError. exitCoder covers both.
	var coder exitCoder
	if errors.As(err, &coder) {
		exitCode := coder.ExitCode()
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

// monitorProcessWithEarlyFailureDetection monitors a process with enhanced
// failure detection. waiter is the same waiter the caller just launched with;
// it is passed explicitly, not re-derived solely from an im.processes lookup,
// so a concurrent Shutdown that clears the map between the caller's insert and
// this goroutine's own lookup cannot cause the waiter to go uncancelled (see
// the not-found branch below).
func (im *InstallationManager) monitorProcessWithEarlyFailureDetection(processID string, waiter processWaiter) {
	// This goroutine is not called from anywhere that can recover an unhandled
	// panic - an uncaught panic here would take the whole process down with no
	// visible error (the tray app has no console). Recover, log, and let the
	// rest of the application keep running; this monitor is the only place
	// tracking the launched process's termination, so losing it loses status
	// updates for that one process, not the app.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Recovered from panic in monitorProcessWithEarlyFailureDetection for process %s: %v", processID, r)
		}
	}()

	im.processLock.RLock()
	process, exists := im.processes[processID]
	im.processLock.RUnlock()

	if !exists {
		// Shutdown can run to completion — snapshotting GetRunningProcesses,
		// finding nothing to cancel because this launch hadn't inserted yet,
		// then unconditionally clearing im.processes — entirely inside the
		// window between this launch's own insert and this goroutine's lookup
		// above. When that happens the launched game is still running and
		// independent (requirement 2.5), but nothing will ever call Wait() on
		// its behalf, so cancel the waiter here to release its OS handle and
		// any parked wait goroutine (FR-20) rather than stranding them for the
		// lifetime of the game.
		if waiter != nil {
			waiter.Cancel()
		}
		return
	}

	// Exit detection goes through the waiter so an elevated process — which has
	// no *exec.Cmd at all — feeds the same status transitions below. Re-derived
	// from the process found in the map (not the parameter) so tests that seed
	// im.processes directly, without going through LaunchInstallation, keep
	// working unchanged.
	waiter = process.exitWaiter()
	if waiter == nil {
		log.Printf("Process %s has no way to observe termination; stopping monitoring", processID)
		return
	}

	err := waiter.Wait()

	// errWaitAbandoned means this application stopped watching, not that the
	// process failed. Leave the status alone: the game is still running.
	if errors.Is(err, errWaitAbandoned) {
		log.Printf("Stopped monitoring process %s", processID)
		return
	}

	im.processLock.Lock()
	defer im.processLock.Unlock()

	now := time.Now()
	process.EndTime = &now

	// A process still in Starting when it terminated never got far enough to be
	// considered launched, so its failure is a startup failure.
	duringStartup := process.Status == ProcessStatusStarting

	if err != nil {
		process.Status = ProcessStatusFailed

		if duringStartup {
			process.Error = &LaunchError{
				Type:       LaunchErrorEarlyTermination,
				Message:    fmt.Sprintf("Process exited during startup: %v", err),
				Details:    "Process terminated during startup phase",
				Suggestion: "Check if all required game files and dependencies are present",
				Timestamp:  now,
				Retryable:  true,
			}
			log.Printf("Process %s (instance %d) exited during startup: %v", processID, process.InstanceNumber, err)
		} else {
			process.Error = im.categorizeRuntimeError(err)
			log.Printf("Process %s (instance %d) failed: %v", processID, process.InstanceNumber, err)
		}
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
