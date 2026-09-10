# Frontend Guidelines Audit

- **Scope:** `frontend/src/App.tsx` only (commits b51dd42, 3966c7b; diff `e084cda..b132be8`)
- **Guidelines Source:** `.claude/skills/frontend-dev-guidelines/`
- **Date:** 2026-09-10
- **Build (`npm run build`):** BLOCKED — `frontend/bindings/` is gitignored/untracked, `wails3` cannot be installed in this environment (missing `pkg-config`), `node_modules` is absent. Manual type-check performed instead (see below).
- **Tests:** none exist in this project
- **Overall:** NEEDS-WORK

## Build / Manual Type-Check Results

`npm run build` could not run (no bindings, no node_modules, wails3 unavailable — matches the documented `TS2307` failure mode, not a source defect). As a substitute, the binding surface was verified directly against the Go source that CI's `wails3 generate bindings` step would generate from:

- `app.go:310` — `func (a *App) LaunchInstallation(region string, installationIndex int) (launcher.LaunchResult, error)` — object by value, not nullable. Matches `App.tsx:158` (`const result = await LaunchInstallation(...)`, direct `.cancelled`/`.elevated`/`.firstElevation` access with no null guard needed).
- `launcher/manager.go:182-187` — `LaunchResult{ProcessID, Elevated, Cancelled, FirstElevation}` JSON tags (`processId`, `elevated`, `cancelled`, `firstElevation`) match every field accessed in `App.tsx:164,175,184`.
- `app.go:368` — `func (a *App) IsElevated() bool` matches `App.tsx:115-116` (`IsElevated().then(setIsElevated)`, `setIsElevated: Dispatch<SetStateAction<boolean>>`).
- `app.go:380` — `func (a *App) RestartAsAdministrator() error` matches `App.tsx:213` (`await RestartAsAdministrator()`, return value unused).
- `frontend/src/components/ui/toast.tsx:29-33` — `cva` variants include `default` and `success`; both are used at `App.tsx:177` and `App.tsx:190` and are valid.
- Go side confirmed untouched by this diff: `git diff --stat b51dd42..3966c7b` shows only `frontend/src/App.tsx` (20 insertions, 0 deletions). `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags=dev -o /dev/null ./...` succeeds.

No type mismatches found. This is not a substitute for CI's real `tsc` run, which is the only authoritative frontend gate.

