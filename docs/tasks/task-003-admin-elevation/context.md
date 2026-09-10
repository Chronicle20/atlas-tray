# task-003-admin-elevation — Implementation Context

Companion to `plan.md`. Everything here was verified in this worktree at
planning time; nothing is cited from memory.

## Worktree

- Path: `.worktrees/task-003-admin-elevation/`
- Branch: `task-003-admin-elevation`
- Base: `main` @ `4494e65`

## Key files, as they actually are today

| File | Lines | What matters |
|---|---|---|
| `launcher/manager.go` | 922 | `LaunchInstallation` at `:184-306`; `Process` at `:34`; `ProcessInfo` at `:47`; `ToInfo` at `:65`; `LaunchErrorType` enum at `:104-117`; `String()` at `:119-138`; `TerminateProcess` at `:344`; `Shutdown` at `:381`; `getExecutableDirectory` at `:481`; `parseArguments` at `:500`; `validateInstallationForLaunch` at `:696`; `categorizeStartupError` at `:748`; `categorizeRuntimeError` at `:775`; `monitorProcessWithEarlyFailureDetection` at `:824` |
| `launcher/sysprocattr_windows.go` / `_other.go` | 15 / 11 | The existing build-tag pair; `configureDetachedProcess(cmd)` is the pattern to follow |
| `app.go` | 860 | `App` struct at `:17`; `LaunchInstallation` at `:288`; `processesToInfo` at `:480`; `RetryFailedProcess` at `:488` |
| `main.go` | 147 | `trayManager.Initialize()` at `:78`; `appService.SetTrayManager` at `:106` |
| `tray/tray.go` | 217 | `TrayManager` at `:33`; `Initialize` at `:63`; menu built at `:96-113`; `recoverTrayCallback` at `:46` |
| `frontend/src/App.tsx` | 394 | imports at `:1-12`; `handleLaunch` at `:130-158`; header button group at `:288-307` |

Test files in `launcher/`: `manager_test.go` (27K), `error_handling_test.go`
(8K), `race_test.go` (3.4K), `shutdown_test.go` (2.3K) — 30 test functions
total. **There is no `concurrency_test.go`**, despite design §2.1 naming one.

`LaunchInstallation` has 14 call sites across those test files; 6 discard the
first return value and need no change, 8 use it as a process ID string and must
become `result.ProcessID` (enumerated in plan Task 4 Step 5).

## Verified `golang.org/x/sys/windows` symbols (v0.31.0)

`golang.org/x/sys v0.31.0` is currently an **indirect** dependency
(`go.mod:44`). Task 3 promotes it to direct via `go mod tidy`.

**Present and confirmed** (grepped in `$(go env GOMODCACHE)/golang.org/x/sys@v0.31.0/windows/`):

| Symbol | Location |
|---|---|
| `WaitForMultipleObjects` | `syscall_windows.go:832` |
| `GetExitCodeProcess` | `zsyscall_windows.go:2311` |
| `GetProcessId` | `zsyscall_windows.go:2522` |
| `CreateEvent`, `SetEvent`, `CloseHandle` | `zsyscall_windows.go:1783`, `:3221`, `:1745` |
| `CoInitializeEx`, `CoUninitialize` | `zsyscall_windows.go:3779`, `:3792` |
| `OpenCurrentProcessToken`, `Token.IsElevated()` | `security_windows.go:658`, `:757` |
| `UTF16PtrFromString`, `NewLazySystemDLL` | `syscall_windows.go:106`, `dll_windows.go:284` |
| `DecomposeCommandLine`, `CommandLineToArgv` | `exec_windows.go:147`, `:179` |
| `INFINITE`, `WAIT_OBJECT_0`, `SW_SHOWNORMAL`, `COINIT_APARTMENTTHREADED` | `types_windows.go:172`, `:175`, `:898`, `:3469` |
| `ERROR_ELEVATION_REQUIRED` (740), `ERROR_CANCELLED` (1223) | `zerrors_windows.go:699`, `:929` |

**ABSENT — the design is wrong about these:**

- `ShellExecuteEx` — does not exist. Only `ShellExecute` (`ShellExecuteW`,
  `zsyscall_windows.go:4140`), which returns no process handle and is therefore
  useless for exit detection.
