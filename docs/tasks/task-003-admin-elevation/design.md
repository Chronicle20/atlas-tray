# Administrator Elevation for Launched Installations — Design

Task: task-003-admin-elevation
PRD: `docs/tasks/task-003-admin-elevation/prd.md`
Status: Draft
Created: 2026-09-10

---

## 1. Summary

The PRD asks for a second launch path (`ShellExecuteEx` + `runas`) that the
existing path falls back to on Win32 error 740, plus a "Restart as
administrator" action. The hard part is not the win32 call — it is that
`LaunchInstallation` today is a single 130-line function that (a) holds
`im.configLock.RLock()` for its entire body, including a 100 ms sleep, and (b)
assumes `Process.Cmd` is always present, from the log line at
`launcher/manager.go:274` through `monitorProcessWithEarlyFailureDetection`'s
`process.Cmd.Wait()` at `:837` and `TerminateProcess`'s `process.Cmd.Process` at
`:355`.

Both assumptions are load-bearing and both must go. The design therefore has
three structural moves, and the win32 code is the least interesting of them:

1. **Split `LaunchInstallation` into resolve / start / track phases**, so the
   config lock is released before anything blocks. `ShellExecuteEx` blocks for
   as long as the UAC dialog is on screen; holding a read lock on the config for
   that duration would stall every `GetInstallations` and `UpdateConfig` caller
   in the app.
2. **Introduce a `processWaiter` abstraction** so that "how do I learn this
   process exited" has two implementations (`cmd.Wait()` and
   `WaitForSingleObject` + `GetExitCodeProcess`) behind one interface, and the
   existing monitor goroutine — with its early-failure window, its status
   transitions, its instance-counter decrement, and its panic recovery — stays a
   single code path serving both.
3. **Make elevation state a first-class, mutex-guarded field on the manager**
   (`elevationRequired map[string]struct{}`), which doubles as the
   "have I already toasted for this installation" bookkeeping.

Everything else — the two new error types, the `Elevated` flag, the terminate
guard, the tray menu item, the header button — falls out of those three.

## 2. Approaches Considered

### 2.1 Where the elevated launch plugs in

**A. Inline `if err == elevationRequired { ... }` inside `LaunchInstallation`.**
Smallest diff. Rejected: the function is already the longest in the package and
already couples validation, locking, starting, tracking, and the early-failure
window. Adding a second start path inline makes the lock-scope bug harder to
see, not easier, and leaves no seam for a Linux-runnable test of the fallback
decision.

**B. Two parallel public methods (`LaunchInstallation` /
`LaunchInstallationElevated`) with the frontend choosing.** Rejected outright:
the PRD's central requirement is that the fallback is *automatic* (FR-11, FR-12)
and requires no configuration. Exposing the choice pushes a Windows
implementation detail into the binding surface and into the user's head.

**C. (chosen) Extract a `startProcess` step that returns a `processWaiter`, and
let `LaunchInstallation` orchestrate: try unelevated → on 740, try elevated.**
The two start strategies become peers with a common return type. The fallback
decision is a five-line block reading two helper predicates. The tracking,
monitoring, and early-failure code below it becomes strategy-agnostic — it only
ever sees a `processWaiter` and an `Elevated bool`.

The cost of C is one new interface and a modest refactor of a function that is
covered by `manager_test.go`, `race_test.go`, `concurrency_test.go`, and
`error_handling_test.go`. That test coverage is what makes the refactor safe,
and it is the reason C is affordable here.

### 2.2 How elevated exit detection reaches the existing monitor

**A. A second monitor goroutine, `monitorElevatedProcess`, duplicating the
status transitions.** Rejected. The existing monitor is subtle: it distinguishes
"terminated while still `Starting`" from a runtime failure, it takes
`processLock` and `counterLock` in a specific order, it recovers panics because
an uncaught panic in a tray app is a silent process death. Duplicating ~60 lines
of that guarantees the two copies drift, and FR-19/FR-21 explicitly require
identical behavior.

**B. (chosen) A `processWaiter` interface with two implementations.**

```go
// processWaiter reports the termination of a launched process. It abstracts the
// two ways this application can learn that a game exited: exec.Cmd.Wait for a
// normally launched process, and WaitForSingleObject on a handle returned by
// ShellExecuteEx for an elevated one.
type processWaiter interface {
    // Wait blocks until the process terminates and returns nil for a clean
    // exit or a non-nil error describing the failure. It is called exactly
    // once, from the monitor goroutine.
    Wait() error
    // PID returns the process ID, or 0 if unavailable.
    PID() int
    // Cancel abandons an in-flight Wait and releases any OS resources. It is
    // idempotent and safe to call concurrently with Wait.
    Cancel()
}
```

