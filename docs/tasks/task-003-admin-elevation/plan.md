# Administrator Elevation for Launched Installations — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give atlas-tray a second, elevated launch path (`ShellExecuteEx` + `runas`) that the normal `cmd.Start()` path falls back to automatically on Win32 error 740, plus a "Restart as administrator" action in the tray and main window.

**Architecture:** Three structural moves carry the feature. (1) `LaunchInstallation` is split into resolve / validate / start / track phases so no lock is held while a UAC dialog is on screen. (2) A `processWaiter` interface gives "how do I learn this process exited" two implementations — `exec.Cmd.Wait` and `WaitForMultipleObjects` on a `ShellExecuteEx` handle — behind one monitor goroutine. (3) A mutex-guarded `elevationRequired` set on the manager remembers which installations need elevation for this session and doubles as the "already toasted" bookkeeping. The win32 code is confined to `launcher/elevate_windows.go` with a `!windows` stub alongside; the fallback *orchestration* is cross-platform and driven by injectable seams so it is fully testable on WSL.

**Tech Stack:** Go 1.24, `golang.org/x/sys/windows` v0.31.0, Wails v3 alpha.24, React + TypeScript + Tailwind + shadcn/ui, lucide-react.

**Spec:** `docs/tasks/task-003-admin-elevation/design.md` (requirements in `docs/tasks/task-003-admin-elevation/prd.md`)

## Global Constraints

- **Build tags are absolute.** No `golang.org/x/sys/windows` import, and no win32 call, may appear in a file Linux compiles. Every `_windows.go` file gets a `!windows` counterpart. `launcher` MUST stay fully buildable and testable on WSL.
- **Test command:** `go test -tags=dev ./launcher -count=1 -race`. The `-tags=dev` flag is mandatory — the default production tags expect embedded frontend assets that only exist after a frontend build.
- **Windows compile check on WSL:** `GOOS=windows go build ./launcher/` and `GOOS=windows go vet -tags=dev ./launcher/` both work in this environment and are the only way to type-check `_windows.go` files here. Run them for every task that touches a Windows-tagged file.
- **Pre-existing baseline:** the root package and `tray` do NOT build on WSL (missing `pkg-config` for the Wails webview cgo deps). That is not a regression you introduced. `go build ./launcher/... ./config/... ./validation/... ./icons/...` is the WSL-buildable subset. Do not make this worse.
- **No config schema change.** `CurrentConfigVersion`, `CurrentSettingsVersion`, and `config/migration.go` are untouched. The elevation set is in-memory only and is never persisted.
- **No raw Win32 error numbers reach the user.** Errors 740 and 1223 are translated into the outcomes in PRD §4.6; everything else keeps the existing `<Type>: <Message>` formatting.
- **Enum members are appended, never inserted.** `LaunchErrorDirectoryNotFound` must keep its current ordinal (7).
- **Launched games outlive the launcher.** A process handle is used only for waiting, never for termination on shutdown.
- **Correction to design §3.2:** the design asserts that `golang.org/x/sys/windows` provides `ShellExecuteEx`, `SHELLEXECUTEINFO`, and the `SEE_MASK_*` constants. **It does not.** v0.31.0 exposes only `ShellExecuteW` (no process handle out-parameter). `SHELLEXECUTEINFOW` and `ShellExecuteExW` must be hand-declared in `elevate_windows.go` (Task 3). Everything else the design names — `GetProcessId`, `GetExitCodeProcess`, `WaitForMultipleObjects`, `CreateEvent`, `SetEvent`, `CloseHandle`, `CoInitializeEx`, `CoUninitialize`, `OpenCurrentProcessToken`, `Token.IsElevated`, `COINIT_APARTMENTTHREADED`, `SW_SHOWNORMAL`, `INFINITE`, `WAIT_OBJECT_0`, `ERROR_ELEVATION_REQUIRED`, `ERROR_CANCELLED` — is present and verified in v0.31.0.
- **Commit attribution.** Every commit message ends with:
  `Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>`

---

## File Structure

| File | Build tag | Responsibility | Task |
|---|---|---|---|
| `launcher/elevation.go` | — | Numeric Win32 error classification (`isElevationRequired`, `isElevationCancelled`) | 1 |
| `launcher/elevation_test.go` | — | Classification, enum, waiter, orchestration, terminate-guard tests | 1, 2, 5, 6 |
| `launcher/manager.go` | — | Enum members, `processWaiter`/`cmdWaiter`/`exitCoder`/`exitCodeError`, `LaunchResult`, phase-split `LaunchInstallation`, elevation set, terminate guard | 1, 2, 4, 5, 6 |
| `launcher/elevate_windows.go` | `windows` | `ShellExecuteExW` runas launch, `elevatedWaiter`, `isProcessElevated`, `runasSelf` | 3 |
| `launcher/elevate_other.go` | `!windows` | Stubs returning `ErrElevationUnsupported`; `isProcessElevated` → false | 3 |
| `launcher/elevate_other_test.go` | `!windows` | Stub behavior | 3 |
| `launcher/elevate_windows_test.go` | `windows` | Argument escaping round trip, real token elevation check | 3 |
| `app.go` | — | `LaunchInstallation` returning `launcher.LaunchResult`, `IsElevated`, `RestartAsAdministrator`, `quitFunc` | 7 |
| `tray/tray.go` | — | Conditional "Restart as administrator" menu item | 8 |
| `main.go` | — | Wire `quitFunc` and the tray callback **before** `trayManager.Initialize()` | 8 |
| `frontend/src/App.tsx` | — | Consume `LaunchResult`, elevation toast, header restart button | 9 |
| `frontend/bindings/github.com/Chronicle20/atlas-tray/` | — | Regenerated | 9 |

---

### Task 1: Elevation error classification

Numeric, cross-platform classification of Win32 740 and 1223, plus the two new
enum members. Cross-platform rather than `!windows`-stubbed (a deliberate
reading of FR-4, design §4.1): a stub that hard-returns `false` on Linux makes
PRD Acceptance Criterion 2 untestable, and errnos 740/1223 are never produced by
Linux syscalls, so no real Linux error can be misclassified.

**Files:**
- Create: `launcher/elevation.go`
- Create: `launcher/elevation_test.go`
- Modify: `launcher/manager.go:104-138` (enum + `String()`), `launcher/manager.go:747-777` (`categorizeStartupError`)

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `func isElevationRequired(err error) bool`
  - `func isElevationCancelled(err error) bool`
  - `func errorHasCode(err error, code syscall.Errno) bool`
  - `const errElevationRequired = syscall.Errno(740)`, `const errElevationCancelled = syscall.Errno(1223)`
  - `LaunchErrorElevationRequired`, `LaunchErrorElevationCancelled` (`LaunchErrorType`)

- [x] **Step 1: Write the failing tests**

Create `launcher/elevation_test.go`:

```go
package launcher

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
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
```

- [x] **Step 2: Run the tests to verify they fail**

```bash
go test -tags=dev ./launcher -count=1 -run 'Elevation|CategorizeStartupError' -v
```

Expected: FAIL — `undefined: isElevationRequired`, `undefined: LaunchErrorElevationRequired`.

- [x] **Step 3: Create `launcher/elevation.go`**

```go
package launcher

import (
	"errors"
	"syscall"
)

// Win32 error numbers this application classifies by code rather than by
// message text. Windows localizes error strings, so substring matching on them
// is unreliable; these numbers are stable.
//
// This file is deliberately cross-platform rather than Windows-tagged. Linux
// syscalls never produce errno 740 or 1223, so nothing real is misclassified
// here, and keeping the classification portable is what lets the fallback
// orchestration be tested on WSL at all.
const (
	// errElevationRequired is ERROR_ELEVATION_REQUIRED. CreateProcess refuses
	// with this code when the target executable's manifest requests
	// requestedExecutionLevel="requireAdministrator" and the caller is not
	// elevated. CreateProcess has no way to raise the UAC prompt itself, which
	// is why a second launch path exists.
	errElevationRequired = syscall.Errno(740)

	// errElevationCancelled is ERROR_CANCELLED, returned by ShellExecuteEx when
	// the user declines the UAC consent dialog. This is a deliberate user
	// choice, not a failure.
	errElevationCancelled = syscall.Errno(1223)
)

// errorHasCode reports whether err, or any error it wraps, is the given Win32
// error number. cmd.Start returns *os.PathError wrapping a syscall.Errno and
// ShellExecuteEx failures surface as a bare syscall.Errno; errors.As covers
// both, plus *os.SyscallError, without special-casing any of them.
func errorHasCode(err error, code syscall.Errno) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == code
}

// isElevationRequired reports whether err is ERROR_ELEVATION_REQUIRED, meaning
// the target executable demands administrator rights that this process does not
// have. This is the sole trigger for the elevated launch fallback.
func isElevationRequired(err error) bool {
	return errorHasCode(err, errElevationRequired)
}

// isElevationCancelled reports whether err is ERROR_CANCELLED, meaning the user
// declined the UAC consent dialog.
func isElevationCancelled(err error) bool {
	return errorHasCode(err, errElevationCancelled)
}
```