- `SHELLEXECUTEINFO` / `SHELLEXECUTEINFOW` — no such type.
- `SEE_MASK_NOCLOSEPROCESS`, `SEE_MASK_FLAG_DDEWAIT`, any `SEE_MASK_*` — no such
  constants.
- `HWND` — no such type; use `windows.Handle` for the `hwnd` field.

Design §3.2 chose `x/sys/windows` specifically to avoid hand-rolling a
`SHELLEXECUTEINFO` layout, citing this repo's history of win32 breakage. That
reasoning is sound but the premise is false: the struct and the `ShellExecuteExW`
proc **must** be hand-declared (plan Task 3). The mitigation is
`TestShellExecuteInfoSizeMatchesArchitecture`, which pins `unsafe.Sizeof` to 112
bytes on 64-bit. Everything else in §3.2 still holds — the rest of the win32
surface comes from the maintained binding.

## Verification levers available on WSL

| Command | Covers |
|---|---|
| `go test -tags=dev ./launcher -count=1 -race` | The whole launcher package, including all new cross-platform tests |
| `GOOS=windows go build ./launcher/` | **Type-checks `elevate_windows.go`.** Confirmed working in this environment — the launcher package needs no cgo |
| `GOOS=windows go vet -tags=dev ./launcher/` | Same, plus `elevate_windows_test.go` |
| `cd frontend && npm run build` | Runs `tsc` first; the only frontend verification that exists |
| `gofmt -l app.go main.go tray/ launcher/` | Formatting |

**Pre-existing baseline, not a regression:** the root package and `tray` do NOT
build on WSL — missing `pkg-config` for the Wails webview cgo deps. Tasks 7 and 8
touch only those packages and cannot be compiled locally; CI on `windows-latest`
is their first real check. The task report must say so plainly rather than claim
a verification that did not happen.

## Decisions carried from the design

| Decision | Where | Why it is not negotiable |
|---|---|---|
| Elevation classification is cross-platform, not `!windows`-stubbed | Task 1 | PRD Acceptance Criterion 2 requires a WSL-runnable test of numeric 740/1223 classification. A stub returning `false` makes that test impossible. Errnos 740/1223 are never produced by Linux, so nothing real is misclassified |
| Numeric check goes **before** the substring ladder in `categorizeStartupError` | Task 1 | The ladder's first branch matches "permission"/"access", and a localized 740 message plausibly contains either. Wrong order → reported as Permission Denied → fallback never fires |
| Enum members appended, `LaunchErrorDirectoryNotFound` stays 7 | Task 1 | `LaunchError.Type` serializes as an integer |
| One `processWaiter` interface, one monitor goroutine | Task 2 | The monitor distinguishes startup termination from runtime failure, orders `processLock` before `counterLock`, and recovers panics because an uncaught panic in a tray app is a silent death. A duplicate copy would drift, and FR-19/FR-21 require identical behavior |
| `exitCoder` widening rather than a fabricated `*exec.ExitError` | Task 2 | An `*exec.ExitError` is not portably constructible and would lie about provenance |
| `Shutdown` cancels waiters via a cancel event, `sync.Once` closes handles | Tasks 2, 3 | A bare `WaitForSingleObject(h, INFINITE)` strands the goroutine and handle for the game's lifetime — invisible in production, a real leak in `shutdown_test.go`, which runs in-process |
| Config lock released before the start phase | Task 4 | `ShellExecuteEx` blocks while the UAC dialog is up. Holding `configLock` across it stalls `UpdateConfig` and `GetInstallations` for that duration. PRD NFR "Blocking" forbids it |
| `resolveInstallation` returns `config.Installation` **by value** | Task 4 | Dropping the long lock hold without the copy would introduce a race with `UpdateConfig`. The copy is a genuine snapshot — `config.Installation` is a flat struct of value fields |
| `LaunchResult` lives in `launcher`, not `app.go` (deviation from PRD §5) | Task 4 | Follows the `launcher.ProcessInfo` precedent, and lets the orchestration tests assert on it without importing the root package, which does not build on WSL |
| Injectable seams: `startUnelevated`, `elevatedLaunch`, `selfElevated` | Tasks 4, 5, 6 | Turns "manual Windows check only" into ~10 WSL-runnable assertions covering the entire fallback decision tree. This is the main reason the orchestration lives in cross-platform code |
| Arguments: `parseArguments` for validation, then `syscall.EscapeArg` + join | Task 3 | `EscapeArg` is the same function the Go runtime uses to build a `CreateProcess` command line, and `ShellExecuteEx` hands `lpParameters` through the same `CommandLineToArgvW` conventions — identical `argv` by construction. Passing the raw string would let the elevated path accept an argument string the unelevated path rejects |
| Elevation set is in-memory, per-process, never persisted | Task 5 | PRD §6: keeps existing `config.json` byte-compatible and avoids a migration. Cost is one wasted `CreateProcess` per elevated installation per session, removed thereafter by FR-14 |
| `markNeedsElevation` runs only **after** a successful elevated launch | Task 5 | FR-17: a cancelled or failed attempt must not poison the set |
| Handle-based termination for elevated processes is out of scope | Task 6 | There is no process-list UI today, so no user path reaches `TerminateProcess` for an elevated process. The FR-23 guard exists to make a future UI correct; adding a handle kill now would be untestable and unexercised |
| Callback presence is the tray item's visibility switch | Task 8 | FR-27 wants hidden, not disabled. Keeps `tray` free of elevation knowledge and avoids a `tray → launcher` import |
| Restart control goes in the existing header | Task 9 | There is no settings panel in `frontend/src/components/`, and inventing one is out of scope. The header is already the app's action bar |