`monitorProcessWithEarlyFailureDetection` changes exactly one line —
`err := process.Cmd.Wait()` becomes `err := process.waiter.Wait()` — and every
transition, counter decrement, and error categorization below it is untouched.
That single-line change is the whole point of the abstraction.

Two implementations:

- `cmdWaiter{cmd *exec.Cmd}` — `Wait()` returns `cmd.Wait()`, `PID()` returns
  `cmd.Process.Pid` guarded for nil, `Cancel()` is a no-op (a detached game must
  outlive the launcher; NFR "Launch behavior").
- `elevatedWaiter{handle, cancelEvent windows.Handle}` (Windows only) — see §4.3.

### 2.3 Exit-code plumbing for elevated processes

`categorizeRuntimeError` (`launcher/manager.go:762`) type-asserts
`err.(*exec.ExitError)` to reach an exit code. An elevated process has no
`exec.ExitError` — it has a `DWORD` from `GetExitCodeProcess`.

Chosen: widen the assertion to an interface.

```go
// exitCoder is satisfied by *exec.ExitError and by exitCodeError, so runtime
// error categorization works for both launch strategies.
type exitCoder interface{ ExitCode() int }

// exitCodeError reports a non-zero exit from a process this application
// waited on by handle rather than through exec.Cmd.
type exitCodeError struct{ code int }

func (e exitCodeError) Error() string  { return fmt.Sprintf("exit status %d", e.code) }
func (e exitCodeError) ExitCode() int  { return e.code }
```

`*exec.ExitError` already satisfies `exitCoder`, so the existing behavior for
normal launches is bit-for-bit preserved, and the new type is a plain struct
that Linux tests can construct directly. Rejected alternative: fabricating an
`*exec.ExitError` with a synthetic `os.ProcessState` — not constructible
portably, and a lie about provenance.

### 2.4 Argument re-quoting (PRD open question 9.2)

The unelevated path hands Go a `[]string` and Go builds the command line with
`syscall.EscapeArg`. `ShellExecuteEx` wants one `lpParameters` string.

**A. Pass `installation.Args` through raw.** Simplest, and preserves whatever
the user typed verbatim. Rejected: it skips `parseArguments`, so a malformed
argument string that the unelevated path rejects with
`LaunchErrorInvalidArguments` would be silently accepted on the elevated path.
Two launch strategies disagreeing about what is a valid argument string is
exactly the kind of divergence that produces a bug report nobody can reproduce.

**B. (chosen) Parse for validation, then re-quote with `syscall.EscapeArg` and
join with spaces.**

```go
args, err := parseArguments(installation.Args)   // same validation as the normal path
quoted := make([]string, len(args))
for i, a := range args { quoted[i] = syscall.EscapeArg(a) }
lpParameters := strings.Join(quoted, " ")
```

`syscall.EscapeArg` is the *same* function the Go runtime uses to build the
command line for `CreateProcess`, and `ShellExecuteEx` hands `lpParameters` to
the target through the same `CommandLineToArgvW` conventions. Using it means the
elevated child observes the identical `argv` the unelevated child would have —
the round trip is correct by construction rather than by hand-rolled quoting
rules. `syscall.EscapeArg` is Windows-only, which is fine: this code lives in
`elevate_windows.go`.

The `parseArguments` → re-escape round trip is not lossless for pathological
input (it normalizes `'single quotes'` to double quotes, because
`parseArguments` treats both as quote characters). That is acceptable and
arguably a fix: the normalized form is what the unelevated path already
produces.

### 2.5 Where the "first elevation this session" bookkeeping lives (PRD 9.3)