- [x] **Step 4: Append the enum members in `launcher/manager.go`**

In the `const` block ending at `LaunchErrorDirectoryNotFound` (around line 115), append:

```go
	LaunchErrorDirectoryNotFound
	// Appended, never inserted: LaunchErrorType is serialized as an integer in
	// LaunchError.Type, so moving an existing member relabels every error
	// already recorded against it.
	LaunchErrorElevationRequired
	LaunchErrorElevationCancelled
```

In `LaunchErrorType.String()`, add before `default:`:

```go
	case LaunchErrorElevationRequired:
		return "Elevation Required"
	case LaunchErrorElevationCancelled:
		return "Elevation Cancelled"
```

- [x] **Step 5: Put the numeric check first in `categorizeStartupError`**

Replace the body of `categorizeStartupError` (`launcher/manager.go:748`) from its
`errorType := ...` declarations through the end of the substring ladder with:

```go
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
```

- [x] **Step 6: Run the tests to verify they pass**

```bash
go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
```

Expected: PASS for the whole `launcher` package (the pre-existing tests included), and a clean Windows cross-compile.

- [x] **Step 7: Commit**

```bash
git add launcher/elevation.go launcher/elevation_test.go launcher/manager.go
git commit -m "$(cat <<'EOF'
feat(launcher): classify Win32 elevation errors by numeric code

Adds isElevationRequired/isElevationCancelled reading syscall.Errno 740
and 1223 through errors.As, plus LaunchErrorElevationRequired and
LaunchErrorElevationCancelled appended to the enum. The numeric check runs
before categorizeStartupError's substring ladder, whose "access"/"permission"
branch would otherwise swallow a localized 740.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 2: `processWaiter` abstraction and nil-`Cmd`-safe process tracking

`Process.Cmd` is load-bearing in four places today and an elevated process will
not have one. This task introduces the interface that makes exit detection
strategy-agnostic, and removes every unguarded `Cmd` dereference. No behavior
changes for existing launches.

**Files:**
- Modify: `launcher/manager.go:34-81` (`Process`, `ProcessInfo`, `ToInfo`), `:274` (log line), `:355` (`TerminateProcess`), `:381-414` (`Shutdown`), `:762` (`categorizeRuntimeError`), `:824-908` (`monitorProcessWithEarlyFailureDetection`)
- Modify: `launcher/elevation_test.go`

**Interfaces:**
- Consumes: nothing from Task 1.
- Produces:
  - `type processWaiter interface { Wait() error; PID() int; Cancel() }`
  - `type cmdWaiter struct{ cmd *exec.Cmd }` implementing it
  - `type exitCoder interface{ ExitCode() int }`
  - `type exitCodeError struct{ code int }` with `Error() string` and `ExitCode() int`
  - `Process.waiter processWaiter` (unexported), `Process.Elevated bool`
  - `func (p *Process) exitWaiter() processWaiter`
  - `ProcessInfo.Elevated bool \`json:"elevated"\``
  - `var errWaitAbandoned = errors.New("stopped tracking process")`

- [x] **Step 1: Write the failing tests**

Append to `launcher/elevation_test.go`:

```go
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
		manager.monitorProcessWithEarlyFailureDetection("p1")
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
```

Add to the import block of `launcher/elevation_test.go`: `"sync"`, `"time"`, and
`"github.com/Chronicle20/atlas-tray/config"`.

- [x] **Step 2: Run the tests to verify they fail**

```bash
go test -tags=dev ./launcher -count=1 -run 'ExitCode|Monitor|ToInfo|ShutdownCancels' -v
```

Expected: FAIL — `undefined: errWaitAbandoned`, `unknown field waiter`, `unknown field Elevated`.

- [x] **Step 3: Add the waiter types to `launcher/manager.go`**

Insert after the `Process` struct definition:

```go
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
```

Add `"errors"` to the `launcher/manager.go` import block.

- [x] **Step 4: Add the fields and the `exitWaiter` accessor**

In `Process` (`launcher/manager.go:34`), after `Cmd *exec.Cmd`:

```go
	Cmd             *exec.Cmd           // The underlying command; nil for an elevated launch
	waiter          processWaiter       // How this process's termination is observed
	Elevated        bool                // Launched through the ShellExecuteEx runas path
```

In `ProcessInfo`, after `PID`:

```go
	Elevated        bool                `json:"elevated"`
```

Add, immediately after the `Process` struct:

```go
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
```

- [x] **Step 5: Remove the unguarded `Cmd` dereferences**

In `ToInfo` (`launcher/manager.go:65`), replace the `if p.Cmd != nil && p.Cmd.Process != nil` block with:

```go
	info.Elevated = p.Elevated
	if w := p.exitWaiter(); w != nil {
		info.PID = w.PID()
	}
	return info
```

In `monitorProcessWithEarlyFailureDetection` (`launcher/manager.go:837`), replace `err := process.Cmd.Wait()` with:

```go
	// Exit detection goes through the waiter so an elevated process — which has
	// no *exec.Cmd at all — feeds the same status transitions below.
	waiter := process.exitWaiter()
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
```

In `categorizeRuntimeError` (`launcher/manager.go:762`), replace
`if exitError, ok := err.(*exec.ExitError); ok {` and its first line with:

```go
	// An elevated process exits with a DWORD from GetExitCodeProcess, not an
	// *exec.ExitError. exitCoder covers both.
	var coder exitCoder
	if errors.As(err, &coder) {
		exitCode := coder.ExitCode()
```

Leave the rest of that block, including its `return`, unchanged. Remove the now-unused `"os/exec"` import only if nothing else in the file uses it — `cmdWaiter` does, so keep it.

In the launch log line (`launcher/manager.go:274`), replace `cmd.Process.Pid` with a waiter-derived PID; Task 4 rewrites this call site, so for now:

```go
	log.Printf("Launched '%s' from region '%s' (PID: %d, Process ID: %s)",
		installation.Name, region, process.exitWaiter().PID(), processID)
```

In `TerminateProcess` (`launcher/manager.go:355`), guard the dereference:

```go
	// An elevated process has no *exec.Cmd; see the guard added in Task 6.
	if process.Cmd == nil || process.Cmd.Process == nil {
		return fmt.Errorf("process %s has no terminable OS handle", processID)
	}

	if err := process.Cmd.Process.Signal(syscall.SIGTERM); err != nil {
```

(unindent the former `if process.Cmd.Process != nil {` body by one level and drop that `if`).

- [x] **Step 6: Cancel live waiters in `Shutdown`**

In `Shutdown` (`launcher/manager.go:381`), before the `im.processLock.Lock()` that
clears the map, add:

```go
	// Release every in-flight wait. A handle wait that nobody stops strands its
	// goroutine and its OS handle for the lifetime of the game — invisible in
	// production, where the app is exiting anyway, but a real leak in the
	// in-process tests. Cancel does not terminate the game.
	for id, process := range runningProcesses {
		if w := process.exitWaiter(); w != nil {
			w.Cancel()
		}
		_ = id
	}
```

- [x] **Step 7: Run the tests to verify they pass**

```bash
go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
```

Expected: PASS, including the pre-existing `manager_test.go`, `race_test.go`, `shutdown_test.go`, and `error_handling_test.go`.

- [x] **Step 8: Commit**

```bash
git add launcher/manager.go launcher/elevation_test.go
git commit -m "$(cat <<'EOF'
refactor(launcher): abstract exit detection behind processWaiter

Process.Cmd was dereferenced unguarded in ToInfo, the launch log line,
TerminateProcess, and the monitor goroutine. An elevated process has no
*exec.Cmd, so all four had to go. processWaiter gives exit detection two
implementations behind one monitor; exitCoder widens runtime error
categorization past *exec.ExitError; Shutdown now cancels in-flight waits.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 3: Platform elevation seams (`elevate_windows.go` / `elevate_other.go`)

The win32 half. Both files land together so the tree stays buildable for both
`GOOS` values at every commit — CI builds and tests on `windows-latest`, and a
task that leaves the Windows build broken is a task that breaks CI.

**Read `docs/tasks/task-003-admin-elevation/context.md` §"Verified x/sys symbols" before writing this file.** The design's claim that `x/sys/windows` supplies `ShellExecuteEx` is wrong; only `ShellExecuteW` exists, and it returns no process handle. `SHELLEXECUTEINFOW` and `ShellExecuteExW` are hand-declared below.

**Files:**
- Create: `launcher/elevate_windows.go` (`//go:build windows`)
- Create: `launcher/elevate_other.go` (`//go:build !windows`)
- Create: `launcher/elevate_windows_test.go` (`//go:build windows`)
- Create: `launcher/elevate_other_test.go` (`//go:build !windows`)
- Modify: `go.mod` (promote `golang.org/x/sys` from indirect to direct)

