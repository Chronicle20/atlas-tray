# Administrator Elevation for Launched Installations — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-09-10
---

## 1. Overview

Some MapleStory client executables ship with an embedded application manifest
requesting `requestedExecutionLevel level="requireAdministrator"`. When
atlas-tray is itself running unelevated, Windows refuses to create such a
process and `cmd.Start()` fails with `ERROR_ELEVATION_REQUIRED` (Win32 error
740). The user sees the message *"failed to launch, the requested operation
requires elevation"* and has no in-app path forward — their only workaround is
to remember to start atlas-tray via "Run as administrator" every time.

The root cause is structural, not a bug in the error handling.
`launcher/manager.go:212` launches through `exec.Command` + `cmd.Start()`, which
maps to `CreateProcess`. `CreateProcess` cannot elevate; it has no mechanism to
raise the UAC consent dialog. Only the shell path — `ShellExecuteEx` with the
`runas` verb — can request elevation for a child process. So supporting these
installations requires a genuinely second launch path, not a flag on the
existing one.

This task adds that second path and wires it in as an automatic fallback: a
normal launch is attempted first, and only when Windows reports error 740 does
atlas-tray retry through `ShellExecuteEx`, raising the UAC prompt for that game
alone. As a secondary convenience it adds a "Restart as administrator" action
(tray menu and main window) for users who would rather approve elevation once
per session and have every subsequent launch inherit it. atlas-tray itself
continues to start unelevated by default — there is no embedded manifest change
and no persisted "always run as admin" setting.

## 2. Goals

Primary goals:

- A MapleStory installation with a `requireAdministrator` manifest launches
  successfully from an unelevated atlas-tray, via a UAC consent prompt.
- The elevation fallback is automatic and requires no configuration: existing
  `config.json` files work unchanged.
- Declining the UAC prompt is treated as a deliberate cancellation, not an
  error.
- Elevated processes remain visible in the process tracking layer with accurate
  PID, start time, and exit detection.
- Users who prefer a single consent prompt can restart atlas-tray elevated from
  the tray menu or the main window.
- No win32 call leaks into a file that Linux compiles; `go build ./...` and the
  per-package test suite keep working on WSL.

Non-goals:

- Adding a per-installation "run as administrator" checkbox to the config schema
  or the add/edit dialogs. The 740 fallback covers the need; a stored flag can
  be revisited later.
- Embedding a `requireAdministrator` manifest in atlas-tray itself, or any
  persisted "always start elevated" setting. Elevation of the tray is always an
  explicit, per-session user action.
- Building a running-process list UI. None exists today (see §7); this task only
  ensures the data layer carries what such a UI would need.
- Elevating anything other than a launched installation (config writes, icon
  extraction, and settings persistence stay unelevated).
- Supporting non-Windows elevation (`sudo`, `pkexec`, etc.). The non-Windows
  build gets a stub that reports elevation as unsupported.

## 3. User Stories

- As a player whose MapleStory client requires administrator rights, I want
  atlas-tray to prompt me for elevation and launch the game, so that I don't
  have to remember to start the launcher as administrator.
- As a player, I want to see why a UAC prompt appeared, so that I understand
  that a specific installation — not atlas-tray — asked for administrator
  rights.
- As a cautious user, I want declining the UAC prompt to quietly cancel the
  launch, so that I don't get a scary error toast for a choice I made on
  purpose.
- As a player who launches the same elevated installation several times per
  session, I want atlas-tray to remember that it needs elevation, so that each
  launch goes straight to the consent prompt instead of failing first.
- As a user with several elevated installations, I want to restart atlas-tray as
  administrator once, so that every subsequent launch inherits admin rights
  without a prompt per game.
- As a user who is already running elevated, I don't want to be offered a
  redundant "Restart as administrator" action.

## 4. Functional Requirements

### 4.1 Elevation detection

- FR-1. The launcher MUST detect `ERROR_ELEVATION_REQUIRED` (Win32 code 740)
  from a failed `cmd.Start()`. Detection MUST be based on the numeric error code
  obtained by unwrapping to `*os.PathError` → `syscall.Errno`, NOT on substring
  matching of the error text. (`categorizeStartupError` at
  `launcher/manager.go:749` currently classifies purely by lowercase substring;
  that path is unreliable for localized Windows error strings.)