## Checklist Results

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-B1 | No HTTP/data-fetching library | PASS | `git diff e084cda..b132be8 -- frontend/src/App.tsx` introduces no `fetch`/`axios`/`react-query`/`swr` — only binding imports at App.tsx:5 |
| FE-B2 | Types from generated models | PASS | No local `LaunchResult`/`Installation`/`Config` interface declared; `result` at App.tsx:158 is inferred from the imported `LaunchInstallation` binding, `Installation`/`Config` still imported from `../bindings/.../config/models` at App.tsx:6 (unchanged) |
| FE-B3 | Bindings not hand-edited | N/A — absent from diff | `frontend/bindings/` does not appear in `git diff --stat b51dd42..3966c7b` |
| FE-B4 | Every bound call awaited in try/catch | **FAIL (partial)** | App.tsx:115-131 — `IsElevated()` is called as a bare promise chain (`.then(setIsElevated).catch(...)`) inside a non-`async` `useEffect` callback, not awaited, not wrapped in `try`/`catch`. Every other bound call touched by this diff (`RestartAsAdministrator` at App.tsx:208-228, `LaunchInstallation` at App.tsx:152-206) correctly uses `await` inside `try`/`catch`/`finally`, matching the established pattern in `loadConfig` (App.tsx:134-150) and `handleReorder` (App.tsx:290-310). The `.then/.catch` form does still route the failure to a destructive toast (App.tsx:119-123), so the *user-facing* failure-surfacing requirement (FE-B5) is met — this is a pattern-consistency violation, not a swallowed error. |
| FE-B5 | Failures surface as toast | PASS | App.tsx:119-123 (`IsElevated` rejection → destructive toast); App.tsx:216-220 (`RestartAsAdministrator` rejection → destructive toast); App.tsx:197-201 (unchanged `LaunchInstallation` catch → destructive toast) |
| FE-B6 | Pending state cleared in `finally` | PASS | App.tsx:222-227 — `restartingAsAdmin` cleared in `finally` for `handleRestartAsAdministrator`; App.tsx:203-205 — `launching` cleared in `finally` for `handleLaunch`, including on the new early-return branches (`cancelled`, `elevated`) since those returns are still inside the `try` block ahead of the `finally` |
| FE-B7 | State re-read after mutation | N/A | Neither `LaunchInstallation` nor `RestartAsAdministrator` nor `IsElevated` mutates persisted config state (per design.md §4.6-4.8); no `GetConfig()` re-read is called for any of them, and none is expected — this mirrors the design's own worked example, which contains no `GetConfig()` call in `handleLaunch` |
| FE-B8 | Event listeners unregistered | N/A | No `Events.On` added or modified by this diff |
| FE-C1 | Explicit props interface | N/A | No new component in this diff — only `App.tsx` (the root component) was touched |
| FE-C2 | Named function component export | N/A | `App` unchanged as the sole default export (App.tsx:478), consistent with guideline exception |
| FE-C3 | Boolean prop defaults in destructuring | N/A | No new component props introduced |
| FE-C4 | No data fetching in leaf components | N/A | `IsElevated()`/`RestartAsAdministrator()` calls live in `App.tsx`, the root state owner, not a leaf — consistent with "Where state lives" |
| FE-C5 | Dialog state paired with nullable payload | N/A | No new dialog state added |
| FE-C6 | One dialog per operation | N/A | No new dialog added |
| FE-C7 | Destructive actions confirmed | N/A | `RestartAsAdministrator` is not modeled as a destructive/data-loss action in the PRD (FR-25-FR-30) or design §4.7-4.8, and no confirmation dialog is specified; it does not delete or discard user data. Reported as N/A per the checklist's own instruction to justify, not invented as a new requirement. |
| FE-C8 | Reordering within-region only | N/A | Reorder logic untouched by this diff |
| FE-C9 | Stable unique `sortableId` | N/A | Not touched by this diff |
| FE-C10 | Icon fallback rendered | N/A | The new `ShieldAlert` icon (App.tsx:369) is a static `lucide-react` icon, not backend-supplied installation artwork — the fallback requirement in patterns-components.md targets installation icons extracted from executables, which this is not |
| FE-V1 | TS validation rules match Go | N/A | `src/lib/validation.ts` untouched by this diff |
| FE-V2 | Errors accumulate | N/A | No new validator |
| FE-V3 | Errors rendered per field | N/A | No new form |
| FE-V4 | Submit disabled while in flight | PASS (extended to new control) | App.tsx:364 — `disabled={restartingAsAdmin}` on the new "Restart as admin" button, mirroring the existing `disabled={loading}` pattern on Refresh (App.tsx:377) |
| FE-V5 | Dialog closes only after success | N/A | No dialog in this diff |
| FE-V6 | File selection via backend picker | N/A | No file input touched |
| FE-S1 | Classes composed with `cn()` | WARN | App.tsx:365 — new button's `className="flex items-center gap-2"` is a static string, not run through `cn()`, but it is also not conditional, so there is nothing to compose; every other `className` in this diff (App.tsx:369) is likewise static. Pre-existing sibling buttons in the same header (App.tsx:378, 385) use the identical static-string pattern without `cn()`, so this is consistent with (not a regression from) the surrounding code, not a new violation. Flagged as WARN because the guideline's literal instruction is "composed with `cn()`" and none of the header buttons — old or new — do this. |
| FE-S2 | `className` forwarded last in `cn()` | N/A | No `cn()` call added; `Button` itself is an unmodified shadcn primitive |
| FE-S3 | shadcn primitives reused | PASS | App.tsx:360-371 — new control uses `<Button>` from `@/components/ui/button` (imported App.tsx:2), not a hand-rolled `<button>` |
| FE-S4 | New variants via `cva` | PASS | No new visual variant was introduced; the new button reuses the existing `variant="outline"` `size="sm"` combination already used by the adjacent Refresh button (App.tsx:362-363 vs. App.tsx:375-376) rather than inventing a one-off style |
| FE-S5 | No inline style objects | PASS | `grep -n "style={{" frontend/src/App.tsx` (post-diff) returns no matches |
| FE-S6 | No speculative breakpoints | PASS | No `sm:`/`md:`/`lg:` class added in this diff |