Chosen: **Go**, as the PRD specifies. The `elevationRequired` set already lives
on the manager and already answers the question — an installation is on its
first elevated launch precisely when it was *not* in the set at the moment the
launch began. One set serves both FR-13/FR-14 (skip the doomed attempt) and
FR-32 (don't repeat the toast). Putting the toast memory in React state would
mean two sources of truth that disagree the moment the webview reloads, while
the Go-side set survives a reload — which is the behavior the user expects,
since the elevation itself survives it.

### 2.6 Main-window placement of the restart control (PRD 9.4)

Chosen: **the existing header**, as an icon button beside Refresh and Add
(`frontend/src/App.tsx:279-307`). There is no settings panel to put it in, and
inventing one is out of scope. A `ShieldAlert` icon button with a tooltip and an
accessible label matches the surrounding two buttons exactly, and the header is
already the app's action bar. It is rendered only when `IsElevated()` is false
(FR-27 — hidden, not disabled).

## 3. Architecture

```
frontend/src/App.tsx
  handleLaunch ──────────► App.LaunchInstallation ──► launcher.LaunchInstallation
    │  LaunchResult                                        │
    │  {processId, elevated, cancelled, firstElevation}    │
    │                                                      ├─ resolveInstallation()   [configLock held, released]
    ├─ elevated && firstElevation → info toast   (FR-31)   │
    ├─ cancelled                  → no toast     (FR-33)   ├─ startUnelevated()  ──► cmdWaiter
    └─ err                        → error toast            │     └─ err 740? ──────► startElevated() ──► elevatedWaiter
                                                           │                              (ShellExecuteEx "runas")
  header ShieldAlert button ─┐                             │
  tray "Restart as admin"  ──┼──► App.RestartAsAdministrator     ├─ track Process{waiter, Elevated}
                             │      └─ runasSelf() ─► app.Quit() └─ go monitorProcessWithEarlyFailureDetection
                             │      (cancel → nil, no exit)            └─ process.waiter.Wait()
  App.IsElevated() ──────────┘
```

### 3.1 File layout

| File | Build tag | Contents |
|---|---|---|
| `launcher/manager.go` | — | phase-split `LaunchInstallation`, `LaunchResult`, elevation set, `processWaiter`, `cmdWaiter`, `exitCoder`/`exitCodeError`, terminate guard |
| `launcher/elevation.go` | — | `isElevationRequired(error) bool`, `isElevationCancelled(error) bool` — numeric errno classification, cross-platform (see §4.1) |
| `launcher/elevate_windows.go` | `windows` | `ShellExecuteEx` runas launch, `elevatedWaiter`, `GetProcessId`, `WaitForMultipleObjects`, `GetExitCodeProcess`, `isProcessElevated`, `runasSelf` |
| `launcher/elevate_other.go` | `!windows` | stubs: elevated launch returns `ErrElevationUnsupported`; `isProcessElevated` returns false; `runasSelf` returns `ErrElevationUnsupported` |
| `launcher/elevation_test.go` | — | errno classification, `exitCodeError`, nil-`Cmd` monitoring, fallback orchestration via test seams |
| `launcher/elevate_other_test.go` | `!windows` | stub returns unsupported |
| `launcher/elevate_windows_test.go` | `windows` | argument escaping round trip, token elevation check |
| `app.go` | — | `LaunchInstallation` signature change, `IsElevated`, `RestartAsAdministrator`, `quitFunc` |
| `tray/tray.go` | — | conditional "Restart as administrator" menu item |
| `main.go` | — | wire `quitFunc` and the tray restart callback **before** `trayManager.Initialize()` |

The build-tag discipline in CLAUDE.md is absolute here: no `golang.org/x/sys/windows`
import may appear in a file Linux compiles. `launcher` must stay fully
buildable and testable on WSL (the root package and `tray` remain blocked there
by the pre-existing missing `pkg-config`, and this task must not widen that).

### 3.2 Dependency choice: `golang.org/x/sys/windows` vs raw `syscall`

Chosen: `golang.org/x/sys/windows`. It already provides `ShellExecuteEx`,
`SHELLEXECUTEINFO`, `GetExitCodeProcess`, `WaitForMultipleObjects`,
`OpenCurrentProcessToken`, `Token.IsElevated()`, and the `SEE_MASK_*` constants,
so the amount of hand-written `syscall.NewLazyDLL` glue drops to roughly
`GetProcessId`. Hand-rolled `unsafe.Pointer` struct layouts for
`SHELLEXECUTEINFO` are a classic source of silent 32/64-bit breakage, and this
repo's history (six commits lost to tray/win32 breakage) argues strongly for the
maintained binding. Verify the exact symbol set against the vendored module
source before writing against it — per CLAUDE.md, do not cite an API shape from
memory.

## 4. Component Design

### 4.1 Error classification (FR-1 – FR-4)

```go
const (
    errElevationRequired = syscall.Errno(740)  // ERROR_ELEVATION_REQUIRED
    errElevationCancelled = syscall.Errno(1223) // ERROR_CANCELLED
)

func isElevationRequired(err error) bool  { return errorHasCode(err, errElevationRequired) }
func isElevationCancelled(err error) bool { return errorHasCode(err, errElevationCancelled) }

// errorHasCode reports whether err, or any error it wraps, is the given Win32
// error number. Classification is numeric: cmd.Start returns *os.PathError
// wrapping a syscall.Errno, and the Errno's text is localized by Windows, so
// substring matching on it is unreliable.
func errorHasCode(err error, code syscall.Errno) bool {
    var errno syscall.Errno
    return errors.As(err, &errno) && errno == code
}
```

`errors.As` handles the `*os.PathError` unwrap that FR-1 describes, and also
covers a `*os.SyscallError` or a directly returned `syscall.Errno` without
special-casing each.

**Deliberate reading of FR-4.** The PRD asks for the detection helper to be
non-Windows-stubbed. This design instead makes it cross-platform, because
Acceptance Criterion 2 requires a WSL-runnable test proving numeric 740/1223
classification — a `!windows` stub that hard-returns `false` makes that test
impossible to write. The requirement's intent (compiles on Linux, never
misfires there) is met: errnos 740 and 1223 are not produced by Linux syscalls,
so no real Linux error is ever classified as an elevation error, while a
synthetic `&os.PathError{Err: syscall.Errno(740)}` in a test is. Only the
*elevated launch* itself is stubbed on non-Windows.