- FR-2. A new `LaunchErrorElevationRequired` MUST be added to the
  `LaunchErrorType` enum (`launcher/manager.go:106-117`) with a `String()`
  value, appended after `LaunchErrorDirectoryNotFound` so existing serialized
  ordinals are unaffected.
- FR-3. A new `LaunchErrorElevationCancelled` MUST be added for
  `ERROR_CANCELLED` (Win32 code 1223), returned when the user declines the UAC
  prompt.
- FR-4. On non-Windows builds, the error-code detection helper MUST compile and
  always report "not an elevation error".

### 4.2 Elevated launch path

- FR-5. A Windows-only elevated launch MUST be implemented using
  `ShellExecuteEx` with `lpVerb = "runas"`, populating `lpFile` with the
  executable path, `lpParameters` with the parsed argument string, and
  `lpDirectory` with the executable's directory (matching the working directory
  the normal path sets at `launcher/manager.go:224`).
- FR-6. The call MUST set `SEE_MASK_NOCLOSEPROCESS` so the returned
  `SHELLEXECUTEINFO.hProcess` is a usable process handle, and
  `SEE_MASK_FLAG_DDEWAIT`. It MUST NOT set `SEE_MASK_NO_CONSOLE`.
- FR-7. The PID MUST be resolved from the returned handle via
  `GetProcessId`, so elevated processes report a real PID in tracking.
- FR-8. Arguments MUST be passed as a single properly quoted command-line
  string. The existing `parseArguments` splitting is used to validate the
  argument string, but the string handed to `ShellExecuteEx` MUST be
  re-quoted such that a path argument containing spaces survives the round
  trip.
- FR-9. `ShellExecuteEx` MUST be invoked on a thread with COM initialized
  (`CoInitializeEx` with `COINIT_APARTMENTTHREADED`) and that thread MUST be
  locked to the OS thread (`runtime.LockOSThread`) for the duration of the call.
- FR-10. The non-Windows build MUST provide a stub that returns an error
  indicating elevation is unsupported on this platform, so `launcher` continues
  to compile and test on WSL.

### 4.3 Automatic fallback behavior

- FR-11. `LaunchInstallation` MUST first attempt the existing unelevated
  `cmd.Start()` path.
- FR-12. If and only if that attempt fails with error 740, the launcher MUST
  retry via the elevated path. All other start failures keep their current
  behavior and error messages.
- FR-13. On a successful elevated retry, the installation key
  (`"<region>_<name>"`) MUST be recorded in an in-memory, per-process set of
  "known to require elevation" installations. This set MUST NOT be persisted to
  disk.
- FR-14. On subsequent launches of an installation present in that set, the
  launcher MUST go directly to the elevated path, skipping the doomed
  unelevated attempt.
- FR-15. The set MUST be guarded by a mutex; `LaunchInstallation` is reachable
  concurrently (see `launcher/race_test.go`).
- FR-16. If atlas-tray is already running elevated, the normal `cmd.Start()`
  path succeeds and no fallback is triggered. No special-casing is required, but
  the elevation-required set MUST NOT be populated in that case.
- FR-17. If the user declines the UAC prompt, `LaunchInstallation` MUST return a
  `LaunchErrorElevationCancelled` error and MUST NOT create a tracked process
  entry, MUST NOT increment the instance counter for that installation, and MUST
  NOT add the installation to the elevation-required set.

### 4.4 Process tracking for elevated launches

- FR-18. `Process` MUST be able to represent a process that has no `*exec.Cmd`.
  Monitoring MUST NOT assume `Cmd` is non-nil. (Today `Process.Cmd` is
  unconditionally set at `launcher/manager.go:264` and the log line at
  `:274` dereferences `cmd.Process.Pid`.)
- FR-19. Exit detection for an elevated process MUST use
  `WaitForSingleObject(hProcess, INFINITE)` on a dedicated goroutine, followed
  by `GetExitCodeProcess`, feeding the same status transitions
  (`ProcessStatusStarting` → `Running` → `Stopped`/`Failed`) that
  `monitorProcessWithEarlyFailureDetection` produces for the `cmd.Wait()` path.
- FR-20. The process handle MUST be closed exactly once, after the wait
  completes, and MUST NOT leak if the manager shuts down first.
- FR-21. The 100 ms early-failure detection window (`launcher/manager.go:281`)
  MUST apply equally to elevated launches, so an elevated process that dies
  immediately is reported as a launch failure rather than a success.
- FR-22. `Process` and `ProcessInfo` MUST gain an `Elevated bool` field
  (`json:"elevated"`), false for normally launched processes.