**Interfaces:**
- Consumes: `processWaiter`, `exitCodeError`, `errWaitAbandoned` (Task 2).
- Produces (both platforms, identical signatures):
  - `var ErrElevationUnsupported error`
  - `func elevatedLaunch(installation config.Installation, workingDir string) (processWaiter, error)`
  - `func isProcessElevated() bool`
  - `func runasSelf(exePath string) error`

- [x] **Step 1: Write the failing non-Windows test**

Create `launcher/elevate_other_test.go`:

```go
//go:build !windows

package launcher

import (
	"errors"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

// TestElevatedLaunchUnsupportedOnNonWindows covers FR-10. The stub exists so
// the launcher package compiles and tests on WSL, which is where this project
// is developed even though it ships only for Windows.
func TestElevatedLaunchUnsupportedOnNonWindows(t *testing.T) {
	waiter, err := elevatedLaunch(config.Installation{Name: "Game", Path: "/bin/true"}, "/bin")

	if waiter != nil {
		t.Error("elevatedLaunch returned a waiter on a non-Windows build")
	}
	if !errors.Is(err, ErrElevationUnsupported) {
		t.Errorf("elevatedLaunch error = %v, want ErrElevationUnsupported", err)
	}
}

func TestRunasSelfUnsupportedOnNonWindows(t *testing.T) {
	if err := runasSelf("/proc/self/exe"); !errors.Is(err, ErrElevationUnsupported) {
		t.Errorf("runasSelf error = %v, want ErrElevationUnsupported", err)
	}
}

func TestIsProcessElevatedFalseOnNonWindows(t *testing.T) {
	if isProcessElevated() {
		t.Error("isProcessElevated = true on a non-Windows build, want false")
	}
}
```

- [x] **Step 2: Run it to verify it fails**

```bash
go test -tags=dev ./launcher -count=1 -run 'NonWindows' -v
```

Expected: FAIL — `undefined: elevatedLaunch`, `undefined: ErrElevationUnsupported`.

- [x] **Step 3: Create `launcher/elevate_other.go`**

```go
//go:build !windows

package launcher

import (
	"errors"

	"github.com/Chronicle20/atlas-tray/config"
)

// ErrElevationUnsupported reports that this platform has no elevated launch
// path. atlas-tray ships for Windows only; these stubs exist so the launcher
// package builds and its tests run on the Linux/WSL machines it is developed on.
var ErrElevationUnsupported = errors.New("elevated launch is not supported on this platform")

// elevatedLaunch is unavailable off Windows. Elevation here would mean sudo or
// pkexec, which is explicitly out of scope.
func elevatedLaunch(installation config.Installation, workingDir string) (processWaiter, error) {
	return nil, ErrElevationUnsupported
}

// isProcessElevated always reports false off Windows: there is no UAC token to
// inspect, and reporting true would hide the "Restart as administrator" control
// that only makes sense on Windows anyway.
func isProcessElevated() bool { return false }

// runasSelf is unavailable off Windows.
func runasSelf(exePath string) error { return ErrElevationUnsupported }
```

- [x] **Step 4: Run the non-Windows test to verify it passes**

```bash
go test -tags=dev ./launcher -count=1 -run 'NonWindows' -v
```

Expected: PASS.

- [x] **Step 5: Create `launcher/elevate_windows.go`**

```go
//go:build windows

package launcher

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Chronicle20/atlas-tray/config"
	"golang.org/x/sys/windows"
)

// ErrElevationUnsupported mirrors the non-Windows declaration so callers can
// compare against it on either platform. It is never returned here.
var ErrElevationUnsupported = fmt.Errorf("elevated launch is not supported on this platform")

// SHELLEXECUTEINFOW and ShellExecuteExW are declared here rather than taken
// from golang.org/x/sys/windows: that package exposes only ShellExecuteW, which
// returns no process handle, so there is nothing to wait on. Field order and
// types below follow the Win32 header exactly; Go inserts the same alignment
// padding the C compiler does for the two pointer-sized fields that follow
// 32-bit ones (hwnd after fMask, hInstApp after nShow).
type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.Handle
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       windows.Handle
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      windows.Handle
	dwHotKey       uint32
	hIconOrMonitor windows.Handle
	hProcess       windows.Handle
}

const (
	// seeMaskNoCloseProcess makes ShellExecuteEx return a usable hProcess
	// rather than closing it immediately. Without it there is no way to detect
	// the elevated process exiting.
	seeMaskNoCloseProcess = 0x00000040
	// seeMaskFlagDDEWait lets any DDE conversation finish before returning.
	seeMaskFlagDDEWait = 0x00000100
	// SEE_MASK_NO_CONSOLE is deliberately NOT set (FR-6).
)

var (
	modshell32         = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx = modshell32.NewProc("ShellExecuteExW")
)

// shellExecuteRunas launches exePath elevated, raising the UAC consent dialog,
// and returns a process handle for it.
//
// The call is thread-affine: it needs an STA-initialized, OS-locked thread, so
// it runs on a dedicated goroutine and the result comes back over a buffered
// channel. The handle itself is process-wide and usable from any goroutine
// afterwards. This blocks for as long as the UAC dialog is on screen, which is
// why LaunchInstallation must hold no lock when it calls here.
func shellExecuteRunas(exePath, params, workingDir string) (windows.Handle, error) {
	type result struct {
		handle windows.Handle
		err    error
	}
	// Buffered so the goroutine never blocks on a caller that has gone away.
	resultCh := make(chan result, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// S_FALSE (1) means COM was already initialized on this thread, which
		// is a success that still requires a matching CoUninitialize.
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
			if errno, ok := err.(syscall.Errno); !ok || errno != 1 {
				resultCh <- result{err: fmt.Errorf("initializing COM for elevated launch: %w", err)}
				return
			}
		}
		defer windows.CoUninitialize()

		verb, err := windows.UTF16PtrFromString("runas")
		if err != nil {
			resultCh <- result{err: fmt.Errorf("encoding verb: %w", err)}
			return
		}
		file, err := windows.UTF16PtrFromString(exePath)
		if err != nil {
			resultCh <- result{err: fmt.Errorf("encoding executable path: %w", err)}
			return
		}
		var parameters *uint16
		if params != "" {
			parameters, err = windows.UTF16PtrFromString(params)
			if err != nil {
				resultCh <- result{err: fmt.Errorf("encoding arguments: %w", err)}
				return
			}
		}
		var directory *uint16
		if workingDir != "" {
			directory, err = windows.UTF16PtrFromString(workingDir)
			if err != nil {
				resultCh <- result{err: fmt.Errorf("encoding working directory: %w", err)}
				return
			}
		}

		info := shellExecuteInfoW{
			fMask:        seeMaskNoCloseProcess | seeMaskFlagDDEWait,
			lpVerb:       verb,
			lpFile:       file,
			lpParameters: parameters,
			lpDirectory:  directory,
			nShow:        windows.SW_SHOWNORMAL,
		}
		info.cbSize = uint32(unsafe.Sizeof(info))

		ret, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
		if ret == 0 {
			// callErr is always non-nil from LazyProc.Call; the errno it wraps
			// is what matters. ERROR_CANCELLED (1223) travels up from here and
			// is what tells the caller the user declined the prompt.
			resultCh <- result{err: callErr}
			return
		}
		if info.hProcess == 0 {
			resultCh <- result{err: fmt.Errorf("ShellExecuteEx returned no process handle for %s", exePath)}
			return
		}

		resultCh <- result{handle: info.hProcess}
	}()

	res := <-resultCh
	return res.handle, res.err
}

// elevatedWaiter observes an elevated process's termination through its handle.
type elevatedWaiter struct {
	handle windows.Handle
	// cancelEvent is a manual-reset event signaled on manager shutdown. Waiting
	// on {handle, cancelEvent} rather than handle alone is what stops the wait
	// goroutine and the handle from being stranded for the lifetime of the game.
	cancelEvent windows.Handle
	pid         int
	closeOnce   sync.Once
	cancelOnce  sync.Once
}

// Wait blocks until the elevated process exits or the manager cancels.
func (w *elevatedWaiter) Wait() error {
	defer w.closeHandles()

	event, err := windows.WaitForMultipleObjects(
		[]windows.Handle{w.handle, w.cancelEvent}, false, windows.INFINITE)
	if err != nil {
		return fmt.Errorf("waiting for elevated process: %w", err)
	}
	if event == windows.WAIT_OBJECT_0+1 {
		// The manager shut down. The game is still running; we simply stopped
		// watching it.
		return errWaitAbandoned
	}

	var code uint32
	if err := windows.GetExitCodeProcess(w.handle, &code); err != nil {
		return fmt.Errorf("reading elevated process exit code: %w", err)
	}
	if code != 0 {
		return exitCodeError{code: int(code)}
	}
	return nil
}

// PID returns the elevated process's ID, or 0 if GetProcessId failed at launch.
func (w *elevatedWaiter) PID() int { return w.pid }

// Cancel signals the wait to give up. Idempotent, and safe to call concurrently
// with Wait. It does not terminate the elevated process.
func (w *elevatedWaiter) Cancel() {
	w.cancelOnce.Do(func() {
		if err := windows.SetEvent(w.cancelEvent); err != nil {
			log.Printf("Failed to signal cancel event for elevated process %d: %v", w.pid, err)
		}
	})
}

// closeHandles closes both handles exactly once (FR-20).
func (w *elevatedWaiter) closeHandles() {
	w.closeOnce.Do(func() {
		if err := windows.CloseHandle(w.handle); err != nil {
			log.Printf("Failed to close elevated process handle for pid %d: %v", w.pid, err)
		}
		if err := windows.CloseHandle(w.cancelEvent); err != nil {
			log.Printf("Failed to close cancel event for pid %d: %v", w.pid, err)
		}
	})
}

// elevatedCommandLine validates installation.Args with the same parser the
// unelevated path uses, then re-quotes each argument with syscall.EscapeArg —
// the very function the Go runtime uses to build a CreateProcess command line.
// ShellExecuteEx hands lpParameters to the target through the same
// CommandLineToArgvW conventions, so the elevated child observes the identical
// argv the unelevated child would have.
//
// Passing installation.Args through raw would skip parseArguments, letting the
// elevated path silently accept an argument string the unelevated path rejects.
func elevatedCommandLine(args string) (string, error) {
	if args == "" {
		return "", nil
	}
	parsed, err := parseArguments(args)
	if err != nil {
		return "", fmt.Errorf("%s: Failed to parse arguments '%s': %w", LaunchErrorInvalidArguments.String(), args, err)
	}
	quoted := make([]string, len(parsed))
	for i, arg := range parsed {
		quoted[i] = syscall.EscapeArg(arg)
	}
	return strings.Join(quoted, " "), nil
}

// elevatedLaunch starts installation through the shell's runas verb, raising a
// UAC consent dialog, and returns a waiter for its termination.
func elevatedLaunch(installation config.Installation, workingDir string) (processWaiter, error) {
	params, err := elevatedCommandLine(installation.Args)
	if err != nil {
		return nil, err
	}

	handle, err := shellExecuteRunas(installation.Path, params, workingDir)
	if err != nil {
		return nil, err
	}

	// A manual-reset, initially-unsignaled event. Manual reset matters: an
	// auto-reset event would be consumed by whichever wait saw it first.
	cancelEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		if closeErr := windows.CloseHandle(handle); closeErr != nil {
			log.Printf("Failed to close elevated process handle after cancel-event failure: %v", closeErr)
		}
		return nil, fmt.Errorf("creating cancel event for elevated process: %w", err)
	}

	// A zero PID is tolerated rather than treated as a launch failure: the
	// handle, not the PID, is what exit detection needs.
	pid, err := windows.GetProcessId(handle)
	if err != nil {
		log.Printf("Could not resolve PID for elevated process %s: %v", installation.Path, err)
	}

	return &elevatedWaiter{
		handle:      handle,
		cancelEvent: cancelEvent,
		pid:         int(pid),
	}, nil
}

// isProcessElevated reports whether this process is running with an elevated
// token. A process's elevation cannot change during its lifetime.
func isProcessElevated() bool {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		log.Printf("Could not open the current process token to check elevation: %v", err)
		return false
	}
	defer token.Close()

	return token.IsElevated()
}

// runasSelf relaunches exePath elevated. The returned handle is dropped
// deliberately: this application does not track its own successor.
func runasSelf(exePath string) error {
	handle, err := shellExecuteRunas(exePath, "", "")
	if err != nil {
		return err
	}
	if err := windows.CloseHandle(handle); err != nil {
		log.Printf("Failed to close handle for the elevated relaunch: %v", err)
	}
	return nil
}
```

