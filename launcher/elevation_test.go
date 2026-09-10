package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
)

// TestElevationErrorsAreClassifiedByCode proves classification reads the
// numeric errno, not the message text. Windows localizes error strings, so a
// substring match on them is unreliable — that is the whole point of FR-1.
func TestElevationErrorsAreClassifiedByCode(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		required  bool
		cancelled bool
	}{
		{
			name:     "bare errno 740",
			err:      syscall.Errno(740),
			required: true,
		},
		{
			name:     "PathError wrapping 740, as cmd.Start returns it",
			err:      &os.PathError{Op: "fork/exec", Path: `C:\game.exe`, Err: syscall.Errno(740)},
			required: true,
		},
		{
			name:     "fmt.Errorf wrapping a PathError wrapping 740",
			err:      fmt.Errorf("starting process: %w", &os.PathError{Err: syscall.Errno(740)}),
			required: true,
		},
		{
			name:      "bare errno 1223",
			err:       syscall.Errno(1223),
			cancelled: true,
		},
		{
			name:      "PathError wrapping 1223",
			err:       &os.PathError{Err: syscall.Errno(1223)},
			cancelled: true,
		},
		{
			name: "an error whose text mentions access is not an elevation error",
			err:  errors.New("access is denied"),
		},
		{
			name: "ERROR_ACCESS_DENIED (5) is not an elevation error",
			err:  syscall.Errno(5),
		},
		{
			name: "nil is not an elevation error",
			err:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isElevationRequired(tt.err); got != tt.required {
				t.Errorf("isElevationRequired(%v) = %v, want %v", tt.err, got, tt.required)
			}
			if got := isElevationCancelled(tt.err); got != tt.cancelled {
				t.Errorf("isElevationCancelled(%v) = %v, want %v", tt.err, got, tt.cancelled)
			}
		})
	}
}

// TestCategorizeStartupErrorPrefersElevationCodeOverSubstring is the
// discriminating test for the ordering hazard in categorizeStartupError: its
// existing first branch matches "permission" or "access", and a localized 740
// message plausibly contains either. Without the numeric check placed FIRST,
// this error is reported as Permission Denied and the fallback never fires.
func TestCategorizeStartupErrorPrefersElevationCodeOverSubstring(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	// A 740 whose text would otherwise trip the "access" substring branch.
	err := fmt.Errorf("fork/exec C:\\game.exe: access to the requested resource requires elevation: %w", syscall.Errno(740))

	launchErr := manager.categorizeStartupError(err, `C:\game.exe`)
	if launchErr.Type != LaunchErrorElevationRequired {
		t.Fatalf("categorizeStartupError type = %v (%s), want LaunchErrorElevationRequired",
			launchErr.Type, launchErr.Type.String())
	}
	if !launchErr.Retryable {
		t.Error("an elevation-required error must be retryable")
	}
}

func TestCategorizeStartupErrorClassifiesCancellation(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	launchErr := manager.categorizeStartupError(syscall.Errno(1223), `C:\game.exe`)
	if launchErr.Type != LaunchErrorElevationCancelled {
		t.Fatalf("categorizeStartupError type = %v (%s), want LaunchErrorElevationCancelled",
			launchErr.Type, launchErr.Type.String())
	}
}