- FR-23. `TerminateProcess` MUST NOT attempt a termination that is guaranteed to
  fail silently. When the target is elevated and atlas-tray is not, it MUST
  return an actionable error naming the constraint, e.g. *"'<name>' is running
  with administrator rights and cannot be terminated by an unelevated launcher.
  Restart atlas-tray as administrator, or close the game window."*
- FR-24. Elevated processes MUST still appear in `GetRunningProcesses` and
  `GetAllProcesses`.

### 4.5 Restart as administrator

- FR-25. atlas-tray MUST be able to report whether the current process is
  elevated, by checking the token elevation type
  (`GetCurrentProcessToken` → `GetTokenInformation(TokenElevation)`).
- FR-26. A "Restart as administrator" action MUST be available in the system
  tray context menu (`tray/tray.go`, alongside "Open Launcher" and "Exit") and
  in the main window UI.
- FR-27. Both entry points MUST be hidden — not merely disabled — when
  atlas-tray is already elevated.
- FR-28. Invoking the action MUST relaunch atlas-tray's own executable via the
  same `ShellExecuteEx` `runas` path, then shut the current instance down
  cleanly (same shutdown sequence as the tray's Exit item, so window state and
  settings are persisted before exit).
- FR-29. The current instance MUST NOT exit until the elevated relaunch has been
  confirmed started. If the user declines the UAC prompt, the current instance
  MUST continue running unchanged, with no error toast.
- FR-30. The restart MUST NOT terminate already-running game processes.

### 4.6 User feedback

- FR-31. After a successful elevated launch triggered by the 740 fallback, the
  frontend MUST show an informational (not destructive) toast:
  *"<name> requires administrator rights — launched with elevation."*
- FR-32. Launches that go straight to the elevated path because of the session
  memory (FR-14) MUST NOT repeat the toast on every launch; the toast is shown
  the first time per installation per session.
- FR-33. A declined UAC prompt MUST NOT produce an error toast. A brief neutral
  "Launch cancelled" message is acceptable; silence is also acceptable.
- FR-34. `App.LaunchInstallation` MUST return enough information for the
  frontend to distinguish these three outcomes (normal launch, elevated launch,
  cancelled) without parsing error message text.

## 5. Binding Surface

### Modified

```go
// app.go — return type changes from (string, error)
func (a *App) LaunchInstallation(region string, installationIndex int) (LaunchResult, error)
```

```go
// LaunchResult describes how a launch resolved, so the frontend can pick the
// right toast without string-matching an error.
type LaunchResult struct {
    ProcessID string `json:"processId"`          // empty when Cancelled
    Elevated  bool   `json:"elevated"`           // launched via the runas path
    Cancelled bool   `json:"cancelled"`          // user declined the UAC prompt
    FirstElevation bool `json:"firstElevation"`  // first elevated launch of this
                                                 // installation this session; drives FR-32
}
```

Error cases the frontend must handle:

- `err != nil` — a genuine launch failure; existing destructive toast behavior.
- `err == nil, Cancelled == true` — user declined UAC. No error toast (FR-33).
- `err == nil, Elevated && FirstElevation` — informational elevation toast
  (FR-31).
- `err == nil, Elevated && !FirstElevation` — silent success.
- `err == nil, !Elevated` — existing silent success behavior.

Changing the return type is a breaking binding change; `frontend/src/App.tsx:136`
(`await LaunchInstallation(region, installationIndex)`) must be updated and
`wails3 generate bindings` re-run.

### New

```go
// app.go
func (a *App) IsElevated() bool                 // FR-25; false on non-Windows
func (a *App) RestartAsAdministrator() error    // FR-28; returns nil on user cancel (FR-29)
```

`RestartAsAdministrator` returning `nil` after a declined prompt is deliberate:
cancellation is not an error condition. Callers must not treat `nil` as "the
restart happened" — on success the process is exiting, so the frontend simply
gets no further response.

### Modified struct

```go
// launcher — ProcessInfo gains:
Elevated bool `json:"elevated"`
```

## 6. Configuration Schema

**No changes.** No new fields in `config.Installation`, `config.Settings`, or
`config.WindowState`. `CurrentConfigVersion` and `CurrentSettingsVersion` are
unchanged and no new migration step is added to
`config/migration.go:applyConfigMigration`.