Add `"log"` to the import block of this file.

- [x] **Step 6: Promote `golang.org/x/sys` to a direct dependency**

```bash
go mod tidy
git diff go.mod
```

Expected: `golang.org/x/sys v0.31.0` moves out of the `// indirect` require block into the direct one. Do not upgrade the version.

- [x] **Step 7: Write the Windows-tagged tests**

Create `launcher/elevate_windows_test.go`:

```go
//go:build windows

package launcher

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestElevatedCommandLineRoundTrips proves an argument string survives
// parseArguments -> EscapeArg -> CommandLineToArgvW unchanged, so the elevated
// child sees the same argv the unelevated child would (FR-8). A path argument
// containing spaces is the case that breaks naive joining.
func TestElevatedCommandLineRoundTrips(t *testing.T) {
	tests := []struct {
		name string
		args string
		want []string
	}{
		{"empty", "", nil},
		{"simple", "-a -b", []string{"-a", "-b"}},
		{"quoted path with spaces", `"C:\Program Files\My Game\data" -windowed`, []string{`C:\Program Files\My Game\data`, "-windowed"}},
		{"embedded quote", `-title "Hello World"`, []string{"-title", "Hello World"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line, err := elevatedCommandLine(tt.args)
			if err != nil {
				t.Fatalf("elevatedCommandLine(%q) error = %v", tt.args, err)
			}
			if tt.want == nil {
				if line != "" {
					t.Fatalf("elevatedCommandLine(%q) = %q, want empty", tt.args, line)
				}
				return
			}

			// DecomposeCommandLine treats the first token as the program name,
			// which follows different quoting rules from the rest. Prepend a
			// placeholder and drop it, so only the parameter portion is checked.
			got, err := windows.DecomposeCommandLine("prog " + line)
			if err != nil {
				t.Fatalf("DecomposeCommandLine(%q) error = %v", line, err)
			}
			got = got[1:]

			if len(got) != len(tt.want) {
				t.Fatalf("round trip of %q gave %#v, want %#v", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("argv[%d] = %q, want %q (full: %#v)", i, got[i], tt.want[i], got)
				}
			}
		})
	}
}

// TestIsProcessElevatedQueriesRealToken does not assert a value — the test host
// may or may not be elevated. It asserts the call completes without panicking
// or leaking, which is what a hand-rolled token query can get wrong.
func TestIsProcessElevatedQueriesRealToken(t *testing.T) {
	first := isProcessElevated()
	second := isProcessElevated()

	if first != second {
		t.Errorf("isProcessElevated is not stable: %v then %v", first, second)
	}
	t.Logf("test host elevated: %v", first)
}

// TestShellExecuteInfoSizeMatchesArchitecture guards the hand-rolled struct
// against a field-order or padding mistake. ShellExecuteEx rejects a
// SHELLEXECUTEINFOW whose cbSize does not match what it expects, and a silently
// wrong layout is exactly the class of 32/64-bit breakage this repo has paid
// for before.
func TestShellExecuteInfoSizeMatchesArchitecture(t *testing.T) {
	var info shellExecuteInfoW
	got := int(unsafe.Sizeof(info))

	// 112 bytes on amd64/arm64, 60 on 386. atlas-tray ships 64-bit.
	want := 112
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 60
	}
	if got != want {
		t.Errorf("sizeof(SHELLEXECUTEINFOW) = %d, want %d", got, want)
	}
}
```

Add `"unsafe"` to this test file's import block.

- [x] **Step 8: Type-check the Windows files from WSL**

```bash
GOOS=windows go build ./launcher/
GOOS=windows go vet -tags=dev ./launcher/
go test -tags=dev ./launcher -count=1 -race
```

Expected: all clean. `GOOS=windows go vet` type-checks the Windows-tagged test file too — that is the only feedback available here for `elevate_windows_test.go`.

- [x] **Step 9: Commit**