## Design/PRD Conformance Notes (not FE-* checklist items, but load-bearing)

- App.tsx:152-206 implements the four-way switch (`cancelled` → silent, `elevated && firstElevation` → informational toast, `elevated` alone → silent, neither → existing success toast) exactly as specified in design.md §4.8 and PRD §5's outcome table.
- App.tsx:359-372 renders the restart control only when `!isElevated`, matching design.md §4.8 ("rendered only when ... `isElevated` ... is `false`").
- Accepted-as-designed, not new findings (per task brief): `elevated && !firstElevation` is a silent success (App.tsx:184-186, PRD §5); `isElevated` initializes to `true` to avoid startup flicker and flips to `false` on probe rejection (App.tsx:20, App.tsx:130).
- Pre-existing PRD/code mismatch, outside this branch's diff: prd.md:242 calls the non-elevated case "existing silent success behavior," but App.tsx:188-193 (unchanged by this diff) shows a success toast for that case. Not this branch's defect — the diff doesn't touch those lines.

## Unverified

Runtime behavior is not covered by any automated check in this project:

- The "Restart as admin" button's visibility toggle (`!isElevated`) — a human needs to run on an elevated vs. non-elevated Windows session and confirm the button appears/disappears correctly.
- The elevation toast firing exactly once per installation per session (`firstElevation` bookkeeping is Go-owned; frontend just renders the flag).
- The UAC-decline path producing no toast at all (App.tsx:164-167).
- `IsElevated()` rejecting and the resulting `false` fallback state.
- Clicking "Restart as admin": app should exit on accept, stay running with the button re-enabled on decline/error.

## Summary

### Blocking (must fix)
- None. FE-B4's finding is a pattern-consistency deviation with no observable user-facing defect (toast still fires on rejection), so it does not block on its own merits — however per the stated grading rule ("A single FAIL check prevents overall PASS"), it is recorded as FAIL and the overall status is NEEDS-WORK, not PASS.

### Non-Blocking (should fix)
- FE-B4: `App.tsx:115-131` — rewrite the `IsElevated()` call as an `async` function invoked from the effect, using `await` inside `try`/`catch`, to match the pattern used everywhere else bound calls are made in this file (`loadConfig`, `handleLaunch`, `handleReorder`, `handleRenameRegion`, `handleRestartAsAdministrator`).
- FE-S1: header buttons (old and new) never route their static `className` strings through `cn()`; not a regression introduced by this diff, but worth normalizing if the header is touched again.

---

# Backend Guidelines Audit — task-003-admin-elevation

- **Scope:** `launcher` (elevation.go, elevate_windows.go, elevate_other.go, manager.go + tests), `app.go`, `main.go`, `tray/tray.go`, `go.mod`
- **Diff audited:** `e084cda..b132be8` (14 commits)
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-10
- **Host:** Linux/WSL — Windows-tagged code and tests NOT executed
- **Build:** PASS (cross-compile) / BLOCKED (native root + tray)
- **Tests:** 4 packages pass (`config`, `icons`, `launcher`, `validation`); 2 blocked (`.`, `tray`)
- **Overall:** NEEDS-WORK

## Build & Test Results

```
$ gofmt -l app.go main.go tray/ launcher/
(no output)

$ GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags=dev -o /dev/null ./...
(no output, exit 0)

$ GOOS=windows CGO_ENABLED=0 go vet -tags=dev ./...
(no output, exit 0)

$ TMPDIR=... go test -tags=dev ./launcher -count=1 -race
ok  	github.com/Chronicle20/atlas-tray/launcher	16.385s

$ TMPDIR=... go test -tags=dev ./... -count=1
github.com/wailsapp/wails/v3/internal/operatingsystem: exec: "pkg-config": executable file not found in $PATH
github.com/wailsapp/wails/v3/internal/assetserver/webview: exec: "pkg-config": executable file not found in $PATH
FAIL	github.com/Chronicle20/atlas-tray [build failed]
ok  	github.com/Chronicle20/atlas-tray/config	0.127s
ok  	github.com/Chronicle20/atlas-tray/icons	0.022s
ok  	github.com/Chronicle20/atlas-tray/launcher	15.358s
FAIL	github.com/Chronicle20/atlas-tray/tray	[build failed]
ok  	github.com/Chronicle20/atlas-tray/validation	0.006s
```

