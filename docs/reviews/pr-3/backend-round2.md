# Backend Audit — Round 2 — feature/initial-implementation

- **Scope:** `git diff 5a0dd1c..HEAD` Go code: `app.go`, `main.go`, `assets.go`/`assets_dev.go`, `build_dev.go`/`build_production.go`, `config/`, `launcher/`, `tray/`, `icons/`, `validation/`, plus `app_test.go`, `first_run_test.go`.
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-09
- **Host:** Linux/WSL (Windows-tagged code NOT executed)
- **Build:** PASS for `config`, `launcher`, `validation`, `icons` — **BLOCKED** (not FAIL) for root package (`.`) and `tray/` per the documented `pkg-config` exception
- **Tests:** 87 passed, 0 failed (per-package, all with `-race`: config 39, launcher 27, validation 10, icons 11)
- **Overall:** NEEDS-WORK

This run executes the full GO-* checklist that the previous audit (`backend.md`) never reached — that run gated on `go build ./...` failing on `assets.go`'s embed pattern and stopped at Phase 1. This run treats the `pkg-config` failure on the root package and `tray/` as the documented missing-toolchain exception and proceeds through Phase 3 for everything that does build.

## Build & Test Results

```
go build ./...
```
```
github.com/wailsapp/wails/v3/internal/operatingsystem: exec: "pkg-config": executable file not found in $PATH
github.com/wailsapp/wails/v3/internal/assetserver/webview: exec: "pkg-config": executable file not found in $PATH
```
Both failures are `pkg-config`/GTK/webkit toolchain absence, reached only when compiling the root package (which pulls in Wails' asset server/webview) and `tray/`. Recorded as **blocked**, per the Phase 1 exception, not a code defect.

```
go build ./config/... ./launcher/... ./validation/... ./icons/...
```
Clean, no output, exit 0.

```
go test -tags=dev -race ./config/ -count=1     → ok (39 subtests pass, 1.17s)
go test -tags=dev -race ./launcher/ -count=1   → ok (27 subtests pass, 15.76s)
go test -tags=dev -race ./validation/ -count=1 → ok (10 subtests pass, 1.02s)
go test -tags=dev -race ./icons/ -count=1      → ok (11 subtests pass, 1.03s)
```
All four run clean under `-race`, individually and repeatably.

`gofmt -l .` → empty (clean). `go vet ./config/ ./launcher/ ./validation/ ./icons/` → no output (clean).

**A note on combined-run instability (not a code finding):** running all four packages in one `go test` invocation intermittently produced `TempDir: stat /var/tmp/atlas/scratch: no such file or directory` and one flaky validation failure. Every occurrence coincided with the Bash tool itself reporting `output file ... could not be read (ENOENT) ... another Claude Code process in the same project deleted it during startup cleanup` — i.e. a concurrent process in this sandbox was wiping the scratch tree the sandbox's own `t.TempDir()` roots live under, independent of anything in the code. Re-running the same combined command after the scratch tree stabilized reproduced the failures again at a different point, and isolated per-package runs (above) never failed once across multiple repeats. This is **not** the tracked D2 (`APPDATA` global) defect — D2 is a real, deliberately-deferred cross-package interference bug, but the failures here are `t.TempDir()` itself erroring before any test logic runs, which is the sandbox's temp-root being deleted out from under the process. Not counted as GO-15; flagged here for transparency rather than silently omitted.

## Hard-check items (explicitly requested)

1. **`MoveInstallation` rewrite (`config/models.go:132-160`).** The `len==2` special case is gone. The implementation is remove-then-insert against the post-removal slice with no index adjustment (`config/models.go:145-159`), and `config/models_test.go:211-245` (`TestMoveInstallationExhaustive`) checks every `(n, from, to)` for n=2..6 against an independent reference implementation (`referenceMove`, `models_test.go:190-209`). Traced by hand for n=3 from=0→1, n=5 from=0→4, n=5 from=3→4 (the three failing cases cited in the original fix-plan) — all now correct. **Confirmed fixed.**
2. **`ConfigManager`/`SettingsManager` mutex re-entrancy.** Every method that takes the write lock (`LoadConfig`, `SaveConfig`, `UpdateConfigSafely`, `RepairConfig` in `config/config.go`; `Load`, `Save`, `SetConfigPath`, `UpdateWindowState`, `UpdateWindowVisibility`, `SetMinimizeToTrayOnClose`, `Reset` in `config/settings.go`) calls only `*Locked`-suffixed unexported helpers internally, never the public locking wrapper. `UpdateConfigSafely` (`config/config.go:524-553`) calls `cm.validateConfigLocked` and `cm.saveConfigLocked` — both unlocked variants — while holding `cm.mu.Lock()`. No path re-acquires an already-held lock. **No deadlock found; TestConfigManagerConcurrentAccess and TestSettingsManagerConcurrentAccess both pass under `-race`.**
3. **`GetConfig()` deep copy.** `config/config.go:216-221` returns `cm.config.clone()`; `clone()` (`config/models.go:67-74`) copies the map and every installation slice. Checked every caller of `.GetConfig()`: `app.go:84` (feeds `NewInstallationManager`, read-only downstream — `launcher/manager.go:420-433` only reads `im.config`), `app.go:160` (returned straight to the frontend), `app.go:337` (feeds `UpdateConfig`, also read-only downstream). No caller mutates through the returned value expecting it to reach the manager. **Confirmed no remaining mutation-through-getter dependency.**
4. **`launcher` `exec.Command` switch + goroutine deletion.** `launcher/manager.go:176` uses `exec.Command`, not `exec.CommandContext`; the comment at `:172-175` states the rationale. `Shutdown()` (`:391-417`) cancels the manager's own context, logs and clears process *tracking* only — it never touches `Cmd.Process`. `launcher/shutdown_test.go` launches a real `sleep 60`, calls `Shutdown()`, and asserts via `/proc/<pid>/stat` that the process is still alive 200ms later; it passed. Termination detection: `monitorProcessWithEarlyFailureDetection` (`manager.go:807-865`) is started per-launch (`:245`) and is the sole source of truth via `Cmd.Wait()` — it is not bound to the manager's context, so it continues to observe termination (updating a `Process` struct that is no longer reachable from `im.processes` after `Shutdown()`, but does not leak an OS-level process or hang). **No orphaned child processes found; termination detection is intact for the lifetime of the app process.** One caveat: the pre-existing `monitorProcess` function at `manager.go:284-317` (the old, non-early-failure-detecting monitor) is now dead code — nothing calls it (`grep -rn "\bmonitorProcess\b" launcher/*.go` shows only its own declaration). Not a correctness bug, but noted.

## Checklist Results

### Platform & Build Tags

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01 | Windows-only code is build-tagged | PASS | No file in the diff is windows-only in the sense of failing to compile elsewhere; `launcher/manager.go` imports `syscall` but every use (`SysProcAttr{}`, `SIGTERM`) is part of Go's cross-platform stdlib and the package builds and passes tests on Linux (verified above). `tray/windows_compatibility_test.go:1` carries `//go:build windows` correctly. |
| GO-02 | Non-Windows stub exists | N/A | No `_windows.go`/`_other.go` pair exists anywhere in the diff — `icons/extractor.go` is a single cross-platform file whose Windows PE extraction is a stub in the same file (`icons/extractor.go:199-222`), tracked as a known-deferred missing feature, not a build-tag pair. |
| GO-03 | Stub signatures match | N/A | No platform pair exists (see GO-02). |
| GO-04 | Stubs return errors, not fake success | N/A | No platform pair exists (see GO-02). The icon extraction stub (`icons/extractor.go:198-219`) does return a fake-success placeholder image rather than an error, but this is the explicitly known-deferred item from the fix-plan ("Icon extraction is a stub... not in scope for this fix pass"), not a build-tag stub covered by this check. |
| GO-05 | No runtime OS check where a tag belongs | **FAIL** | `launcher/manager.go:197` — `if runtime.GOOS == "windows" { cmd.SysProcAttr = &syscall.SysProcAttr{} }` guards a platform-specific API call with a runtime check rather than a build tag. In practice this is inert (the assigned struct is empty and `syscall.SysProcAttr`'s own definition is already build-tag-scoped per-GOOS by the stdlib), so it is not a linking hazard the way the guideline's canonical example is — but it is a literal, textbook match for the pattern the check exists to catch, and the file compiles without it needing to (deleting the `if` and assigning unconditionally would compile identically on Linux). |

### Binding Surface (`app.go`)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-B1 | Bound methods nil-check their manager | PASS | Every method on `App` that dereferences `a.settingsManager`, `a.configManager`, `a.trayManager`, or `a.installationManager` guards it first — e.g. `app.go:130,143,157,165,175,185,195-196,216,222-223,230,237,246,268,285,294,303,320,352-353,363-364,397-398,413-414,429-430,439-440,448-449,457-458,498-499,551-552,636-637,694-695,760-761`. |
| GO-B2 | Getters return usable zero values | PASS | `app.go:158` `return make(config.Config)`; `app.go:286,295,449` `return make(map[string]*launcher.Process)`; `app.go:131` returns `config.DefaultSettings()` (non-nil) when `settingsManager` is nil. |
| GO-B3 | No business logic in `app.go` | **FAIL** | Duplicate-name checks, region-existence checks, and index-bounds checks are implemented inline inside the `UpdateConfigSafely` closures rather than delegated to `config`/`validation`: `app.go:666-672` (duplicate name check in `AddInstallation`), `app.go:734-738` (duplicate name check excluding self in `UpdateInstallation`), `app.go:506-523` (bounds + no-op check in `ReorderInstallationsInRegion`, duplicating what `config.MoveInstallation` already no-ops on), `app.go:578-596` (existence + case-insensitive collision check in `RenameRegion`). `RetryFailedProcess` (`app.go:473-486`) contains installation-matching-by-name-and-path logic that belongs in `launcher`. This is more than "argument resolution + delegation + result mapping." |
| GO-B4 | Signatures are marshallable | **FAIL** | `app.go:284` `GetRunningProcesses() map[string]*launcher.Process`, `app.go:293` `GetAllProcesses() map[string]*launcher.Process`, and `app.go:447` `GetFailedProcesses() map[string]*launcher.Process` return `launcher.Process`, which embeds `Cmd *exec.Cmd` (`launcher/manager.go:42`) — `exec.Cmd` carries unexported fields, `io.Reader`/`io.Writer` interface fields, and (on the platform this targets) OS process handles; none of the `Process` struct's fields carry `json` tags (`launcher/manager.go:36-47`). This is not a marshallable type by the guideline's own definition ("strings, numbers, bools, slices, maps, and structs with JSON tags"). |
| GO-B5 | Bound signature changes are frontend-consistent | PASS (for the flagged methods) | `grep -rn "GetRunningProcesses\|GetAllProcesses\|GetFailedProcesses" frontend/src` returns nothing — the frontend does not call any of the three GO-B4-flagged methods, so the marshalling problem above is a latent defect in the binding surface, not a currently-broken frontend call site. |
| GO-B6 | Errors are user-readable | PASS | Spot-checked returned errors are actionable prose (e.g. `app.go:172` "refusing to overwrite %s: the existing configuration could not be loaded..."). No raw Go/runtime internals observed leaking through the outermost message. |
| GO-B7 | `OnStartup` degrades rather than aborts | PASS | `app.go:41-90` — every failure path (`settingsManager.Load`, `ValidateSettings`, `configManager.LoadSettings`, `configManager.LoadConfig`) logs and falls through; `OnStartup` always `return nil`. |
| GO-B8 | `OnShutdown` is defensive | PASS | `app.go:94-126` nil-checks `settingsManager`, `configManager`, `trayManager`, `installationManager` individually before touching each; no unbounded blocking call. |

### Config & Persistence

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-C1 | Schema change bumps version constant | N/A | No on-disk shape changed in this fix round; `CurrentConfigVersion`/`CurrentSettingsVersion` remain `1` (`config/models.go:5-6`). |
| GO-C2 | Migration step added | N/A | Same reasoning as GO-C1 — no new version to migrate to. |
| GO-C3 | Migration tested from a fixture | N/A | Same reasoning; existing legacy→v1 fixture tests (`config/migration_test.go:13,72`) are unchanged and still pass. |
| GO-C4 | Load does not overwrite unparseable config | PASS | `config/config.go:167-174` (`saveConfigLocked` refuses to write when `!cm.loaded` and a file already exists) plus `config/corrupt_config_test.go` (`TestConfigManager_CorruptConfigIsNotOverwritten`) proves the original corrupt file is byte-identical after a load-then-save cycle. This is the A2 fix confirmed. |
| GO-C5 | Directory created before write | PASS | `config/config.go:101,182`; `config/settings.go:39,95`; `icons/extractor.go:135,257`. |
| GO-C6 | User mutations persist immediately | PASS | `AddInstallation`, `UpdateInstallation`, `DeleteInstallation`, `ReorderInstallationsInRegion`, `RenameRegion` all route through `configManager.UpdateConfigSafely`, which calls `saveConfigLocked()` before returning (`config/config.go:546`) — no mutation waits for `OnShutdown`. |
| GO-C7 | Emptied region is deleted | PASS | `config/models.go:87-96` (`RemoveInstallation` deletes the key when the slice empties). |
| GO-C8 | Region order alphabetical, installation order preserved | PASS | `GetRegions` sorts (`config/models.go:105-122`); `MoveInstallation` and every other mutator never sorts a region's slice (models.go:132-160, 82-84, 86-96, 98-103). |
| GO-C9 | Index methods bounds-check | PASS | `RemoveInstallation` (`models.go:88`), `UpdateInstallation` (`models.go:100`), `MoveInstallation` (`models.go:139-143`) all bounds-check and no-op; `config/models_test.go:247-278` (`TestMoveInstallationInvalid`) covers negative/out-of-range/same-index cases explicitly. |

### Validation & Launching

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-V1 | Frontend input validated before use | PASS | `AddInstallation`/`UpdateInstallation` call `a.ValidateInstallationInput` (`app.go:643,701`), which runs `validation.NewInstallationValidator` (`app.go:616-631`), before the mutation closure runs. `RenameRegion` validates via `validation.NewInstallationValidator().ValidateRegionName` (`app.go:563-565`). |
| GO-V2 | Config from disk validated on load | PASS | `config/config.go:130-147` — `loadConfigLocked` calls `cm.validateConfigLocked()` after migration and retries recovery on failure. |
| GO-V3 | Validation accumulates errors | PASS | `validation/validation.go:26-52` (`ValidationResult`/`AddError`); `ValidateInstallation` (`validation.go:73-98`) calls multiple `validate*` helpers against the same `result` rather than returning on the first failure. |
| GO-V4 | Arguments parsed, not shelled | PASS | `launcher/manager.go:176` `exec.Command(installation.Path)` with `cmd.Args` built from `parseArguments` (`manager.go:180-184, 479-533`); no `/bin/sh`, `cmd.exe`, or shell string anywhere in `launcher/`. |
| GO-V5 | Launch errors are typed | PASS | `launcher/manager.go:59-81` defines `LaunchError`/`LaunchErrorType`; used at `manager.go:168-170,204-207,274-277`. |
| GO-V6 | No orphaned processes | PASS | See hard-check item 4 above — `Shutdown()` logs and clears tracking without terminating launched games (by design, per requirement 2.5), and does not leak launcher-internal goroutines beyond the process's own lifetime. `launcher/shutdown_test.go` and `launcher/race_test.go` both pass under `-race`. |

### General

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-G1 | Errors wrapped with `%w` | **FAIL** | Widespread use of `%v` instead of `%w` when wrapping an `err` for re-raising: `app.go:370,377,388,404,420,851`; `icons/extractor.go:99,109,117,125,136,150,156,168,258,264,270,322,335`; `launcher/manager.go:182,559,585,656`. (Some call sites, e.g. `config/config.go:118,134`, correctly use `%w`.) |
| GO-G2 | No panic reachable from a callback | **FAIL** | `recover()` does not appear anywhere in the codebase (`grep -rn "recover(" tray/*.go launcher/*.go app.go main.go` — no matches). Tray callbacks are unrecovered: `tray/tray.go:53-55` (`OnClick`), `:61-64` and `:70-75` (menu item `OnClick` handlers) all call into `t.toggleMainWindow`/`t.ShowMainWindow`/`t.quitCallback()` with no `recover`, and `quitCallback`'s default (`tray/tray.go:30`) calls `app.Quit()` on an unchecked `app` field. The sole new goroutine, `go im.monitorProcessWithEarlyFailureDetection(processID)` (`launcher/manager.go:245`), is also unrecovered. Not independently provable panic-free — this is a static-analysis finding only; the tray path cannot be exercised on this host (see Unverifiable section). |
| GO-G3 | Tray init failure is non-fatal | PASS | `main.go:64-67` — failed `Initialize()` logs a warning and calls `mainWindow.Show()` as fallback. |
| GO-G4 | Table-driven tests added | PASS | Pervasive across the diff, e.g. `config/models_test.go:211-245` (`TestMoveInstallationExhaustive`), `config/models_test.go:247-278`, `validation/validation_test.go` (`tests := []struct{...}` + `t.Run`), `icons/extractor_test.go`. |
| GO-G5 | Filesystem tests use `t.TempDir()` | PASS | Predominant pattern; a handful of tests (`config/config_test.go:11-14`, `config/integration_test.go:18`, `config/migration_test.go`, `config/settings_test.go`) use `os.MkdirTemp(...)` + `defer os.RemoveAll(...)` instead of `t.TempDir()` — functionally equivalent isolation (dynamic, cleaned-up path; `APPDATA` is overridden and restored via `defer`), but a stylistic deviation from the convention, not a fixed-path violation. No hardcoded real `%APPDATA%` paths found in any new test. |
| GO-15 | No isolation-only tests | PASS (with a caveat) | All four packages pass individually, repeatably, under `-race` (87/87 subtests, see Build & Test Results). The intermittent combined-run failures observed were traced to the sandbox's own scratch-directory churn (see note above), not to test interdependence; they could not be reproduced as a stable, code-attributable isolation failure. |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l .` — no output. |

## Unverifiable on This Host

- **`tray/` package — entirely unverified at runtime.** Cannot build (`pkg-config` missing) or execute on Linux/WSL. GO-G2's tray-callback finding is static-analysis only (absence of `recover()` in source); whether a panic is actually reachable through Wails' `SystemTray`/`Menu` callback machinery cannot be confirmed or denied here. `tray/windows_compatibility_test.go` carries `//go:build windows` and never ran.
- **Root package (`app.go`+`main.go` as compiled into the actual binary) — cannot build** for the same `pkg-config` reason; `app.go`/`main.go` were reviewed as source only, not compiled or executed as part of a running Wails application. `app_test.go` and `first_run_test.go` were not run (they live in `package main`, which does not build here).
- **Window show/hide, position/size restoration, tray icon rendering, click handling** — none of this executes without a real Windows/webview environment.
- **Actually launching a Windows `.exe` and observing the detached-process behavior** — `launcher/shutdown_test.go` proves the Linux analog (`sleep`, `/proc` liveness) but the Windows `SysProcAttr{}` detachment path (`launcher/manager.go:196-201`) itself is unverified on this host.
- **Win32 icon extraction** — `icons/extractor.go:198-219` is a known, already-tracked stub; not evaluated further per the deferred-items list.

## Summary

### Blocking (must fix)
- **GO-B4**: `app.go:284,293,447` return `map[string]*launcher.Process`, and `launcher.Process` (`launcher/manager.go:36-47`) embeds `Cmd *exec.Cmd`, a non-marshallable type with no JSON tags on the struct at all.
- **GO-B3**: business logic (duplicate-name checks, region-collision checks, bounds re-checks, installation-matching) implemented inline in `app.go` instead of the owning package — `app.go:473-486,506-523,578-596,666-672,734-738`.
- **GO-G1**: pervasive `%v`-instead-of-`%w` error wrapping — `app.go:370,377,388,404,420,851`; `icons/extractor.go:99,109,117,125,136,150,156,168,258,264,270,322,335`; `launcher/manager.go:182,559,585,656`.
- **GO-G2**: no `recover()` anywhere in the codebase; unrecovered tray callbacks (`tray/tray.go:53-55,61-64,70-75`) and the launcher's monitor goroutine (`launcher/manager.go:245`).
- **GO-05**: `launcher/manager.go:197` guards a platform-specific API call with `runtime.GOOS == "windows"` instead of a build tag (currently inert in practice, but a literal match for the anti-pattern).

### Non-Blocking (should fix)
- Dead code: `launcher/manager.go:284-317` (`monitorProcess`) is superseded by `monitorProcessWithEarlyFailureDetection` and is no longer called from anywhere.
- Stylistic: several config tests (`config/config_test.go`, `config/integration_test.go`, `config/migration_test.go`, `config/settings_test.go`) use `os.MkdirTemp`/`os.RemoveAll` instead of `t.TempDir()`. Functionally isolated, but inconsistent with the rest of the suite.
- The combined multi-package `go test` run showed instability in this specific sandbox, traced to the sandbox's scratch directory being deleted by a concurrent process rather than to the code; worth re-confirming with a single stable combined run before merge, per the fix-plan's own verification checklist (item 2).