`categorizeStartupError` gains a code check **before** its existing substring
ladder, so 740 and 1223 are classified numerically and every other error keeps
its current behavior verbatim:

```go
switch {
case isElevationRequired(err):
    errorType, retryable = LaunchErrorElevationRequired, true
    suggestion = "This installation requires administrator rights"
case isElevationCancelled(err):
    errorType, retryable = LaunchErrorElevationCancelled, true
    suggestion = "Approve the User Account Control prompt to launch this installation"
default:
    // existing substring ladder, unchanged
}
```

Note the ordering hazard the current code has: the existing first branch matches
`"permission"` or `"access"`, and a localized 740 message could plausibly
contain either. Putting the numeric check first is what makes FR-1 true in
practice, not just in principle.

New enum members are **appended** (FR-2, FR-3), preserving existing ordinals:

```go
LaunchErrorDirectoryNotFound
LaunchErrorElevationRequired   // "Elevation Required"
LaunchErrorElevationCancelled  // "Elevation Cancelled"
```

### 4.2 `LaunchInstallation` phase split

The current function holds `im.configLock.RLock()` via `defer` across its whole
body — including `cmd.Start()` and a 100 ms `time.Sleep`. Adding a UAC dialog
under that lock would block `UpdateConfig`, `GetInstallations`, and
`CanLaunchConcurrently` for as long as the user stares at the prompt. The
NFR "Blocking" section forbids exactly this.

```go
func (im *InstallationManager) LaunchInstallation(region string, idx int) (LaunchResult, error) {
    // Phase 1 — resolve. Lock held only long enough to copy the installation.
    installation, err := im.resolveInstallation(region, idx)   // takes/releases configLock
    if err != nil { return LaunchResult{}, err }

    // Phase 2 — validate. No locks.
    if launchErr := im.validateInstallationForLaunch(installation); launchErr != nil { ... }
    workingDir := getExecutableDirectory(installation.Path)
    if _, err := os.Stat(workingDir); os.IsNotExist(err) { ... }

    // Phase 3 — start. No locks held; this is where UAC may block.
    key := fmt.Sprintf("%s_%s", region, installation.Name)
    waiter, elevated, first, err := im.start(installation, workingDir, key)
    switch {
    case err != nil && isElevationCancelled(err):
        return LaunchResult{Cancelled: true}, nil          // FR-17, FR-33
    case err != nil:
        return LaunchResult{}, err
    }

    // Phase 4 — track + monitor + early-failure window. Unchanged from today,
    // except it reads waiter instead of cmd.
    ...
}
```

`resolveInstallation` returns a `config.Installation` **by value**. `config.Installation`
is a flat struct of value fields, so the copy is a genuine snapshot and nothing
in phases 2–4 can observe a concurrent `UpdateConfig` mutating it mid-launch.
That is a small correctness improvement the split buys for free — today the
long lock hold is what provides that guarantee, and dropping the lock without
the copy would introduce a race.

The start strategy selection:

```go
func (im *InstallationManager) start(inst config.Installation, dir, key string) (processWaiter, bool, bool, error) {
    if im.needsElevation(key) {
        w, err := im.elevatedLaunch(inst, dir)
        return w, true, false, err            // FR-14: known-elevated, not first (FR-32)
    }

    cmd := buildCommand(inst, dir)            // exec.Command + parseArguments + Dir + configureDetachedProcess
    if err := im.startUnelevated(cmd); err == nil {
        return &cmdWaiter{cmd: cmd}, false, false, nil
    } else if !isElevationRequired(err) {
        return nil, false, false, im.startupError(err, inst.Path)   // FR-12: all other errors unchanged
    }

    w, err := im.elevatedLaunch(inst, dir)    // FR-12: retry elevated
    if err != nil { return nil, false, false, err }
    im.markNeedsElevation(key)                // FR-13, after success only
    return w, true, true, nil                 // FR-31: first elevation this session
}
```

FR-16 falls out with no special case: when atlas-tray is already elevated,
`cmd.Start()` succeeds, the 740 branch is never reached, and
`markNeedsElevation` is never called.

FR-17 also falls out: cancellation returns before any counter increment or
`im.processes` insertion, because phase 3 precedes phase 4 — the same ordering
the current code already has for `cmd.Start()` failure.

**Test seams.** `im.startUnelevated` and `im.elevatedLaunch` are unexported
function-valued fields on `InstallationManager`, defaulted in
`NewInstallationManager` to `(*exec.Cmd).Start` and the platform elevated
launch. A Linux test overrides both to drive the entire fallback orchestration —
740 retry, elevation-set memoization, `FirstElevation` toggling, cancellation —
without a single win32 call. This is the mechanism that turns "manual Windows
check only" into "eight WSL-runnable assertions", and it is the main reason the
orchestration lives in cross-platform code.

### 4.3 Elevated launch and waiter (Windows)

```go
func shellExecuteRunas(exePath, params, dir string) (windows.Handle, error)
```

- `lpVerb = "runas"`, `lpFile = exePath`, `lpParameters` per §2.4,
  `lpDirectory = dir` (FR-5).
- `fMask = SEE_MASK_NOCLOSEPROCESS | SEE_MASK_FLAG_DDEWAIT`; `SEE_MASK_NO_CONSOLE`
  deliberately **not** set (FR-6).
- `nShow = SW_SHOWNORMAL`.
- Runs on a dedicated goroutine that calls `runtime.LockOSThread()` and
  `CoInitializeEx(nil, COINIT_APARTMENTTHREADED)`, with `CoUninitialize` and
  `runtime.UnlockOSThread` deferred (FR-9). The result travels back over a
  buffered channel of size 1, so the goroutine never blocks on a caller that has
  gone away.
- The returned `hProcess` is a process-wide handle, so it is usable from any
  goroutine afterwards — only the `ShellExecuteEx` call itself is thread-affine.
- PID via `GetProcessId(hProcess)` (FR-7). A zero PID is logged and tolerated
  rather than treated as a launch failure; the handle is what matters for exit
  detection.

The caller (`LaunchInstallation`, running on a Wails service-call goroutine, not
the UI main thread) blocks on the channel for as long as the UAC dialog is up.
That satisfies the NFR: no lock is held, and the Wails main thread is untouched,
so the window stays responsive.

```go
type elevatedWaiter struct {
    handle windows.Handle
    cancel windows.Handle   // manual-reset event, signaled on manager shutdown
    pid    int
    once   sync.Once        // guards exactly-once close of both handles (FR-20)
}

func (w *elevatedWaiter) Wait() error {
    ev, err := windows.WaitForMultipleObjects([]windows.Handle{w.handle, w.cancel}, false, windows.INFINITE)
    defer w.closeHandles()
    switch {
    case err != nil:              return fmt.Errorf("waiting for elevated process: %w", err)
    case ev == 1 /* cancel */ :   return errWaitAbandoned   // manager shut down; not a process failure
    }
    var code uint32
    if err := windows.GetExitCodeProcess(w.handle, &code); err != nil { ... }
    if code != 0 { return exitCodeError{code: int(code)} }
    return nil
}
```

Waiting on `{hProcess, cancelEvent}` rather than `hProcess` alone is what
satisfies FR-20's "MUST NOT leak if the manager shuts down first":
`Shutdown()` signals every live waiter's cancel event, each wait goroutine
returns promptly, and both handles close exactly once via `sync.Once`. A bare
`WaitForSingleObject(h, INFINITE)` would strand the goroutine and the handle for
the lifetime of the game — invisible in production (the app is exiting) but a
real leak in `launcher/shutdown_test.go`, which runs in-process.