The elevation-required set (FR-13) lives only in memory on the
`InstallationManager` and is discarded on exit. This is a deliberate trade: it
keeps existing user config files byte-compatible and avoids a migration, at the
cost of one wasted `CreateProcess` attempt per elevated installation per
session.

## 7. Component Impact

**`launcher`**

- `manager.go` — `LaunchInstallation` gains the fallback branch and the
  elevation-required set; `Process`/`ProcessInfo` gain `Elevated`; the
  `cmd.Process.Pid` log at `:274` must handle a nil `Cmd`; `TerminateProcess`
  gains the elevated guard (FR-23); `categorizeStartupError` gains code-based
  740/1223 classification (FR-1).
- New `elevate_windows.go` — `ShellExecuteEx`/`runas` launch, `GetProcessId`,
  `WaitForSingleObject`, `GetExitCodeProcess`, token elevation check.
- New `elevate_other.go` — `//go:build !windows` stubs (FR-10).
- New `elevate_windows_test.go` — `//go:build windows` tests.
- `manager_test.go` / `error_handling_test.go` — coverage for the new error
  types and the nil-`Cmd` monitoring path, runnable on WSL.

**`tray`**

- `tray.go` — a "Restart as administrator" menu item between "Open Launcher" and
  the separator, added conditionally on `IsElevated()` returning false, with the
  same `defer recoverTrayCallback(...)` guard every other callback uses.

**`app.go`**

- `LaunchInstallation` return type change; new `IsElevated` and
  `RestartAsAdministrator`; `processesToInfo` carries the new `Elevated` field.

**`frontend`**

- `src/App.tsx` — handle the new `LaunchResult` shape at line 136; new toast
  variants for elevated / cancelled outcomes; a "Restart as administrator"
  control gated on `IsElevated()`.
- `bindings/github.com/Chronicle20/atlas-tray/` — regenerate.

Note: there is **no running-process UI today**. `App.tsx:5` imports only
`GetConfig`, `LaunchInstallation`, `ReorderInstallationsInRegion`,
`RenameRegion`, `UpdateWindowState`, `UpdateWindowVisibility` —
`GetRunningProcesses` and `TerminateProcess` are bound but unused. The
`Elevated` flag (FR-22) and the terminate guard (FR-23) therefore exist to make
a future process list correct, and are verified at the Go layer rather than in
the UI.

**`config`, `icons`, `validation`** — untouched.

## 8. Non-Functional Requirements

- **Windows version compatibility.** `ShellExecuteEx`, `GetProcessId`,
  `WaitForSingleObject`, and `GetTokenInformation` are all available on Windows
  10 and 11, which is the support target. No Windows 7 shims.
- **Build-tag discipline.** Every win32 call lives in a `_windows.go` file with
  a non-Windows counterpart. `go build ./...` and `go vet ./...` MUST succeed on
  WSL. Note that the root package and `tray` fail to build on WSL for an
  unrelated, pre-existing reason (missing `pkg-config` for the Wails webview
  cgo deps); this task must not make that worse, and `launcher` must stay
  fully buildable and testable on Linux.
- **Launch behavior.** A launched game remains independent of atlas-tray —
  exiting the launcher MUST NOT kill it. This holds for elevated launches too:
  the process handle is used only for waiting, never for termination on
  shutdown.
- **Handle safety.** No handle leaks. Every `hProcess` obtained from
  `ShellExecuteEx` is closed exactly once, including on the shutdown path
  exercised by `launcher/shutdown_test.go`.
- **Concurrency.** The elevation-required set and any new process fields MUST be
  race-clean under `go test -race`. `launcher/race_test.go` and
  `concurrency_test.go` are the existing guards.
- **Blocking.** `ShellExecuteEx` blocks the calling goroutine while the UAC
  dialog is up — potentially for as long as the user takes to respond. It MUST
  NOT be called on a goroutine holding `im.configLock`, `im.processLock`, or
  `im.counterLock`, and MUST NOT block the Wails main thread such that the UI
  becomes unresponsive.
- **Error surfacing.** No raw Win32 error numbers reach the user. Error 740 and
  1223 are translated into the outcomes in §4.6; anything else keeps the
  existing `<Type>: <Message>` formatting.
- **Filesystem safety.** No config or settings writes are added by this feature.
  The elevated relaunch (FR-28) MUST let the existing shutdown sequence persist
  state before exiting.
- **Performance.** The 740 fallback adds one failed `CreateProcess` per elevated
  installation per session (sub-millisecond); FR-14 removes it thereafter. Icon
  extraction and config write performance are unaffected.