Note on environment: the root package and `tray` **do** require `pkg-config` for the
native Linux cgo build; the dispatch brief's claim that CLAUDE.md is wrong about this
is not borne out by the observed output above. Both packages cross-compile cleanly for
`GOOS=windows`, so this is a missing-prerequisite `blocked`, not a code defect.

## Checklist Results

### launcher

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01 | Windows-only code is build-tagged | PASS | `launcher/elevate_windows.go:1` `//go:build windows`; win32 imports confined to it (`syscall`:11, `unsafe`:12, `golang.org/x/sys/windows`:15) and to `launcher/elevate_windows_test.go:1`. `launcher/elevation.go:5` imports only `syscall` for the portable `syscall.Errno` type, rationale at `elevation.go:12-15` — no win32 symbol |
| GO-02 | Non-Windows stub exists | PASS | `launcher/elevate_other.go:1` `//go:build !windows`, same package |
| GO-03 | Stub signatures match | PASS | `elevatedLaunch` `elevate_windows.go:303` vs `elevate_other.go:18`; `isProcessElevated` `elevate_windows.go:340` vs `elevate_other.go:25`; `runasSelf` `elevate_windows.go:353` vs `elevate_other.go:28`; `ErrElevationUnsupported` `elevate_windows.go:20` vs `elevate_other.go:14`. `GOOS=windows go vet ./...` and the native build both clean |
| GO-04 | Stubs return errors, not fake success | PASS | `elevate_other.go:19` and `:28` return `ErrElevationUnsupported`. `isProcessElevated` at `elevate_other.go:25` returns `false` — a zero value, but "not elevated" is the conservative answer and cannot be read as success by either caller (it gates the terminate guard at `manager.go:559` and the tray item at `main.go:80`); rationale `elevate_other.go:22-24` |
| GO-05 | No runtime OS check where a tag belongs | PASS | `grep -rn runtime.GOOS --include=*.go` returns only test skips: `launcher/shutdown_test.go:39-40`, `tray/windows_compatibility_test.go:48,429`, `first_run_test.go:210,224,236,294`. None guards a win32 API call |
| GO-V1 | Frontend input validated before use | PASS | `manager.go:439` `validateInstallationForLaunch`; `manager.go:447-451` re-parses `installation.Args` before any start; the elevated path re-parses independently at `elevate_windows.go:290` |
| GO-V2 | Config from disk validated on load | N/A | Load path untouched: `git diff --name-only e084cda..b132be8 -- config/` is empty |
| GO-V3 | Validation accumulates errors | N/A | No new validators added in this diff |
| GO-V4 | Arguments parsed, not shelled | PASS | Unelevated: `manager.go:324-335` `exec.Command(installation.Path)` + `parseArguments`. Elevated: `elevate_windows.go:290-298` `parseArguments` then `syscall.EscapeArg` per token. No `cmd.exe`, no `/c`, no raw arg string anywhere |
| GO-V5 | Launch errors are typed | PASS | New members `LaunchErrorElevationRequired` / `LaunchErrorElevationCancelled` appended at `manager.go:202-203` (ordinal-stability comment `manager.go:199-201`); classified numerically ahead of the substring ladder at `manager.go:1089-1096`; returned as `*LaunchError` via `manager.go:471` |
| GO-V6 | No orphaned processes | **FAIL** | See Finding B-1 below. `manager.go:716` snapshots, `manager.go:728-732` cancels only that snapshot, `manager.go:1195-1202` cancels only on a map miss — one interleaving hits neither |
| GO-G1 | Errors wrapped with `%w` | PASS | `elevate_windows.go:104,114,119,126,134,212,228,292,321`; `manager.go:449`. The 740 that triggered the fallback is preserved through `errors.Join` at `manager.go:412` (with the `errors.As`-ordering rationale at `manager.go:398-403`) |
| GO-G2 | No panic reachable from a callback | **FAIL** | See Finding B-2. `elevate_windows.go:81-163` is a bare `go func()` with `runtime.LockOSThread` and no `recover()`, reachable from the tray menu callback |
| GO-G4 | Table-driven tests added | PASS | `elevation_test.go:22-68` and `:119-131` are `tests := []struct{...}` + `t.Run`; `elevation_test.go:510-716` is a nested-`t.Run` decision-tree suite |
| GO-G5 | Filesystem tests use `t.TempDir()` | PASS | No new test writes to a fixed path. The `C:\...` strings in `manager_test.go:21,104,127,135,138,162-163` are non-existent path *data* that is never opened; no `%APPDATA%` reference in any new test |
| GO-15 | No isolation-only tests | PASS | `./launcher` passes alone under `-race` (16.4s) and in the full `./...` run (15.4s) |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l app.go main.go tray/ launcher/` → empty |

### app.go (binding surface)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-B1 | Bound methods nil-check their manager | PASS | `app.go:314-315` (`LaunchInstallation`), `app.go:558-560` (`RetryFailedProcess`). `IsElevated` (`app.go:387`) and `RestartAsAdministrator` (`app.go:399`) dereference no manager; `quitFunc` is nil-checked at `app.go:418` before invocation |
| GO-B2 | Getters return usable zero values | N/A | No new bound getter returns a map or slice; `LaunchResult{}` is a value struct |
| GO-B3 | No business logic in `app.go` | PASS | `LaunchInstallation` `app.go:315-327` is delegate + log + pass-through. `RestartAsAdministrator` `app.go:399-426` is `os.Executable` → `launcher.RunasSelf` → `quitFunc`; the elevation policy itself lives in `launcher` (`elevate_windows.go:353`) |
| GO-B4 | Signatures are marshallable | PASS | `LaunchResult` is four JSON-tagged scalars, `manager.go:165-170`. `IsElevated() bool`, `RestartAsAdministrator() error`. The one `func()` parameter is on the **unexported** `setQuitFunc` (`app.go:36`), which the generator never sees — rationale `app.go:28-35` |
| GO-B5 | Bound signature changes are frontend-consistent | PASS | `LaunchInstallation` now returns `launcher.LaunchResult`; `frontend/src/App.tsx:158` consumes it and reads `result.cancelled` (:164), `result.elevated`/`result.firstElevation` (:175), matching the JSON tags at `manager.go:166-169`. `IsElevated` `App.tsx:115`, `RestartAsAdministrator` `App.tsx:213`. `RetryFailedProcess` also changed shape but has no call site in `frontend/src/` |
| GO-B6 | Errors are user-readable | WARN | Terminate guard prose is exemplary (`manager.go:560-562`). But see Finding B-3: `LaunchError.Suggestion` set at `manager.go:1091`/`:1095` is discarded by `manager.go:472`, which formats only `Type + Message` |
| GO-B7 | `OnStartup` degrades rather than aborts | N/A | `ServiceStartup` (`app.go:63`) not modified by this diff |
| GO-B8 | `OnShutdown` is defensive | N/A | `ServiceShutdown` (`app.go:121`) not modified by this diff |

### config (persistence)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-C1 | Schema change bumps the version constant | N/A | `git diff --name-only e084cda..b132be8 -- config/` is empty — no on-disk shape changed, as the plan requires |
| GO-C2 | Migration step added | N/A | `config/migration.go` untouched (same empty diff) |
| GO-C3 | Migration is tested from a fixture | N/A | No migration added |
| GO-C4 | Load does not overwrite unparseable config | N/A | Load path untouched |
| GO-C5 | Directory created before write | N/A | No new write path |
| GO-C6 | User mutations persist immediately | N/A | No new persisted mutation. The elevation set is in-memory only: `manager.go:32` `elevationRequired map[string]struct{}`, reachable only via `needsElevation`/`markNeedsElevation` (`manager.go:254,265`); `grep -rn 'elevationRequired\|markNeedsElevation'` outside `launcher/` returns nothing |
| GO-C7 | Emptied region is deleted | N/A | No removal logic changed |
| GO-C8 | Region order alphabetical, installation order preserved | N/A | No sorting or mutation added; `resolveInstallation` (`manager.go:288`) only reads by index |
| GO-C9 | Index methods bounds-check | PASS | `manager.go:300-303` bounds-checks `installationIndex` and returns an error rather than panicking |

### main.go / tray

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-G3 | Tray init failure is non-fatal | PASS | `main.go:91-93` logs a warning; `main.go:104-108` shows the window as fallback inside the `ApplicationStarted` handler |
| GO-G2 (tray) | No panic reachable from a callback | PASS | The new menu item defers `recoverTrayCallback` at `tray/tray.go:240`, matching the existing items |

## Findings

### B-1 (Important, GO-V6) — a launch/shutdown interleaving strands an elevated handle and its wait goroutine

`b132be8` closed the case where the monitor's map lookup **misses** (`manager.go:1195-1202`
cancels the waiter). It does not close the adjacent one:

1. `Shutdown` takes its snapshot at `manager.go:716` — the launch has not inserted yet, so `P` is absent.
2. `LaunchInstallation` inserts `P` into `im.processes` (`manager.go:~504`).
3. The monitor goroutine's lookup at `manager.go:1193-1195` **finds** `P`, so the not-found `Cancel` at `manager.go:1200` is skipped.
4. `Shutdown`'s cancel loop at `manager.go:728-732` iterates the stale snapshot, which does not contain `P`, then clears the map at `manager.go:734-736`.
5. The monitor calls `waiter.Wait()` at `manager.go:1222` and blocks forever.

Nothing ever calls `Cancel()` on that waiter. For a `cmdWaiter` this is a parked goroutine;
for an `elevatedWaiter` it is a parked goroutine **plus** a leaked `windows.Handle` process
handle and a leaked event handle (`elevate_windows.go:269-274` only runs from a completed
`Wait` or a `Cancel`) — held for the lifetime of the game, which is exactly the leak
`FR-20` and the `Shutdown` comment at `manager.go:727-730` set out to prevent.
The existing test `TestShutdownCancelsWaiters` (`elevation_test.go:311`) seeds the map
before calling `Shutdown` and so cannot reach this interleaving.

### B-2 (Important, GO-G2) — the `shellExecuteRunas` goroutine has no `recover()`

`elevate_windows.go:81` starts a bare `go func()` that calls `runtime.LockOSThread`,
`windows.CoInitializeEx`, hand-rolled `unsafe.Sizeof`/`unsafe.Pointer` marshalling of
`shellExecuteInfoW` (`:147,149`), and a raw `LazyProc.Call`. There is no `defer recover()`
anywhere in that closure.

This goroutine is reachable from a tray callback: `tray/tray.go:239-243` →
`main.go:84-88` → `app.go:410 RunasSelf` → `elevate_windows.go:354` → the goroutine.
`recoverTrayCallback` at `tray/tray.go:240` protects the *calling* goroutine only; a panic
on the spawned goroutine is unrecoverable from there and takes the whole process down
with no console output — the exact failure mode `resources/anti-patterns.md`
("Letting a panic reach the tray goroutine") and the comment at `manager.go:1179-1184`
were written to prevent. Compare `monitorProcessWithEarlyFailureDetection`, which does
recover (`manager.go:1185-1189`). A panic here also leaves `resultCh` unwritten, so the
caller at `elevate_windows.go:165` blocks forever — though process death makes that moot.

Additionally, a panic after `runtime.LockOSThread` and before the deferred
`UnlockOSThread`/`CoUninitialize` (`:83`, `:109`) would leave the OS thread locked and
COM initialized. Not verifiable on this host.

### B-3 (Minor, GO-B6) — `LaunchError.Suggestion` never reaches the user on a phase-3 failure

`categorizeStartupError` sets a genuinely actionable suggestion for the two new types —
`"This installation requires administrator rights"` (`manager.go:1091`) and
`"Approve the User Account Control prompt to launch this installation"` (`manager.go:1095`)
— but `LaunchInstallation` returns only `fmt.Errorf("%s: %s", launchErr.Type.String(), launchErr.Message)`
at `manager.go:472`. Since a phase-3 failure returns before the process is ever tracked
(`manager.go:470-473`), the `*LaunchError` is discarded and the `Suggestion` is never
surfaced through `ProcessInfo.Error` either. The user sees
`"Elevation Required: Failed to start game.exe: fork/exec ...: <errno text>"`.
This is a retained pre-existing formatting pattern, not a regression introduced here.

### B-4 (Informational, GO-V5) — `elevatedCommandLine`'s parse error is not a typed `LaunchError`

`elevate_windows.go:292` returns a plain `fmt.Errorf` string-prefixed with
`LaunchErrorInvalidArguments.String()` rather than a `*LaunchError`. It reaches
`categorizeStartupError` (`manager.go:471`), where no substring branch matches, so it
would be reported as `LaunchErrorProcessStartFailed` — mislabelled. In practice this is
currently unreachable: `manager.go:447-451` already parses the same `Args` string
successfully before any start, so `parseArguments` at `elevate_windows.go:290` cannot
fail on the same input. Recording it because the guard at `manager.go:447` is the only
thing keeping it unreachable.

## Unverifiable on This Host

None of the following executed; every statement about them below is static analysis only:

- `launcher/elevate_windows.go` in its entirety — `ShellExecuteExW` behavior, the `runas` UAC prompt, the `SHELLEXECUTEINFOW` layout and `cbSize`, `SEE_MASK_NOCLOSEPROCESS` returning a usable `hProcess`, `WaitForMultipleObjects` semantics, `SetEvent`/`CloseHandle` ordering, `token.IsElevated()`, and the `RPC_E_CHANGED_MODE` COM-apartment handling at `elevate_windows.go:96-110`.
- `launcher/elevate_windows_test.go` (205 lines, `//go:build windows`) — did not run. It is the only coverage for the `elevatedWaiter` handle lifecycle. Its passing on `windows-latest` CI is the only evidence available for that code.
- Win32 error 740 actually being produced by `cmd.Start()`, and 1223 actually being produced by a declined prompt. Both are simulated with `syscall.Errno` literals in `elevation_test.go:531,626,668` — that verifies the orchestration, not the codes.
- The tray "Restart as administrator" menu item rendering, its click handling, and its conditional hiding for an already-elevated process (`tray/tray.go:238-244`, `main.go:80-89`).
- Whether the elevated relaunch in `RestartAsAdministrator` (`app.go:399`) actually leaves a running successor before `quitFunc()` fires.
- `go build ./...` and `go test` for the root package and `tray` natively (blocked on `pkg-config`); both cross-compile clean for `GOOS=windows`.