```bash
git add launcher/elevate_windows.go launcher/elevate_other.go \
        launcher/elevate_windows_test.go launcher/elevate_other_test.go go.mod go.sum
git commit -m "$(cat <<'EOF'
feat(launcher): add ShellExecuteEx runas launch path

Windows-only elevated launch behind a !windows stub. SHELLEXECUTEINFOW and
ShellExecuteExW are hand-declared: x/sys/windows exposes only ShellExecuteW,
which returns no process handle. The call runs on an STA, OS-locked goroutine;
the returned handle is waited on alongside a cancel event so shutdown cannot
strand it. Arguments are validated with parseArguments then re-quoted with
syscall.EscapeArg so the elevated child sees the same argv.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 4: `LaunchResult` and the `LaunchInstallation` phase split

Behavior-preserving refactor. The current function holds `configLock.RLock()`
via `defer` across its whole body, including `cmd.Start()` and a 100 ms sleep.
Adding a UAC dialog under that lock would block `UpdateConfig`,
`GetInstallations`, and every other config reader for as long as the user stares
at the prompt — which the PRD's "Blocking" NFR forbids. No elevation logic yet;
that is Task 5.

**Files:**
- Modify: `launcher/manager.go:184-306` (`LaunchInstallation`)
- Modify: `launcher/manager_test.go` (7 call sites), `launcher/race_test.go` (2), `launcher/shutdown_test.go` (1)
- Modify: `launcher/elevation_test.go`

**Interfaces:**
- Consumes: `processWaiter`, `cmdWaiter` (Task 2).
- Produces:
  - `type LaunchResult struct { ProcessID string; Elevated bool; Cancelled bool; FirstElevation bool }` with `json` tags `processId`, `elevated`, `cancelled`, `firstElevation`
  - `func (im *InstallationManager) LaunchInstallation(region string, installationIndex int) (LaunchResult, error)`
  - `func (im *InstallationManager) resolveInstallation(region string, installationIndex int) (config.Installation, error)`
  - `func buildCommand(installation config.Installation, workingDir string) (*exec.Cmd, error)`
  - `func (im *InstallationManager) start(installation config.Installation, workingDir, installationKey string) (processWaiter, bool, bool, error)`

- [x] **Step 1: Write the failing lock-scope test**

Append to `launcher/elevation_test.go`. This is the only automated proof that a
UAC dialog cannot stall the app, and it is the regression test for this refactor:

```go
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
```

Add `"os/exec"` to `launcher/elevation_test.go`'s imports.

- [x] **Step 2: Run it to verify it fails**

```bash
go test -tags=dev ./launcher -count=1 -run 'ConfigLock|LaunchResult' -v
```

Expected: FAIL — `manager.startUnelevated undefined`, `result.ProcessID undefined`.

- [x] **Step 3: Add `LaunchResult` and the seam field**

In `launcher/manager.go`, after the `ProcessInfo` definition:

```go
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
```

In `InstallationManager` (`launcher/manager.go:21`), add:

```go
	// startUnelevated is the normal CreateProcess start, injectable so the
	// fallback orchestration can be driven from a Linux test without a win32
	// call. Defaulted in NewInstallationManager.
	startUnelevated func(cmd *exec.Cmd) error
```

In `NewInstallationManager`'s returned literal:

```go
		startUnelevated:  func(cmd *exec.Cmd) error { return cmd.Start() },
```

- [x] **Step 4: Split `LaunchInstallation` into phases**

Replace `LaunchInstallation` (`launcher/manager.go:184-306`) entirely with:

```go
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