## 9. Open Questions

1. **Elevated-launch working directory.** `ShellExecuteEx` honors `lpDirectory`,
   but a few installers ignore it and resolve relative paths against the
   executable's own location. Needs confirmation against the real MapleStory
   client during the manual Windows check.
2. **Argument re-quoting.** `parseArguments` splits a string into a slice; the
   elevated path needs the reverse. Whether to re-join the parsed slice with
   Windows quoting rules or pass the original raw string through unchanged is a
   design-phase decision. Passing the raw string is simpler but skips the
   validation the parse provides.
3. **Toast placement for FR-31.** Whether the "first elevation this session"
   bookkeeping lives in Go (`FirstElevation` on `LaunchResult`, as specified) or
   in frontend state. Go is specified because the elevation-required set already
   lives there; a design-phase reviewer may prefer otherwise.
4. **Main-window placement of the restart control.** FR-26 requires it in the
   window UI, but the exact location (header, a settings area, an overflow menu)
   is unspecified — there is no settings panel in `frontend/src/components/`
   today.
5. **Elevated-to-unelevated termination detection.** FR-23 needs to distinguish
   "elevated target, unelevated launcher" from "elevated target, elevated
   launcher" (where termination should just work). This is derivable from
   `IsElevated()` plus `Process.Elevated`, but behavior when atlas-tray was
   restarted elevated *after* an elevated game was launched by an earlier
   unelevated instance is undefined — that process isn't tracked at all, so it
   may be moot.

## 10. Acceptance Criteria

Automated, runnable on WSL:

- [ ] `LaunchErrorElevationRequired` and `LaunchErrorElevationCancelled` exist
      with distinct `String()` values, appended to the end of the enum.
- [ ] A unit test proves error-code classification for 740 and 1223 uses the
      numeric `syscall.Errno`, not substring matching, and that an unrelated
      error is not misclassified.
- [ ] `launcher` builds and its full test suite passes on Linux:
      `go test -tags=dev ./launcher -count=1 -race`.
- [ ] The non-Windows elevation stub returns an "unsupported on this platform"
      error and is covered by a test.
- [ ] `Process`/`ProcessInfo` carry `Elevated`, defaulting to false, and
      `processesToInfo` propagates it.
- [ ] Process monitoring handles a `Process` with a nil `Cmd` without panicking
      — covered by a test that constructs one directly.
- [ ] `TerminateProcess` on an elevated process from an unelevated launcher
      returns the FR-23 error rather than a generic failure.
- [ ] `go build ./...` and `go vet ./...` are no worse than the pre-change
      baseline on WSL (root + `tray` still blocked only by missing
      `pkg-config`).
- [ ] `wails3 generate bindings` has been re-run and
      `frontend/bindings/github.com/Chronicle20/atlas-tray/` reflects the new
      `LaunchInstallation` signature, `IsElevated`, and
      `RestartAsAdministrator`.
- [ ] `npm run build` (which runs `tsc`) succeeds in `frontend/`.

Manual, on Windows, against a real `requireAdministrator` MapleStory client —
**required before this task can be called done**:

- [ ] From an unelevated atlas-tray, launching the installation raises a UAC
      prompt; accepting it launches the game successfully.
- [ ] The informational elevation toast appears on that first launch.
- [ ] A second launch of the same installation in the same session goes straight
      to the UAC prompt (no visible failure first) and does **not** repeat the
      toast.
- [ ] Declining the UAC prompt produces no error toast and leaves no failed
      process entry.
- [ ] The elevated game appears in `GetAllProcesses` with `elevated: true` and a
      correct PID.
- [ ] Closing the elevated game is reflected as a status transition to stopped
      (exit detection works via the handle wait).
- [ ] Exiting atlas-tray leaves the elevated game running.
- [ ] "Restart as administrator" appears in the tray context menu and the main
      window when unelevated, and is absent in both when elevated.
- [ ] Choosing it raises one UAC prompt; accepting restarts atlas-tray elevated,
      with window position/size and settings preserved.
- [ ] Declining it leaves the current unelevated instance running normally, with
      no error.
- [ ] From the elevated instance, launching the same installation produces no
      UAC prompt at all.
- [ ] A normal (non-elevated-manifest) installation still launches with no UAC
      prompt and no behavior change.
- [ ] The tray icon renders correctly and no tray callback panics occur
      throughout.