## Traps

1. **`main.go` wiring order.** `trayManager.Initialize()` at `:78` builds the
   menu. `SetRestartAsAdministratorCallback` and `SetQuitFunc` must be called
   before it. Getting this wrong produces a menu item that never appears, with
   no error anywhere — the single most likely silent failure in this task.
2. **Stale bindings.** After the `LaunchInstallation` signature change,
   `wails3 generate bindings` is mandatory. A stale
   `frontend/bindings/github.com/Chronicle20/atlas-tray/` fails only at runtime.
3. **This codebase's characteristic defect class** — a swallowed error surviving
   as a plausible zero value that something later writes to disk. Watch it in
   `GetProcessId` (a zero PID is *deliberately* tolerated and logged, and must
   not become a launch failure), in `CoInitializeEx` (S_FALSE = 1 is success,
   not an error), and in `CreateEvent` failure (which must close the already-open
   process handle before returning).
4. **`ERROR_CANCELLED` must survive to the caller un-categorized.** `start`
   returns the raw error from `elevatedLaunch`; `LaunchInstallation` checks
   `isElevationCancelled` *before* calling `categorizeStartupError`. Categorizing
   first would flatten the errno into a message string and the cancellation would
   read as a failure.
5. **Argument parse errors are validated twice** — in phase 2 of
   `LaunchInstallation` (which produces the existing `Invalid Arguments: Failed
   to parse...` message) and in `buildCommand`. That is intentional, not
   redundancy to clean up: phase 2 owns the user-facing message, and
   `buildCommand` returns rather than swallows so the error can never go missing.
6. **`-tags=dev` is mandatory** on every `go test` invocation. Without it the
   production build tags expect embedded frontend assets that only exist after a
   frontend build.

## Dependency order

```
Task 1 (error classification)
Task 2 (processWaiter, nil-Cmd safety)
   └─ Task 3 (platform seams: elevate_windows.go + elevate_other.go)
         └─ Task 4 (LaunchResult + phase split)
               └─ Task 5 (740 fallback + elevation set)
                     └─ Task 6 (terminate guard)
                           └─ Task 7 (app.go binding surface)
                                 └─ Task 8 (tray + main.go)
                                       └─ Task 9 (bindings + frontend)
```

Tasks 1 and 2 are independent of each other and could be done in either order.
Everything from Task 3 onward is strictly sequential. Task 3 creates both
platform files in one commit deliberately: CI builds and tests on
`windows-latest`, so a commit that leaves the Windows build broken breaks CI.