// start launches the installation and returns a waiter for its termination.
// Task 5 gives this the elevation fallback; for now it is the normal path only.
func (im *InstallationManager) start(installation config.Installation, workingDir, installationKey string) (processWaiter, bool, bool, error) {
	cmd, err := buildCommand(installation, workingDir)
	if err != nil {
		return nil, false, false, err
	}

	if err := im.startUnelevated(cmd); err != nil {
		return nil, false, false, err
	}

	return &cmdWaiter{cmd: cmd}, false, false, nil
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
	if err != nil {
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

	im.processLock.Lock()
	im.processes[processID] = process
	im.processLock.Unlock()

	log.Printf("Launched '%s' from region '%s' (PID: %d, Process ID: %s, elevated: %v)",
		installation.Name, region, waiter.PID(), processID, elevated)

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
```

- [x] **Step 5: Update the 14 test call sites**

`launcher/race_test.go:68` and `:97` already discard the first return value — no change needed, but re-run them.

`launcher/shutdown_test.go:55`:

```go
	launchResult, err := manager.LaunchInstallation("NA", 0)
	...
	processID := launchResult.ProcessID
```

(keep the surrounding assertions; introduce `processID` so the rest of the test is untouched).

`launcher/manager_test.go:259`, `:265`, `:271` discard the first value — unchanged.

`launcher/manager_test.go:614`:

```go
			result, err := manager.LaunchInstallation("NA", 0) // Game1
			processIDs[i] = result.ProcessID
```

`launcher/manager_test.go:674-676`:

```go
		result1, err1 := manager.LaunchInstallation("NA", 0)  // Game1
		result2, err2 := manager.LaunchInstallation("NA", 1)  // Game2
		result3, err3 := manager.LaunchInstallation("KMS", 0) // Game3
		processID1, processID2, processID3 := result1.ProcessID, result2.ProcessID, result3.ProcessID
```

`launcher/manager_test.go:742`, `:750`, `:756`, `:801`: in each, rename the first
return to `result` and add `processID := result.ProcessID` immediately after the
error check, leaving the rest of each test as-is.

- [x] **Step 6: Run the full suite**

```bash
go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
```

Expected: PASS, including `TestLaunchDoesNotHoldConfigLockWhileStarting`.

- [x] **Step 7: Commit**

```bash
git add launcher/manager.go launcher/manager_test.go launcher/race_test.go \
        launcher/shutdown_test.go launcher/elevation_test.go
git commit -m "$(cat <<'EOF'
refactor(launcher): split LaunchInstallation into phases, return LaunchResult

The function held configLock.RLock via defer across its whole body, including
cmd.Start and a 100ms sleep. A UAC dialog under that lock would stall every
config reader for as long as the prompt is on screen. Resolve now copies the
installation under a brief lock and releases it; validate, start, and track run
lock-free. Return type becomes LaunchResult so later work can report elevation
and cancellation without string-matching an error.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 5: Automatic 740 fallback and the session elevation set

**Files:**
- Modify: `launcher/manager.go` (`InstallationManager` fields, `NewInstallationManager`, `start`, `LaunchInstallation`)
- Modify: `launcher/elevation_test.go`
- Modify: `launcher/race_test.go`

**Interfaces:**
- Consumes: `isElevationRequired`/`isElevationCancelled` (Task 1), `elevatedLaunch` (Task 3), `start`/`LaunchResult` (Task 4).
- Produces:
  - `InstallationManager.elevationRequired map[string]struct{}`, `elevationLock sync.Mutex`
  - `InstallationManager.elevatedLaunch func(config.Installation, string) (processWaiter, error)` (seam)
  - `func (im *InstallationManager) needsElevation(installationKey string) bool`
  - `func (im *InstallationManager) markNeedsElevation(installationKey string)`

- [x] **Step 1: Write the failing tests**

Append to `launcher/elevation_test.go`:

```go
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
}
```

Append to `launcher/race_test.go`:

```go
// TestElevationSetIsRaceFree drives concurrent launches through the elevation
// fallback so -race sees the elevationRequired map from many goroutines at once.
func TestElevationSetIsRaceFree(t *testing.T) {
	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available, skipping race test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "Elevated1", Path: sleepCmd, Args: "1"},
		{Name: "Elevated2", Path: sleepCmd, Args: "1"},
	}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	manager.startUnelevated = func(cmd *exec.Cmd) error {
		return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
	}
	manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
		return &noopWaiter{done: make(chan struct{})}, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, _ = manager.LaunchInstallation("NA", index%2)
		}(i)
	}
	wg.Wait()

	if !manager.needsElevation("NA_Elevated1") || !manager.needsElevation("NA_Elevated2") {
		t.Error("concurrent elevated launches did not record both installations")
	}
}

// noopWaiter stands in for an elevated process that stays alive until cancelled.
type noopWaiter struct {
	done chan struct{}
	once sync.Once
}

func (w *noopWaiter) Wait() error { <-w.done; return errWaitAbandoned }
func (w *noopWaiter) PID() int    { return 0 }
func (w *noopWaiter) Cancel()     { w.once.Do(func() { close(w.done) }) }
```

Add `"os"` and `"syscall"` to `launcher/race_test.go`'s imports.

- [x] **Step 2: Run the tests to verify they fail**

```bash
go test -tags=dev ./launcher -count=1 -run 'ElevationFallback|ElevationSetIsRaceFree' -v
```

Expected: FAIL — `manager.elevatedLaunch undefined`, `manager.needsElevation undefined`.

- [x] **Step 3: Add the elevation set and the elevated seam**

In `InstallationManager`:

```go
	// elevationRequired remembers which installations Windows refused to start
	// unelevated, so subsequent launches skip the doomed CreateProcess attempt.
	// In-memory and per-process by design (PRD §6): persisting it would mean a
	// config migration, and the cost of not persisting it is one wasted start
	// per installation per session.
	elevationRequired map[string]struct{}
	elevationLock     sync.Mutex

	// elevatedLaunch is the ShellExecuteEx runas path, injectable so the
	// fallback orchestration can be driven from a Linux test.
	elevatedLaunch func(installation config.Installation, workingDir string) (processWaiter, error)
```

In `NewInstallationManager`'s returned literal:

```go
		elevationRequired: make(map[string]struct{}),
		elevatedLaunch:    elevatedLaunch,
```

Add after `NewInstallationManager`:

```go
// needsElevation reports whether this installation is already known to require
// administrator rights in this session.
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
```

- [x] **Step 4: Give `start` the fallback**

Replace the `start` body from Task 4 with:

```go
// start launches the installation and returns a waiter for its termination,
// whether the launch was elevated, and whether this was the first elevated
// launch of this installation in this session.
//
// No lock may be held by the caller: the elevated path blocks for as long as
// the UAC consent dialog is on screen.
func (im *InstallationManager) start(installation config.Installation, workingDir, installationKey string) (processWaiter, bool, bool, error) {
	// FR-14: an installation already known to need elevation skips the attempt
	// that is guaranteed to fail. FR-32: it is not a first elevation either, so
	// the informational toast does not repeat.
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
		// FR-16: nothing is recorded. When atlas-tray is itself elevated this
		// is the branch every launch takes, with no special-casing.
		return &cmdWaiter{cmd: cmd}, false, false, nil

	case !isElevationRequired(err):
		// FR-12: every other start failure keeps its existing behavior.
		return nil, false, false, err
	}

	// FR-11/FR-12: only error 740 gets here.
	waiter, elevErr := im.elevatedLaunch(installation, workingDir)
	if elevErr != nil {
		return nil, false, false, elevErr
	}

	// FR-13: recorded only after the elevated launch actually succeeded.
	im.markNeedsElevation(installationKey)
	return waiter, true, true, nil
}
```

- [x] **Step 5: Handle cancellation in `LaunchInstallation`**

In phase 3 of `LaunchInstallation`, replace the error branch with:

```go
	waiter, elevated, firstElevation, err := im.start(installation, workingDir, installationKey)
	switch {
	case err != nil && isElevationCancelled(err):
		// FR-17/FR-33: the user declined the UAC prompt. That is a deliberate
		// choice, not a failure. Returning here, before phase 4, is what keeps
		// the instance counter and the process map untouched.
		return LaunchResult{Cancelled: true}, nil

	case err != nil:
		launchErr := im.categorizeStartupError(err, installation.Path)
		return LaunchResult{}, fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)
	}
```

- [x] **Step 6: Run the tests to verify they pass**

```bash
go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
git add launcher/manager.go launcher/elevation_test.go launcher/race_test.go
git commit -m "$(cat <<'EOF'
feat(launcher): retry through the elevated path on Win32 error 740

The fallback is automatic and needs no configuration. A successful elevated
retry records the installation in a mutex-guarded, in-memory set so subsequent
launches skip the doomed CreateProcess; a declined UAC prompt returns
Cancelled with no error, no tracked process, and no counter increment.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 6: `TerminateProcess` guard for elevated targets

An unelevated launcher cannot terminate an elevated process; the attempt fails
silently. FR-23 requires an actionable error instead.

Note the deliberate deferral recorded in design §4.5: handle-based termination
for elevated processes is **out of scope**. There is no process-list UI today,
so no user path reaches `TerminateProcess` for an elevated process; the guard
exists to make a future UI correct.

**Files:**
- Modify: `launcher/manager.go` (`InstallationManager` field, `NewInstallationManager`, `TerminateProcess`)
- Modify: `launcher/elevation_test.go`

**Interfaces:**
- Consumes: `Process.Elevated` (Task 2), `isProcessElevated` (Task 3).
- Produces: `InstallationManager.selfElevated func() bool` (seam, defaults to `isProcessElevated`).

- [x] **Step 1: Write the failing tests**

Append to `launcher/elevation_test.go`:

```go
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
```

Add `"strings"` to `launcher/elevation_test.go`'s imports.

- [x] **Step 2: Run the tests to verify they fail**

```bash
go test -tags=dev ./launcher -count=1 -run 'TerminateElevated' -v
```

Expected: FAIL — `manager.selfElevated undefined`.

- [x] **Step 3: Add the seam and the guard**

In `InstallationManager`:

```go
	// selfElevated reports whether atlas-tray itself is running elevated.
	// Injectable because the real implementation hard-returns false on Linux,
	// which would make the terminate guard untestable there.
	selfElevated func() bool
```

In `NewInstallationManager`'s returned literal:

```go
		selfElevated: isProcessElevated,
```

In `TerminateProcess`, immediately after the `process.Status != ProcessStatusRunning` check:

```go
	// An unelevated process cannot terminate an elevated one; the attempt fails
	// silently. Say so instead of reporting a generic failure the user cannot
	// act on.
	if process.Elevated && !im.selfElevated() {
		return fmt.Errorf("'%s' is running with administrator rights and cannot be terminated "+
			"by an unelevated launcher. Restart atlas-tray as administrator, or close the game window.",
			process.Installation.Name)
	}
```

- [x] **Step 4: Run the tests to verify they pass**

```bash
go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add launcher/manager.go launcher/elevation_test.go
git commit -m "$(cat <<'EOF'
feat(launcher): refuse to terminate an elevated process unelevated

The kill would fail silently. Return an actionable error naming the
installation and the two ways out instead.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 7: Binding surface — `LaunchResult`, `IsElevated`, `RestartAsAdministrator`

Nothing in this task compiles or tests on WSL (the root package needs
`pkg-config` for the Wails webview cgo deps). Verify with `gofmt -l` and
`GOOS=windows go vet` — which also cannot link the root package here. **State
plainly in the task report that the root package was not compiled locally and
that CI on `windows-latest` is the first real check.**

**Files:**
- Modify: `app.go:17-23` (`App` struct), `:288-303` (`LaunchInstallation`), `:488-519` (`RetryFailedProcess`); add `IsElevated`, `RestartAsAdministrator`, `SetQuitFunc`
- Modify: `launcher/manager.go` (export `IsProcessElevated`, `RunasSelf`)
- Modify: `launcher/elevation.go` (export `IsElevationCancelled`)

**Interfaces:**
- Consumes: `launcher.LaunchResult` (Task 4), `isProcessElevated`/`runasSelf` (Task 3).
- Produces:
  - `func launcher.IsProcessElevated() bool` (memoized)
  - `func launcher.RunasSelf(exePath string) error`
  - `func launcher.IsElevationCancelled(err error) bool`
  - `func (a *App) LaunchInstallation(region string, installationIndex int) (launcher.LaunchResult, error)`
  - `func (a *App) IsElevated() bool`
  - `func (a *App) RestartAsAdministrator() error`
  - `func (a *App) SetQuitFunc(quit func())`

- [x] **Step 1: Export the three launcher entry points**

Add to `launcher/elevation.go`:

```go
// IsElevationCancelled reports whether err represents a declined UAC prompt.
// Exported for app.go, which must treat a declined restart as a no-op rather
// than an error.
func IsElevationCancelled(err error) bool { return isElevationCancelled(err) }
```

Add to `launcher/manager.go`:

```go
// IsProcessElevated reports whether atlas-tray is running with an elevated
// token. Memoized: a process's elevation cannot change during its lifetime, and
// both the frontend and the terminate guard ask repeatedly.
var IsProcessElevated = sync.OnceValue(isProcessElevated)

// RunasSelf relaunches exePath elevated through the shell's runas verb. Returns
// an ERROR_CANCELLED-bearing error if the user declines the prompt.
func RunasSelf(exePath string) error { return runasSelf(exePath) }
```

In `NewInstallationManager`, change the `selfElevated` default from
`isProcessElevated` to `IsProcessElevated` so the memoized value is shared.

- [x] **Step 2: Add `quitFunc` to `App` and change `LaunchInstallation`**

In the `App` struct (`app.go:17`):

```go
	// quitFunc shuts the application down. Injected from main.go rather than
	// captured, so the pre-Run window and the tests have a safe nil to check.
	quitFunc func()
```

Add near `SetTrayManager`:

```go
// SetQuitFunc registers the application shutdown function. main.go must call
// this before trayManager.Initialize(), which builds the menu.
func (a *App) SetQuitFunc(quit func()) {
	a.quitFunc = quit
}
```

Replace `LaunchInstallation` (`app.go:288-303`):

```go
// LaunchInstallation launches a MapleStory installation by region and installation index.
//
// The LaunchResult, not the error, is how the frontend distinguishes a normal
// launch from an elevated one from a cancelled one — string-matching an error
// message for that would break the moment Windows localizes it.
func (a *App) LaunchInstallation(region string, installationIndex int) (launcher.LaunchResult, error) {
	if a.installationManager == nil {
		return launcher.LaunchResult{}, fmt.Errorf("installation manager not initialized")
	}

	log.Printf("Launching installation %d from region '%s'", installationIndex, region)
	result, err := a.installationManager.LaunchInstallation(region, installationIndex)
	if err != nil {
		log.Printf("Failed to launch installation: %v", err)
		return launcher.LaunchResult{}, err
	}

	if result.Cancelled {
		log.Printf("Launch of installation %d from region '%s' was cancelled at the UAC prompt", installationIndex, region)
		return result, nil
	}

	log.Printf("Successfully launched installation with process ID: %s (elevated: %v)", result.ProcessID, result.Elevated)
	return result, nil
}
```

Change `RetryFailedProcess`'s signature and its three early returns
(`app.go:489`, `:493`, `:498`, `:505`, `:511`) from `("", ...)` to
`(launcher.LaunchResult{}, ...)`:

```go
func (a *App) RetryFailedProcess(processID string) (launcher.LaunchResult, error) {
```

- [x] **Step 3: Add `IsElevated` and `RestartAsAdministrator`**

Add to `app.go` after `TerminateProcess`:

```go
// IsElevated reports whether atlas-tray is running with administrator rights.
// Always false on non-Windows builds.
func (a *App) IsElevated() bool {
	return launcher.IsProcessElevated()
}

// RestartAsAdministrator relaunches atlas-tray elevated and shuts this instance
// down.
//
// The ordering is the requirement: the elevated instance is confirmed started
// before quitFunc runs, so a declined prompt leaves the user with a running
// launcher rather than none at all. A declined prompt returns nil (FR-29) —
// cancellation is not an error condition, and callers must not read nil as
// "the restart happened": on success this process is already exiting.
func (a *App) RestartAsAdministrator() error {
	if launcher.IsProcessElevated() {
		log.Println("RestartAsAdministrator called while already elevated; nothing to do")
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot determine own executable path: %w", err)
	}

	if err := launcher.RunasSelf(exePath); err != nil {
		if launcher.IsElevationCancelled(err) {
			log.Println("Elevated restart declined at the UAC prompt; continuing unelevated")
			return nil
		}
		return fmt.Errorf("failed to restart as administrator: %w", err)
	}

	if a.quitFunc == nil {
		return fmt.Errorf("elevated instance started but this instance cannot shut down: no quit function registered")
	}

	// The existing shutdown sequence persists window state and settings, and
	// deliberately leaves launched games running.
	log.Println("Elevated instance started; shutting this one down")
	a.quitFunc()
	return nil
}
```

Add `"os"` to `app.go`'s import block.

- [x] **Step 4: Verify formatting and vet what can be vetted**

```bash
gofmt -l app.go launcher/
go build ./launcher/
GOOS=windows go build ./launcher/
go vet ./launcher/
```

Expected: `gofmt -l` prints nothing; the launcher builds for both platforms.
`go build ./...` will still fail on the root package for the pre-existing
`pkg-config` reason — confirm the failure text is the cgo/pkg-config one and not
a compile error in your changes.

- [x] **Step 5: Commit**

```bash
git add app.go launcher/manager.go launcher/elevation.go
git commit -m "$(cat <<'EOF'
feat(app): expose LaunchResult, IsElevated, and RestartAsAdministrator

LaunchInstallation now returns launcher.LaunchResult so the frontend can tell a
normal launch from an elevated one from a cancelled one without parsing error
text. RestartAsAdministrator confirms the elevated instance started before
quitting this one, and treats a declined prompt as a no-op.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 8: Tray menu item and `main.go` wiring

**The single most likely place to get this feature silently wrong.**
`trayManager.Initialize()` runs at `main.go:78`, and it builds the menu inside
that call — but `appService.SetTrayManager(trayManager)` is not until `:106`.
The callback and `quitFunc` must be wired **before** `Initialize()`. Getting
this wrong produces a menu item that simply never appears, with no error
anywhere.

**Files:**
- Modify: `tray/tray.go:33-39` (`TrayManager` struct), `:63-124` (`Initialize`); add `SetRestartAsAdministratorCallback`
- Modify: `main.go:76-80`

**Interfaces:**
- Consumes: `App.IsElevated`, `App.RestartAsAdministrator`, `App.SetQuitFunc` (Task 7).
- Produces: `func (t *TrayManager) SetRestartAsAdministratorCallback(callback func())`

- [x] **Step 1: Add the callback field and setter to `tray/tray.go`**

In `TrayManager`:

```go
	// restartAsAdminCallback handles the "Restart as administrator" menu item.
	// Its presence is the visibility switch: main.go registers it only for an
	// unelevated process, so the item is hidden rather than disabled when
	// elevation is already in effect. Doing it this way keeps the tray package
	// free of any elevation knowledge and avoids a tray -> launcher import.
	restartAsAdminCallback func()
```

Add after `NewTrayManager`:

```go
// SetRestartAsAdministratorCallback registers the handler for the "Restart as
// administrator" menu item.
//
// This MUST be called before Initialize: Initialize builds the context menu, and
// the item is added only if a callback is already present. Registering it later
// is silent — the menu is already built and the item simply never appears.
func (t *TrayManager) SetRestartAsAdministratorCallback(callback func()) {
	t.restartAsAdminCallback = callback
}
```

- [x] **Step 2: Add the menu item in `Initialize`**

In `Initialize`, between the "Open Launcher" item and `menu.AddSeparator()`:

```go
	// Added only when a callback is present, which is how the item stays hidden
	// (not merely disabled) for an already-elevated process.
	if t.restartAsAdminCallback != nil {
		menu.Add("Restart as administrator").OnClick(func(ctx *application.Context) {
			defer recoverTrayCallback("Restart as administrator menu item")
			log.Println("Restarting as administrator via context menu")
			t.restartAsAdminCallback()
		})
	}
```

- [x] **Step 3: Wire it in `main.go` before `Initialize()`**

Replace `main.go:76-80` with:

```go
	// Initialize system tray manager
	trayManager := tray.NewTrayManager(app, mainWindow)

	// Wiring order is load-bearing: Initialize builds the context menu, so both
	// of these must be registered first. Doing it after Initialize fails
	// silently — the menu item just never appears.
	appService.SetQuitFunc(func() { app.Quit() })
	if !appService.IsElevated() {
		trayManager.SetRestartAsAdministratorCallback(func() {
			if err := appService.RestartAsAdministrator(); err != nil {
				log.Printf("Failed to restart as administrator: %v", err)
			}
		})
	}

	trayErr := trayManager.Initialize()
	if trayErr != nil {
		log.Printf("Warning: Failed to initialize system tray: %v", trayErr)
	}
```

- [x] **Step 4: Verify formatting**

```bash
gofmt -l main.go tray/tray.go
GOOS=windows go build ./launcher/
```

Expected: `gofmt -l` prints nothing. `tray` and the root package still do not
build on WSL for the pre-existing `pkg-config` reason; say so in the report.

- [x] **Step 5: Commit**

```bash
git add main.go tray/tray.go
git commit -m "$(cat <<'EOF'
feat(tray): add a conditional "Restart as administrator" menu item

Presence of the callback is the visibility switch, so the item is hidden rather
than disabled when already elevated, and the tray package stays free of any
elevation knowledge. main.go registers the callback and the quit function
before Initialize, which builds the menu — registering later is silent.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

### Task 9: Bindings regeneration and frontend

A stale `frontend/bindings/github.com/Chronicle20/atlas-tray/` is a silent
runtime failure — the only thing that surfaces it is the app misbehaving in
production. Regeneration is mandatory. The frontend has no test runner;
`npm run build` (which runs `tsc` first) is the only verification, and a type
error is a test failure.

**Files:**
- Modify: `frontend/bindings/github.com/Chronicle20/atlas-tray/` (generated)
- Modify: `frontend/src/App.tsx:1-12` (imports), `:130-158` (`handleLaunch`), `:36-60` (startup effect), `:288-307` (header)

**Interfaces:**
- Consumes: `App.LaunchInstallation`, `App.IsElevated`, `App.RestartAsAdministrator` (Task 7).
- Produces: nothing downstream.

- [x] **Step 1: Regenerate the bindings**

```bash
wails3 generate bindings
git status --short frontend/bindings/
```

Expected: the generated `app` module now types `LaunchInstallation` as returning
a `LaunchResult` (with `processId`, `elevated`, `cancelled`, `firstElevation`),
and exports `IsElevated` and `RestartAsAdministrator`.

If `wails3` is not on PATH, install it per the project Taskfile and retry. Do
not hand-edit generated files.

- [x] **Step 2: Update the imports and add elevation state in `App.tsx`**

Line 4 — add the icon:

```tsx
import { Plus, RefreshCw, ShieldAlert } from "lucide-react";
```

Line 5 — add the two new bound methods:

```tsx
import { GetConfig, IsElevated, LaunchInstallation, RestartAsAdministrator, ReorderInstallationsInRegion, RenameRegion, UpdateWindowState, UpdateWindowVisibility } from '../bindings/github.com/Chronicle20/atlas-tray/app';
```

Next to the other `useState` calls (around line 17):

```tsx
  // Whether atlas-tray itself is running elevated. A process's elevation cannot
  // change while it runs, so this is read once at startup.
  const [isElevated, setIsElevated] = useState(true);
```

Defaulting to `true` hides the restart button until the real answer arrives,
which avoids a control flashing in and out on every load.

In the startup `useEffect` that calls `loadConfig`, add:

```tsx
    IsElevated()
      .then(setIsElevated)
      .catch((err) => {
        console.error('Could not determine elevation state:', err);
      });
```

- [x] **Step 3: Consume `LaunchResult` in `handleLaunch`**

Replace the `try` block body of `handleLaunch` (`frontend/src/App.tsx:135-145`):

```tsx
      console.log(`Launching installation ${installationIndex} from region ${region}`);
      const result = await LaunchInstallation(region, installationIndex);

      const installation = config[region]?.[installationIndex];

      // The user declined the UAC prompt. That is a deliberate choice, not a
      // failure, so it gets no toast at all.
      if (result.cancelled) {
        console.log('Launch cancelled at the UAC prompt');
        return;
      }

      console.log('Launch successful');

      // Informational, not destructive: the elevation was requested by the
      // installation, not by an error. Shown only on the first elevated launch
      // of this installation this session — Go owns that bookkeeping, so it
      // survives a webview reload.
      if (result.elevated && result.firstElevation) {
        toast({
          variant: "default",
          title: "Launched with elevation",
          description: `${installation?.name || 'Installation'} requires administrator rights — launched with elevation.`,
        });
        return;
      }

      if (result.elevated) {
        return;
      }

      // Show success notification
      toast({
        variant: "success",
        title: "Launch Successful",
        description: `${installation?.name || 'Installation'} has been launched successfully.`,
      });
```

The `catch` and `finally` branches are unchanged.

- [x] **Step 4: Add the header restart button**

Add a handler next to the other handlers (after `handleLaunch`):

```tsx
  const handleRestartAsAdministrator = async () => {
    try {
      // Resolving means either this process is exiting or the user declined —
      // both of which are silent. Only a rejection is worth reporting.
      await RestartAsAdministrator();
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to restart as administrator';
      toast({
        variant: "destructive",
        title: "Restart Failed",
        description: errorMessage,
      });
      console.error('Restart as administrator error:', err);
    }
  };
```

In the header's button group (`frontend/src/App.tsx:288`), before the Refresh button:

```tsx
          {!isElevated && (
            <Button
              onClick={handleRestartAsAdministrator}
              variant="outline"
              size="sm"
              className="flex items-center gap-2"
              title="Restart atlas-tray with administrator rights"
              aria-label="Restart as administrator"
            >
              <ShieldAlert className="w-4 h-4" />
              Restart as admin
            </Button>
          )}
```

- [x] **Step 5: Build the frontend**

```bash
cd frontend && npm run build
```

Expected: `tsc` reports no errors and Vite completes the build. A type error
here means the bindings are stale or the result shape does not match — fix it
rather than casting past it.

- [x] **Step 6: Run the full Go suite one more time**

```bash
cd .. && go test -tags=dev ./launcher -count=1 -race
GOOS=windows go build ./launcher/
gofmt -l app.go main.go tray/ launcher/
```

Expected: PASS, clean cross-compile, no formatting output.

- [x] **Step 7: Commit**

```bash
git add frontend/bindings frontend/src/App.tsx
git commit -m "$(cat <<'EOF'
feat(frontend): surface elevated launches and offer an elevated restart

handleLaunch reads LaunchResult instead of ignoring the return: a cancelled
launch is silent, a first elevated launch gets an informational toast, and
repeat elevated launches say nothing. A ShieldAlert header button offers an
elevated restart, hidden when already elevated. Bindings regenerated.

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>
EOF
)"
```

---

## Manual Windows Verification

**Required before this task can be called done.** Green CI means "compiles and
unit tests pass" — it does not mean the tray icon renders or that
`ShellExecuteEx` behaves. Nothing automated in this plan touches any of the
following. Work through PRD §10's manual checklist on a real Windows host with a
real `requireAdministrator` MapleStory client, and record the results in
`docs/tasks/task-003-admin-elevation/`.

Two items deserve emphasis because no test covers them at all:

- **PRD open question 9.1** — whether the real MapleStory client honors
  `lpDirectory`, or resolves relative paths against its own location instead.
  There is no code contingency for this; if it turns out to be wrong, it becomes
  a follow-up task.
- **The tray menu item across both elevation states** — present when unelevated,
  absent when elevated. The failure mode of the `main.go` wiring order is a
  silently missing item, so this must be eyeballed in both states.

---

## Self-Review

**Spec coverage.** Every FR maps to a task: FR-1–FR-4 → Task 1; FR-5–FR-10 →
Task 3; FR-11–FR-17 → Task 5 (with the phase split enabling them in Task 4);
FR-18–FR-22, FR-24 → Task 2; FR-23 → Task 6; FR-25–FR-30 → Tasks 7 and 8;
FR-31–FR-34 → Tasks 4 (LaunchResult) and 9 (toasts). All five PRD open questions
are resolved in design §7 and implemented as resolved. Both PRD acceptance
criteria lists are covered: the automated ones by Tasks 1–9's verification
steps, the manual ones by the section above.

**Design deviations, both deliberate and both stated in-plan:** (1) design §3.2's
claim that `x/sys/windows` provides `ShellExecuteEx` is wrong and is corrected in
Global Constraints and Task 3; (2) design §4.3's `WaitForMultipleObjects`
`ev == 1` check is written as `windows.WAIT_OBJECT_0+1` for clarity — same value,
clearer provenance.

**Placeholders:** none. Every code step carries the actual content.

**Type consistency:** `processWaiter`/`cmdWaiter`/`exitCodeError`/
`errWaitAbandoned` (Task 2) are consumed under the same names in Tasks 3–6;
`elevatedLaunch`/`isProcessElevated`/`runasSelf` (Task 3) have identical
signatures in both platform files and are consumed under those names in Tasks 5
and 7; `LaunchResult`'s four fields keep the same names and JSON tags from Task 4
through Task 9; `needsElevation`/`markNeedsElevation` (Task 5) are used only
within Task 5's own code and its tests.

---

## Errata

Two statements in this plan were found to be wrong during execution. Both are
recorded here rather than silently edited, so the reasoning above stays readable.

1. **The `frontend/bindings/` row in the File Structure table is wrong.** That
   directory is gitignored (`.gitignore:47`) and untracked, so Task 9's
   `wails3 generate bindings` step produces nothing committable. CI regenerates
   it before every frontend build (`.github/workflows/pr-build.yml:60,132`).
   `wails3` also cannot be installed on WSL — it needs the same `pkg-config`
   the webview cgo deps need.

2. **The Global Constraints are right that the root package and `tray` do not
   build *natively* on WSL, but wrong that this leaves them unverifiable.**
   `pkg-config` is required only for the Linux cgo path; cross-compiling with
   cgo disabled compiles and type-checks `app.go`, `main.go`, and `tray/` on
   WSL. These were used as the standing check for Tasks 7-9:

   ```bash
   GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags=dev -o /dev/null ./...
   GOOS=windows CGO_ENABLED=0 go vet -tags=dev ./...
   ```

   Only *running* the tests for those packages remains impossible here.
   `CLAUDE.md`'s "Platform Reality" section carries the same incorrect claim and
   should be corrected separately.

3. **Task 5 Step 4 was overridden.** The step returned the bare `elevErr` when
   an elevated fallback failed, discarding the original errno 740 that triggered
   the fallback. That contradicts the global constraint that both error sources
   survive, so the implementation returns `errors.Join(err, elevErr)` instead.
   The cancellation (1223) path deliberately stays un-joined: `errors.As` stops
   at the first match of the target type, and the 740 would be visited first,
   making `isElevationCancelled` see the wrong errno.