`errWaitAbandoned` is handled in the monitor as a *tracking stop*, not a process
failure: the game is still running (NFR "Launch behavior" — exiting the launcher
must not kill it), we have simply stopped watching it.

Non-Windows stubs (FR-10):

```go
var ErrElevationUnsupported = errors.New("elevated launch is not supported on this platform")
func elevatedLaunch(config.Installation, string) (processWaiter, error) { return nil, ErrElevationUnsupported }
func isProcessElevated() bool { return false }
func runasSelf() error { return ErrElevationUnsupported }
```

### 4.4 Process tracking (FR-18 – FR-24)

`Process` gains `waiter processWaiter` and `Elevated bool`; `Cmd` stays for the
unelevated path and for existing tests, but **nothing dereferences it without a
nil check** any more:

- `manager.go:274` log line → `waiter.PID()`.
- `ToInfo()` → `info.PID = p.waiter.PID()` (with a nil-waiter guard), plus
  `info.Elevated = p.Elevated`.
- `monitorProcessWithEarlyFailureDetection` → `process.waiter.Wait()`.
- `TerminateProcess` → §4.5.

`ProcessInfo` gains `Elevated bool \`json:"elevated"\`` (FR-22), and
`processesToInfo` in `app.go` propagates it for free since it delegates to
`ToInfo()`. FR-24 needs no work: `GetRunningProcesses`/`GetAllProcesses` filter
on status, never on `Cmd`.

The early-failure window (FR-21) and the `Starting → Running` promotion are in
phase 4 and are strategy-agnostic, so an elevated process that dies within
100 ms is reported as a launch failure exactly like a normal one.

### 4.5 Terminate guard (FR-23, PRD open question 9.5)

```go
if process.Elevated && !isProcessElevated() {
    return fmt.Errorf("'%s' is running with administrator rights and cannot be terminated "+
        "by an unelevated launcher. Restart atlas-tray as administrator, or close the game window.",
        process.Installation.Name)
}
```

Placed before the existing `process.Cmd.Process` block, which is additionally
guarded for a nil `Cmd`. When both the target and the launcher are elevated, the
guard does not fire and termination proceeds — which resolves open question 9.5
as stated.

The undefined case in 9.5 (atlas-tray restarted elevated *after* an earlier
unelevated instance launched an elevated game) is **moot by construction**: the
elevation set and the process map are per-process in-memory state, so the new
elevated instance has no tracking entry for that game at all and
`TerminateProcess` returns the existing "process not found". No new code is
needed; this design records the conclusion rather than adding a case for it.

An elevated `Process` has no `*exec.Cmd`, so termination for it would need
`TerminateProcess(hProcess, ...)` on the handle. That is **out of scope**: there
is no process-list UI today (PRD §7), so no user path reaches `TerminateProcess`
for an elevated process. The guard exists to make a future UI correct; adding
handle-based kill now would be untestable and unexercised. Recorded here as a
deliberate deferral.

### 4.6 `LaunchResult` and the binding surface

```go
// LaunchResult describes how a launch resolved, so the frontend can pick the
// right feedback without string-matching an error message.
type LaunchResult struct {
    ProcessID      string `json:"processId"`
    Elevated       bool   `json:"elevated"`
    Cancelled      bool   `json:"cancelled"`
    FirstElevation bool   `json:"firstElevation"`
}
```

**Deviation from PRD §5:** the PRD declares `LaunchResult` in `app.go`. This
design places it in the `launcher` package, with `app.LaunchInstallation`
returning `launcher.LaunchResult`. Rationale: it follows the existing
`launcher.ProcessInfo` precedent (a launcher-owned type returned directly across
the binding boundary), it keeps the value where it is produced, and — decisively
— it lets the fallback orchestration tests in `launcher` assert on the result
struct without importing the root package, which does not build on WSL.

Ripple effects:

- `app.go:489 RetryFailedProcess` returns `(string, error)` and tail-calls
  `a.LaunchInstallation`; its signature changes to
  `(launcher.LaunchResult, error)`. It is bound but unused by the frontend.
- `frontend/src/App.tsx:136` `await LaunchInstallation(...)` must consume the
  result object (§4.8).
- `wails3 generate bindings` must be re-run. A stale
  `frontend/bindings/github.com/Chronicle20/atlas-tray/` is a silent runtime
  failure, per CLAUDE.md.