// TestCategorizeStartupErrorPreservesExistingClassification pins the branches
// that existed before elevation was added, so the new first branch cannot
// silently change them.
func TestCategorizeStartupErrorPreservesExistingClassification(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	tests := []struct {
		name string
		err  error
		want LaunchErrorType
	}{
		{"permission", errors.New("permission denied"), LaunchErrorPermissionDenied},
		{"not found", errors.New("no such file or directory"), LaunchErrorExecutableNotFound},
		{"directory", errors.New("directory does not exist"), LaunchErrorDirectoryNotFound},
		{"unclassified", errors.New("something else went wrong"), LaunchErrorProcessStartFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := manager.categorizeStartupError(tt.err, "game.exe").Type; got != tt.want {
				t.Errorf("categorizeStartupError type = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestElevationErrorTypeOrdinalsAreAppended proves the new members went on the
// end. LaunchErrorType is serialized as an integer in LaunchError.Type, so
// inserting a member would silently relabel every previously recorded error.
func TestElevationErrorTypeOrdinalsAreAppended(t *testing.T) {
	if LaunchErrorDirectoryNotFound != 7 {
		t.Errorf("LaunchErrorDirectoryNotFound = %d, want 7 (an existing ordinal moved)", LaunchErrorDirectoryNotFound)
	}
	if LaunchErrorElevationRequired != 8 {
		t.Errorf("LaunchErrorElevationRequired = %d, want 8", LaunchErrorElevationRequired)
	}
	if LaunchErrorElevationCancelled != 9 {
		t.Errorf("LaunchErrorElevationCancelled = %d, want 9", LaunchErrorElevationCancelled)
	}
	if got := LaunchErrorElevationRequired.String(); got != "Elevation Required" {
		t.Errorf("LaunchErrorElevationRequired.String() = %q, want %q", got, "Elevation Required")
	}
	if got := LaunchErrorElevationCancelled.String(); got != "Elevation Cancelled" {
		t.Errorf("LaunchErrorElevationCancelled.String() = %q, want %q", got, "Elevation Cancelled")
	}
}

// fakeWaiter drives the monitor goroutine without a real OS process, which is
// how the elevated launch path's monitoring is tested on Linux.
type fakeWaiter struct {
	delay     time.Duration
	err       error
	pid       int
	cancelled chan struct{}
	once      sync.Once
}

func newFakeWaiter(delay time.Duration, err error, pid int) *fakeWaiter {
	return &fakeWaiter{delay: delay, err: err, pid: pid, cancelled: make(chan struct{})}
}

func (w *fakeWaiter) Wait() error {
	select {
	case <-time.After(w.delay):
		return w.err
	case <-w.cancelled:
		return errWaitAbandoned
	}
}

func (w *fakeWaiter) PID() int { return w.pid }

func (w *fakeWaiter) Cancel() { w.once.Do(func() { close(w.cancelled) }) }

// TestExitCodeErrorSatisfiesExitCoder proves an elevated process's exit code
// reaches categorizeRuntimeError, which previously type-asserted *exec.ExitError
// — a type no handle-waited process can ever produce.
func TestExitCodeErrorSatisfiesExitCoder(t *testing.T) {
	var err error = exitCodeError{code: 126}

	coder, ok := err.(exitCoder)
	if !ok {
		t.Fatal("exitCodeError does not satisfy exitCoder")
	}
	if coder.ExitCode() != 126 {
		t.Errorf("ExitCode() = %d, want 126", coder.ExitCode())
	}
	if got := err.Error(); got != "exit status 126" {
		t.Errorf("Error() = %q, want %q", got, "exit status 126")
	}
}

// TestCategorizeRuntimeErrorReadsElevatedExitCode is the discriminating test
// for widening the assertion: with the old err.(*exec.ExitError) assertion this
// falls through to "Process terminated unexpectedly" with no exit code at all.
func TestCategorizeRuntimeErrorReadsElevatedExitCode(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	launchErr := manager.categorizeRuntimeError(exitCodeError{code: 126})

	if launchErr.Type != LaunchErrorPermissionDenied {
		t.Errorf("Type = %v (%s), want LaunchErrorPermissionDenied", launchErr.Type, launchErr.Type.String())
	}
	if launchErr.Message != "Process terminated with exit code 126" {
		t.Errorf("Message = %q, want the exit-code message", launchErr.Message)
	}
}

// TestMonitorSurvivesNilCmd covers FR-18: an elevated Process has no *exec.Cmd,
// and the monitor used to call process.Cmd.Wait() unconditionally.
func TestMonitorSurvivesNilCmd(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	waiter := newFakeWaiter(10*time.Millisecond, exitCodeError{code: 1}, 4321)
	process := &Process{
		ID:              "p1",
		Installation:    config.Installation{Name: "Elevated", Path: `C:\game.exe`},
		Region:          "NA",
		InstanceNumber:  1,
		InstallationKey: "NA_Elevated",
		Cmd:             nil,
		waiter:          waiter,
		Elevated:        true,
		StartTime:       time.Now(),
		Status:          ProcessStatusRunning,
	}

	manager.processLock.Lock()
	manager.processes["p1"] = process
	manager.processLock.Unlock()

	manager.counterLock.Lock()
	manager.instanceCounters["NA_Elevated"] = 1
	manager.counterLock.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		manager.monitorProcessWithEarlyFailureDetection("p1", nil)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not return")
	}

	manager.processLock.RLock()
	defer manager.processLock.RUnlock()

	if process.Status != ProcessStatusFailed {
		t.Errorf("Status = %s, want Failed", process.Status.String())
	}
	if process.Error == nil {
		t.Fatal("Error is nil, want a categorized runtime error")
	}
	if process.EndTime == nil {
		t.Error("EndTime was not recorded")
	}
}

// TestToInfoReportsElevatedPIDWithoutCmd covers FR-22 and the nil-Cmd guard in
// ToInfo, which previously read PID only from p.Cmd.Process.Pid.
func TestToInfoReportsElevatedPIDWithoutCmd(t *testing.T) {
	process := &Process{
		ID:       "p1",
		Cmd:      nil,
		waiter:   newFakeWaiter(time.Hour, nil, 9876),
		Elevated: true,
		Status:   ProcessStatusRunning,
	}

	info := process.ToInfo()
	if info.PID != 9876 {
		t.Errorf("PID = %d, want 9876", info.PID)
	}
	if !info.Elevated {
		t.Error("Elevated = false, want true")
	}
}

// TestToInfoDefaultsElevatedToFalse pins the default for normal launches.
func TestToInfoDefaultsElevatedToFalse(t *testing.T) {
	process := &Process{ID: "p1", Status: ProcessStatusRunning}

	info := process.ToInfo()
	if info.Elevated {
		t.Error("Elevated = true for a normally launched process, want false")
	}
	if info.PID != 0 {
		t.Errorf("PID = %d for a process with no Cmd and no waiter, want 0", info.PID)
	}
}

// TestShutdownCancelsWaiters covers FR-20: a handle wait that nobody stops
// strands its goroutine and its handle for the lifetime of the game.
func TestShutdownCancelsWaiters(t *testing.T) {
	manager := NewInstallationManager(nil)

	waiter := newFakeWaiter(time.Hour, nil, 1)
	manager.processLock.Lock()
	manager.processes["p1"] = &Process{
		ID:     "p1",
		waiter: waiter,
		Status: ProcessStatusRunning,
	}
	manager.processLock.Unlock()

	waitReturned := make(chan error, 1)
	go func() { waitReturned <- waiter.Wait() }()

	manager.Shutdown()

	select {
	case err := <-waitReturned:
		if !errors.Is(err, errWaitAbandoned) {
			t.Errorf("Wait returned %v, want errWaitAbandoned", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not cancel the in-flight wait")
	}
}

// TestMonitorCancelsWaiterWhenProcessMissingFromMap covers FR-20 for the
// specific window Shutdown's own cancel loop cannot see: a launch whose
// process was inserted into im.processes, and then removed again (by a
// concurrent Shutdown that snapshotted GetRunningProcesses before the insert
// happened, then unconditionally cleared the map), before the monitor
// goroutine's own lookup runs. Reproduced deterministically, without racing
// the two goroutines against each other, by calling the monitor directly for
// a process ID that was never in the map while holding the waiter it would
// have been launched with.
func TestMonitorCancelsWaiterWhenProcessMissingFromMap(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	waiter := newFakeWaiter(time.Hour, nil, 4242)

	done := make(chan struct{})
	go func() {
		defer close(done)
		manager.monitorProcessWithEarlyFailureDetection("never-inserted", waiter)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not return")
	}

	select {
	case <-waiter.cancelled:
		// Cancelled, as required.
	default:
		t.Error("waiter was not cancelled when its process was missing from the map")
	}
}

// TestLaunchAfterShutdownCancelsWaiterAndTracksNothing covers the other half of
// FR-20's launch/shutdown interleaving: the map-HIT ordering, in which Shutdown
// snapshots the process map before a launch inserts, the launch then inserts,
// and Shutdown's cancel loop — walking the stale snapshot — never sees the new
// waiter. Because the monitor's own lookup does find the entry, its not-found
// cancel is skipped too, and the waiter blocks forever holding its OS handle
// and its cancel event.
//
// Driven deterministically rather than by racing: Shutdown runs to completion
// first, and the launch that follows stands in for the launch that lost the
// race. With the shutdown flag checked under the same processLock the insert
// takes, that launch cannot become a tracked-but-uncancelled process.
func TestLaunchAfterShutdownCancelsWaiterAndTracksNothing(t *testing.T) {
	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{{Name: "Game1", Path: sleepCmd, Args: "2"}}
	manager := NewInstallationManager(testConfig)

	waiter := newFakeWaiter(time.Hour, nil, 7788)
	manager.startUnelevated = func(cmd *exec.Cmd) error {
		return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
	}
	manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
		return waiter, nil
	}

	manager.Shutdown()

	// The game started (the waiter exists and its handle is open), so the
	// caller must be told the launch was abandoned rather than handed a
	// LaunchResult that reads as a tracked success.
	result, err := manager.LaunchInstallation("NA", 0)
	if err == nil {
		t.Fatalf("LaunchInstallation after Shutdown returned no error; result = %+v", result)
	}
	if !errors.Is(err, errManagerShutDown) {
		t.Errorf("LaunchInstallation error = %v, want errManagerShutDown", err)
	}
	if result.Cancelled || result.Elevated || result.FirstElevation {
		t.Errorf("result = %+v, want the zero LaunchResult", result)
	}

	select {
	case <-waiter.cancelled:
		// Cancelled, as required: the handle and any parked wait are released.
	default:
		t.Error("waiter of a launch that lost the shutdown race was not cancelled")
	}

	manager.processLock.RLock()
	tracked := len(manager.processes)
	manager.processLock.RUnlock()
	if tracked != 0 {
		t.Errorf("manager tracks %d processes after shutdown, want 0", tracked)
	}
}

// TestLaunchDoesNotHoldConfigLockWhileStarting is the regression test for the
// phase split. Before it, LaunchInstallation held configLock.RLock for its
// entire body via defer — so a blocking start (which is exactly what a UAC
// dialog is) stalled UpdateConfig and every other config reader for its
// duration.
func TestLaunchDoesNotHoldConfigLockWhileStarting(t *testing.T) {
	trueCmd, err := exec.LookPath("true")
	if err != nil {
		t.Skip("true command not available")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{{Name: "Game1", Path: trueCmd}}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	// Stand in for a UAC dialog: a start that blocks until released.
	release := make(chan struct{})
	startEntered := make(chan struct{})
	realStart := manager.startUnelevated
	manager.startUnelevated = func(cmd *exec.Cmd) error {
		close(startEntered)
		<-release
		return realStart(cmd)
	}

	launchDone := make(chan struct{})
	go func() {
		defer close(launchDone)
		_, _ = manager.LaunchInstallation("NA", 0)
	}()

	select {
	case <-startEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("launch never reached the start phase")
	}

	// The config lock must be free while the start blocks.
	updateDone := make(chan struct{})
	go func() {
		defer close(updateDone)
		manager.UpdateConfig(testConfig)
	}()

	select {
	case <-updateDone:
	case <-time.After(2 * time.Second):
		close(release)
		<-launchDone
		t.Fatal("UpdateConfig blocked while a launch was starting: configLock is still held across the start phase")
	}

	close(release)
	<-launchDone
}

// TestLaunchResultCarriesProcessID pins the new return shape for the
// ordinary, unelevated path.
func TestLaunchResultCarriesProcessID(t *testing.T) {
	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{{Name: "Game1", Path: sleepCmd, Args: "2"}}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	result, err := manager.LaunchInstallation("NA", 0)
	if err != nil {
		t.Fatalf("LaunchInstallation error = %v", err)
	}
	if result.ProcessID == "" {
		t.Error("ProcessID is empty")
	}
	if result.Elevated || result.Cancelled || result.FirstElevation {
		t.Errorf("unelevated launch produced %+v, want all flags false", result)
	}
}

// TestLaunchResultJSONTags pins the exact marshalled key names. The frontend
// consumes LaunchResult by field name over the Wails binding boundary, so a
// tag rename here would only surface as a silent runtime mismatch.
func TestLaunchResultJSONTags(t *testing.T) {
	result := LaunchResult{
		ProcessID:      "NA_Game1_inst1_proc1",
		Elevated:       true,
		Cancelled:      false,
		FirstElevation: true,
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("json.Marshal error = %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}

	for _, key := range []string{"processId", "elevated", "cancelled", "firstElevation"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("marshalled LaunchResult missing key %q; got keys %v", key, raw)
		}
	}
	if len(raw) != 4 {
		t.Errorf("marshalled LaunchResult has %d keys, want 4: %v", len(raw), raw)
	}

	// Distinct values per field, checked against the correct key, so a
	// swapped tag (e.g. elevated <-> cancelled) fails even though the key
	// set is unchanged.
	wantValues := map[string]string{
		"processId":      `"NA_Game1_inst1_proc1"`,
		"elevated":       "true",
		"cancelled":      "false",
		"firstElevation": "true",
	}
	for key, want := range wantValues {
		got, ok := raw[key]
		if !ok {
			continue // already reported above
		}
		if string(got) != want {
			t.Errorf("marshalled key %q = %s, want %s", key, got, want)
		}
	}
}

// TestElevationFallbackOrchestration drives the whole 740 decision tree through
// the injected seams, so the behavior the PRD cares about is verified on WSL
// rather than deferred to a manual Windows check.
func TestElevationFallbackOrchestration(t *testing.T) {
	newManager := func(t *testing.T) (*InstallationManager, *string) {
		t.Helper()
		sleepCmd, err := exec.LookPath("sleep")
		if err != nil {
			t.Skip("sleep command not available")
		}
		testConfig := make(config.Config)
		testConfig["NA"] = []config.Installation{{Name: "Game1", Path: sleepCmd, Args: "2"}}
		manager := NewInstallationManager(testConfig)
		t.Cleanup(manager.Shutdown)
		return manager, &sleepCmd
	}

	t.Run("740 falls back to the elevated path and reports first elevation", func(t *testing.T) {
		manager, _ := newManager(t)

		var unelevatedCalls, elevatedCalls int
		manager.startUnelevated = func(cmd *exec.Cmd) error {
			unelevatedCalls++
			return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
		}
		manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
			elevatedCalls++
			return newFakeWaiter(time.Hour, nil, 5150), nil
		}

		result, err := manager.LaunchInstallation("NA", 0)
		if err != nil {
			t.Fatalf("LaunchInstallation error = %v", err)
		}
		if unelevatedCalls != 1 || elevatedCalls != 1 {
			t.Errorf("calls: unelevated=%d elevated=%d, want 1 and 1", unelevatedCalls, elevatedCalls)
		}
		if !result.Elevated || !result.FirstElevation {
			t.Errorf("result = %+v, want Elevated and FirstElevation true", result)
		}
		if !manager.needsElevation("NA_Game1") {
			t.Error("the installation was not recorded as requiring elevation")
		}

		// FR-14 and FR-32: the second launch skips the doomed attempt and does
		// not repeat the first-elevation signal.
		result2, err := manager.LaunchInstallation("NA", 0)
		if err != nil {
			t.Fatalf("second LaunchInstallation error = %v", err)
		}
		if unelevatedCalls != 1 {
			t.Errorf("unelevated start was attempted again (%d calls); FR-14 requires skipping it", unelevatedCalls)
		}
		if elevatedCalls != 2 {
			t.Errorf("elevated calls = %d, want 2", elevatedCalls)
		}
		if !result2.Elevated {
			t.Error("second launch Elevated = false, want true")
		}
		if result2.FirstElevation {
			t.Error("second launch FirstElevation = true; the toast would repeat every launch")
		}
	})

	t.Run("a non-740 start error never reaches the elevated path", func(t *testing.T) {
		manager, _ := newManager(t)

		elevatedCalled := false
		manager.startUnelevated = func(cmd *exec.Cmd) error {
			return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(5)}
		}
		manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
			elevatedCalled = true
			return nil, nil
		}

		_, err := manager.LaunchInstallation("NA", 0)
		if err == nil {
			t.Fatal("LaunchInstallation succeeded, want an error")
		}
		if elevatedCalled {
			t.Error("the elevated path ran for a non-740 error; FR-12 restricts the fallback to 740")
		}
		if manager.needsElevation("NA_Game1") {
			t.Error("a failed launch recorded the installation as requiring elevation")
		}
	})

	t.Run("a successful unelevated start leaves the elevation set empty", func(t *testing.T) {
		manager, _ := newManager(t)

		elevatedCalled := false
		manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
			elevatedCalled = true
			return nil, nil
		}

		result, err := manager.LaunchInstallation("NA", 0)
		if err != nil {
			t.Fatalf("LaunchInstallation error = %v", err)
		}
		if elevatedCalled {
			t.Error("the elevated path ran for a successful normal start")
		}
		if result.Elevated || result.FirstElevation {
			t.Errorf("result = %+v, want both flags false", result)
		}
		if manager.needsElevation("NA_Game1") {
			t.Error("FR-16: the elevation set must stay empty when the normal start succeeds")
		}
	})

	t.Run("a declined UAC prompt cancels without an error or any tracking", func(t *testing.T) {
		manager, _ := newManager(t)

		manager.startUnelevated = func(cmd *exec.Cmd) error {
			return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
		}
		manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
			return nil, syscall.Errno(1223)
		}

		result, err := manager.LaunchInstallation("NA", 0)
		if err != nil {
			t.Fatalf("a declined prompt returned an error: %v (FR-33 requires no error toast)", err)
		}
		if !result.Cancelled {
			t.Error("result.Cancelled = false, want true")
		}
		if result.ProcessID != "" {
			t.Errorf("result.ProcessID = %q, want empty", result.ProcessID)
		}

		manager.processLock.RLock()
		trackedProcesses := len(manager.processes)
		manager.processLock.RUnlock()
		if trackedProcesses != 0 {
			t.Errorf("%d processes tracked after a cancelled launch, want 0", trackedProcesses)
		}

		manager.counterLock.RLock()
		counter := manager.instanceCounters["NA_Game1"]
		manager.counterLock.RUnlock()
		if counter != 0 {
			t.Errorf("instance counter = %d after a cancelled launch, want 0", counter)
		}

		if manager.needsElevation("NA_Game1") {
			t.Error("FR-17: a cancelled launch must not record the installation as requiring elevation")
		}
	})

	t.Run("a failed elevated launch joins both errors without poisoning the session", func(t *testing.T) {
		manager, _ := newManager(t)

		manager.startUnelevated = func(cmd *exec.Cmd) error {
			return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
		}
		manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
			return nil, syscall.Errno(5)
		}

		result, err := manager.LaunchInstallation("NA", 0)
		if err == nil {
			t.Fatal("LaunchInstallation succeeded, want an error")
		}
		if result != (LaunchResult{}) {
			t.Errorf("result = %+v, want the zero value", result)
		}
		if manager.needsElevation("NA_Game1") {
			t.Error("FR-17: a failed elevated launch must not record the installation as requiring elevation")
		}

		manager.processLock.RLock()
		trackedProcesses := len(manager.processes)
		manager.processLock.RUnlock()
		if trackedProcesses != 0 {
			t.Errorf("%d processes tracked after a failed elevated launch, want 0", trackedProcesses)
		}

		manager.counterLock.RLock()
		counter := manager.instanceCounters["NA_Game1"]
		manager.counterLock.RUnlock()
		if counter != 0 {
			t.Errorf("instance counter = %d after a failed elevated launch, want 0", counter)
		}

		// F1: the 740 that triggered the fallback must survive alongside the
		// elevated attempt's own failure, joined rather than discarded, so
		// categorizeStartupError still sees that elevation was required. The
		// error LaunchInstallation returns has already been formatted into a
		// user-facing string by categorizeStartupError, so the join is
		// verified directly on start()'s output, which is where F1 lives.
		installation, resolveErr := manager.resolveInstallation("NA", 0)
		if resolveErr != nil {
			t.Fatalf("resolveInstallation error = %v", resolveErr)
		}
		_, _, _, startErr := manager.start(installation, ".", "NA_Game1")
		if !errors.Is(startErr, syscall.Errno(740)) {
			t.Errorf("start error = %v, want it to satisfy errors.Is(err, syscall.Errno(740))", startErr)
		}
		if !errors.Is(startErr, syscall.Errno(5)) {
			t.Errorf("start error = %v, want it to satisfy errors.Is(err, syscall.Errno(5))", startErr)
		}
	})
}

// TestTerminateElevatedProcessFromUnelevatedLauncher covers FR-23. The
// underlying kill would fail silently, so a generic "failed to terminate"
// tells the user nothing they can act on.
func TestTerminateElevatedProcessFromUnelevatedLauncher(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	manager.selfElevated = func() bool { return false }

	manager.processLock.Lock()
	manager.processes["p1"] = &Process{
		ID:           "p1",
		Installation: config.Installation{Name: "MapleStory", Path: `C:\game.exe`},
		waiter:       newFakeWaiter(time.Hour, nil, 1234),
		Elevated:     true,
		Status:       ProcessStatusRunning,
	}
	manager.processLock.Unlock()

	err := manager.TerminateProcess("p1")
	if err == nil {
		t.Fatal("TerminateProcess succeeded, want the FR-23 error")
	}

	msg := err.Error()
	for _, want := range []string{"MapleStory", "administrator rights", "Restart atlas-tray as administrator"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q", msg, want)
		}
	}
}

// TestTerminateElevatedProcessFromElevatedLauncher proves the guard does not
// fire when termination would actually work.
func TestTerminateElevatedProcessFromElevatedLauncher(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	manager.selfElevated = func() bool { return true }

	manager.processLock.Lock()
	manager.processes["p1"] = &Process{
		ID:           "p1",
		Installation: config.Installation{Name: "MapleStory", Path: `C:\game.exe`},
		waiter:       newFakeWaiter(time.Hour, nil, 1234),
		Elevated:     true,
		Status:       ProcessStatusRunning,
	}
	manager.processLock.Unlock()

	err := manager.TerminateProcess("p1")
	if err == nil {
		t.Fatal("expected the no-OS-handle error, got success")
	}
	if strings.Contains(err.Error(), "administrator rights") {
		t.Errorf("the elevation guard fired for an elevated launcher: %v", err)
	}
}