What would verify these: a `windows-latest` CI run of `go test -tags=dev -v ./launcher/ -count=1`
covering `elevate_windows_test.go`, plus a manual pass on a Windows box launching an
installation whose manifest requests `requireAdministrator` — once approving the prompt,
once declining it — and clicking the tray item.

## Summary

### Blocking (must fix)
- **B-1 (GO-V6)** `manager.go:716,728-732,1195-1202,1222` — a launch inserting between `Shutdown`'s snapshot and its map clear escapes both cancel paths, stranding a wait goroutine and (on Windows) two OS handles.
- **B-2 (GO-G2)** `elevate_windows.go:81-163` — the `shellExecuteRunas` goroutine has no `recover()` and is reachable from the tray callback; a panic there kills the tray process silently.

### Non-Blocking (should fix)
- **B-3 (GO-B6)** `manager.go:472` — the new elevation `Suggestion` strings never reach the frontend on a phase-3 launch failure.
- **B-4 (GO-V5)** `elevate_windows.go:292` — untyped parse error would be mislabelled `ProcessStartFailed`; currently unreachable thanks to the guard at `manager.go:447`.

### Explicitly reviewed and agreed with as accepted
The four pre-declared accepted decisions hold up on inspection: `hProcess == 0` as a
failure (`elevate_windows.go:157-160`), memoized exported `IsProcessElevated`
(`manager.go:246`), the `errors.Join` classification with its `errors.As`-ordering
rationale (`manager.go:398-412`), and `elevatedWaiter.waiting` as a bool under the
documented single-`Wait` precondition (`elevate_windows.go:171-178`, `:190`). No
disagreement.