New bound methods:

```go
func (a *App) IsElevated() bool              // launcher.IsProcessElevated(); false on non-Windows
func (a *App) RestartAsAdministrator() error // nil on user cancel (FR-29)
```

`IsProcessElevated` is memoized with `sync.OnceValue`: a process's elevation
state cannot change during its lifetime, and the frontend and the terminate
guard both call it repeatedly.

### 4.7 Restart as administrator (FR-25 – FR-30)

```go
func (a *App) RestartAsAdministrator() error {
    if launcher.IsProcessElevated() { return nil }        // already elevated; no-op
    exe, err := os.Executable()
    if err != nil { return fmt.Errorf("cannot determine own executable path: %w", err) }
    if err := launcher.RunasSelf(exe); err != nil {
        if isElevationCancelled(err) { return nil }       // FR-29: declined is not an error
        return err
    }
    a.quitFunc()                                          // FR-28: only after confirmed start
    return nil
}
```

Ordering is the requirement: the elevated instance is confirmed started
(`ShellExecuteEx` returned success) **before** `quitFunc` runs. On decline, the
function returns `nil` with the current instance untouched — no error toast, no
exit. FR-30 is satisfied because `quitFunc` → `app.Quit()` → `ServiceShutdown`
→ `installationManager.Shutdown()`, which explicitly does not terminate launched
games (`manager.go:381-397`).

Handles are dropped for the relaunch: we do not track our own successor.

**Wiring.** `App` gains `quitFunc func()`, set from `main.go` (`app.Quit`), with
a nil guard so tests and the pre-`Run` window do not panic.

`TrayManager` gains:

```go
// SetRestartAsAdministratorCallback registers the handler for the "Restart as
// administrator" menu item. The item is added only when a callback is present,
// which is how FR-27 (hidden, not disabled, when already elevated) is
// expressed: main.go registers the callback only for an unelevated process.
func (t *TrayManager) SetRestartAsAdministratorCallback(cb func())
```

Presence-of-callback as the visibility switch avoids a `tray → launcher`
import and keeps `tray` free of any elevation knowledge. The menu item is added
between "Open Launcher" and the separator, with the mandatory
`defer recoverTrayCallback("Restart as administrator menu item")`.

**`main.go` ordering hazard:** `trayManager.Initialize()` runs at
`main.go:78`, well before `appService.SetTrayManager(trayManager)` at `:106`.
The menu is built inside `Initialize`, so the callback and `quitFunc` must be
wired **before** line 78. This is the single most likely place to get this
feature silently wrong — the menu item would just never appear, with no error.

### 4.8 Frontend

`handleLaunch` (`frontend/src/App.tsx:130-158`) becomes a four-way switch on the
result, per PRD §4.6:

```ts
const result = await LaunchInstallation(region, installationIndex);
if (result.cancelled) return;                                  // FR-33: silence
if (result.elevated && result.firstElevation) {
  toast({ variant: "default", title: "Launched with elevation",
          description: `${name} requires administrator rights — launched with elevation.` });
} else if (result.elevated) {
  return;                                                       // PRD §5: repeat elevated launch is silent
} else {
  toast({ variant: "success", title: "Launch Successful", ... });   // existing behavior
}
```

The elevation toast is `default`, not `destructive` (FR-31) — it is
informational, not a failure. The `catch` branch is untouched.

Header control: a `ShieldAlert` icon `Button` beside Refresh/Add, rendered only
when a `useState`-held `isElevated` (populated by an `IsElevated()` call in the
existing startup `useEffect`) is `false`. Its handler calls
`RestartAsAdministrator()`; a rejected promise produces a destructive toast, a
resolved one produces nothing (either the app is exiting, or the user declined —
and FR-29 says a decline is silent).

There is no frontend test runner; `npm run build` (which runs `tsc` first) is
the only verification, and a type error is a test failure.

## 5. Testing Strategy

**Linux / WSL — `go test -tags=dev ./launcher -count=1 -race`:**

| Target | Test |
|---|---|
| FR-1 | `&os.PathError{Err: syscall.Errno(740)}` → `isElevationRequired` true; `syscall.Errno(1223)` → `isElevationCancelled` true; `errors.New("access denied")` and `syscall.Errno(5)` → both false |
| FR-1 ordering | `categorizeStartupError` on a wrapped 740 whose text contains "access" yields `LaunchErrorElevationRequired`, not `LaunchErrorPermissionDenied` |
| FR-2, FR-3 | new enum members have distinct non-"Unknown Error" `String()` values, and `LaunchErrorDirectoryNotFound` still equals its pre-change ordinal |
| FR-10 | non-Windows elevated launch returns `ErrElevationUnsupported` |
| FR-12–14, FR-31/32 | seam-driven table test: unelevated start returns 740 → elevated seam invoked, result `{Elevated: true, FirstElevation: true}`; second launch of the same key skips the unelevated seam entirely and yields `FirstElevation: false` |
| FR-12 | a non-740 start error does **not** invoke the elevated seam and preserves the existing error string |
| FR-16 | a successful unelevated start leaves the elevation set empty |
| FR-17 | a cancelled elevated launch yields `{Cancelled: true}`, `err == nil`, no entry in `im.processes`, instance counter unchanged, elevation set unchanged |
| FR-18 | a `Process` constructed with `Cmd: nil` and a fake waiter survives `monitorProcessWithEarlyFailureDetection` and `ToInfo()` without panicking |
| FR-19/21 | fake waiter returning `exitCodeError{1}` immediately → status `Failed` with an early-termination error; returning after a delay → `Running` |
| FR-22 | `ToInfo()` propagates `Elevated`; default is false |
| FR-23 | elevated process + unelevated launcher → the FR-23 message; the guard is bypassed when `isProcessElevated` reports true (injected) |
| NFR concurrency | extend `race_test.go` with concurrent launches hitting the elevation set |
| NFR lock scope | a test that calls `UpdateConfig` concurrently with a launch whose start seam blocks, asserting `UpdateConfig` returns promptly — this is the regression test for the §4.2 refactor and the only automated proof that the UAC dialog cannot stall the app |

`isProcessElevated` must be injectable (an unexported package-level `var` or a
manager field) for the FR-23 tests to run on Linux, where it hard-returns false.

**Windows-tagged** (`elevate_windows_test.go`): argument escaping round trip
(`parseArguments` → `EscapeArg` → `CommandLineToArgvW` yields the original
slice); `isProcessElevated` returns without error against the real token.
Per CLAUDE.md, passing on WSL says nothing about these.

**Manual on Windows** — the PRD §10 manual checklist is required before this
task is done. Two items deserve emphasis because nothing automated touches them:
open question 9.1 (whether the real MapleStory client honors `lpDirectory`) and
the tray menu item's presence/absence across both elevation states.

## 6. Risks

| Risk | Mitigation |
|---|---|
| The `LaunchInstallation` refactor breaks currently-passing behavior | The function is covered by four test files; run them before and after the split, and add the lock-scope test above. The split is behavior-preserving by construction — same operations, narrower lock. |
| `main.go` callback wiring lands after `Initialize()` | Called out explicitly in §4.7; the failure mode is a silently missing menu item, so a manual check of both elevation states is mandatory. |
| Stale Wails bindings after the signature change | `wails3 generate bindings` is an explicit acceptance criterion; the failure is runtime-only. |
| `SHELLEXECUTEINFO` layout / flag errors | Use `golang.org/x/sys/windows` rather than hand-rolled structs (§3.2); verify symbols against vendored source, not memory. |
| Handle leak on shutdown | Cancel-event wait + `sync.Once` close (§4.3), exercised by `shutdown_test.go`. |
| The one-wasted-`CreateProcess`-per-session cost of not persisting the set | Accepted deliberately in PRD §6 to avoid a config migration; sub-millisecond. |

## 7. Resolved Open Questions

| PRD 9.x | Resolution |
|---|---|
| 9.1 working directory | Pass `lpDirectory`; confirm against the real client in the manual Windows check. No code contingency. |
| 9.2 argument re-quoting | Parse for validation, then `syscall.EscapeArg` + join — identical `argv` to the unelevated path by construction (§2.4). |
| 9.3 toast bookkeeping | Go-side, via the existing elevation set; survives a webview reload (§2.5). |
| 9.4 restart control placement | Existing header, `ShieldAlert` icon button beside Refresh/Add (§2.6). |
| 9.5 terminate detection | `Process.Elevated && !isProcessElevated()`; the cross-instance case is moot because tracking is per-process (§4.5). |

## 8. Out of Scope

Per PRD §2, and reaffirmed here: no per-installation "run as admin" config
field, no embedded manifest, no persisted elevation preference, no process-list
UI, no non-Windows elevation, and — added by this design — no handle-based
termination for elevated processes (§4.5).
